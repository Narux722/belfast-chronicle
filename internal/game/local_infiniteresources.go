//go:build !core

package game

// Infinite resources (local, single-player): the commander's gold and oil are
// kept at fixed amounts, refilled at every login and every refill_seconds
// while playing, and the academy's canteen and merchant are kept empty.
//
// Why fixed amounts and not the caps themselves: the client checks the caps
// itself with its own tables before claiming mail, compensations and harvests
// (CheckOverflow: gameset max_gold / max_oil, 600000 / 25000 in the official
// tables and 9999999 / 999999 here since 2026-11-30, through
// table_overrides.json and `client-tables`; and the level's max_gold /
// max_oil for the academy), and refuses with a warning when what it holds plus
// what comes in passes them. Holding a set amount under the caps, refilled as
// it is spent, never runs out and never trips the checks. An amount at or over
// a cap is lowered to 5/6 of it.
//
// <data dir>/<region>/server/infinite_resources.json:
//
//	{"enabled": true, "gold": 9000000, "oil": 900000, "refill_seconds": 60, "empty_academy": true}

import (
	"context"
	"fmt"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type infiniteResourcesConfig struct {
	Enabled       bool   `json:"enabled"`
	Gold          uint32 `json:"gold"`
	Oil           uint32 `json:"oil"`
	RefillSeconds int    `json:"refill_seconds"`
	EmptyAcademy  bool   `json:"empty_academy"`
	// GuildCoins is the guild tokens kept at least (0: untouched), to buy
	// in the larger guild shop (guildshopplus.go); never lowered
	GuildCoins uint32 `json:"guild_coins"`
	// ShipMorale is the morale every ship is brought back up to (0:
	// untouched, at most energyMax). Upstream never gave morale back (it
	// only went down in battle.go, the client recovering it on its own
	// while online): ships lost the x1.2 EXP of high morale and, at 0, got
	// half the EXP. Never lowered.
	ShipMorale uint32 `json:"ship_morale"`
}

var infiniteResources infiniteResourcesConfig

// loadInfiniteResources reads server/infinite_resources.json (off without
// it), keeping the amounts under the gameset caps the client checks.
func loadInfiniteResources() error {
	infiniteResources = infiniteResourcesConfig{}
	raw, err := gamedata.ServerFile("infinite_resources.json")
	if err != nil || raw == nil {
		return err
	}
	var config infiniteResourcesConfig
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return fmt.Errorf("server/infinite_resources.json: %w", err)
	}
	if !config.Enabled {
		return nil
	}
	gameset, err := gamedata.Gameset()
	if err != nil {
		return err
	}
	// a little under each cap, so what comes in still fits
	clamp := func(name string, value *uint32, capKey string) {
		limit := gameset[capKey]
		if limit == 0 {
			return
		}
		if *value == 0 || *value >= limit {
			fixed := limit - limit/6
			logger.WithFields("InfiniteResources", logger.FieldValue(name, *value), logger.FieldValue(capKey, limit)).Warn(fmt.Sprintf("must stay under the client's cap, using %d", fixed))
			*value = fixed
		}
	}
	clamp("gold", &config.Gold, "max_gold")
	clamp("oil", &config.Oil, "max_oil")
	if config.RefillSeconds <= 0 {
		config.RefillSeconds = 60
	}
	config.ShipMorale = min(config.ShipMorale, energyMax())
	infiniteResources = config
	logger.WithFields("InfiniteResources").Info(fmt.Sprintf("on: gold %d, oil %d, guild tokens at least %d, ship morale %d, refilled every %ds, academy emptied: %v", config.Gold, config.Oil, config.GuildCoins, config.ShipMorale, config.RefillSeconds, config.EmptyAcademy))
	return nil
}

// topUpResources sets the commander's gold and oil to the configured amounts
// (and empties the academy's fields), with the raw queries: no task progress
// for the oil taken or given. changed tells whether anything moved.
func topUpResources(ctx context.Context, queries *db.Queries, commanderID uint32) (changed bool, err error) {
	if !infiniteResources.Enabled {
		return false, nil
	}
	rows, err := queries.ListResources(ctx, commanderID)
	if err != nil {
		return false, err
	}
	held := map[uint32]uint32{}
	for _, row := range rows {
		held[row.ResourceID] = row.Amount
	}
	targets := map[uint32]uint32{ResourceGold: infiniteResources.Gold, ResourceOil: infiniteResources.Oil}
	if infiniteResources.EmptyAcademy {
		targets[ResourceGoldField] = 0
		targets[ResourceOilField] = 0
	}
	for id, target := range targets {
		have := held[id]
		switch {
		case have < target:
			err = queries.AddResource(ctx, db.AddResourceParams{CommanderID: commanderID, ResourceID: id, Amount: target - have})
		case have > target:
			_, err = queries.SpendResource(ctx, db.SpendResourceParams{CommanderID: commanderID, ResourceID: id, Amount: have - target})
		default:
			continue
		}
		if err != nil {
			return changed, err
		}
		changed = true
	}
	// guild tokens: raised to guild_coins, never lowered
	if have := held[ResourceGuildCoin]; infiniteResources.GuildCoins > have {
		if err := queries.AddResource(ctx, db.AddResourceParams{CommanderID: commanderID, ResourceID: ResourceGuildCoin, Amount: infiniteResources.GuildCoins - have}); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}

// raiseMorale brings the commander's ships up to ship_morale (never down) and
// returns the ids of those it raised.
func raiseMorale(ctx context.Context, queries *db.Queries, commanderID uint32) ([]uint32, error) {
	if !infiniteResources.Enabled || infiniteResources.ShipMorale == 0 {
		return nil, nil
	}
	return queries.RaiseShipEnergy(ctx, commanderID, infiniteResources.ShipMorale)
}

// moraleAtLogin raises the ships' morale before the login burst lists them:
// ships is that list, so the client sees ship_morale from the first login.
func (game *Game) moraleAtLogin(ctx context.Context, commanderID uint32, ships []db.Ship) error {
	if _, err := raiseMorale(ctx, game.DB.Queries, commanderID); err != nil {
		return err
	}
	for i := range ships {
		if infiniteResources.Enabled && ships[i].Energy < infiniteResources.ShipMorale {
			ships[i].Energy = infiniteResources.ShipMorale
		}
	}
	return nil
}

// topUpAtLogin refills before SC_11003 lists the resources.
func (game *Game) topUpAtLogin(ctx context.Context, commanderID uint32) error {
	if !infiniteResources.Enabled {
		return nil
	}
	return game.DB.InTx(ctx, func(queries *db.Queries) error {
		_, err := topUpResources(ctx, queries, commanderID)
		return err
	})
}

// infiniteResourcesLoop refills the commanders playing every refill_seconds,
// between two of their packets, pushing SC_11004 (every resource: the client
// zeroes the ones it doesn't list) when something moved, and SC_12010 with
// the ships whose morale it raised.
func (game *Game) infiniteResourcesLoop() {
	if !infiniteResources.Enabled {
		return
	}
	ticker := time.NewTicker(time.Duration(infiniteResources.RefillSeconds) * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		for _, id := range game.onlineCommanders() {
			client := game.onlineClient(id)
			if client == nil {
				continue
			}
			commanderID := id
			client.Run(func(client *connection.Client) error {
				ctx := context.Background()
				var rows []db.ListResourcesRow
				var raised *protobuf.SC_12001
				err := game.DB.InTx(ctx, func(queries *db.Queries) error {
					ids, err := raiseMorale(ctx, queries, commanderID)
					if err != nil {
						return err
					}
					if len(ids) > 0 {
						ships, err := queries.ListShipsByID(ctx, db.ListShipsByIDParams{CommanderID: commanderID, Ids: ids})
						if err != nil {
							return err
						}
						if raised, err = shipList(ctx, queries, commanderID, ships); err != nil {
							return err
						}
					}
					changed, err := topUpResources(ctx, queries, commanderID)
					if err != nil || !changed {
						return err
					}
					rows, err = queries.ListResources(ctx, commanderID)
					return err
				})
				if err != nil {
					logger.WithFields("InfiniteResources", logger.FieldValue("commander", commanderID)).Warn(err.Error())
					return nil
				}
				if len(raised.GetShiplist()) > 0 {
					if err := client.Push(&protobuf.SC_12010{ShipList: raised.GetShiplist()}); err != nil {
						return err
					}
				}
				if rows == nil {
					return nil
				}
				if err := client.Push(&protobuf.SC_11004{ResourceList: resourceList(rows)}); err != nil {
					return err
				}
				return game.tellSpentPT(ctx, client)
			})
		}
	}
}

// tellSpentPT gives the client again the pages that count what is spent: it takes
// what the refill lowers for something the commander spent.
func (game *Game) tellSpentPT(ctx context.Context, client *connection.Client) error {
	now := time.Now()
	for _, config := range spentPTPages(0, now) {
		state, err := activityState(ctx, game.DB.Queries, client.CommanderID, config)
		if err != nil {
			return err
		}
		if err := game.pushActivity(ctx, client, config, state, now); err != nil {
			return err
		}
	}
	return nil
}

// The layer comes in through the engine's extension points.
func init() {
	loginResourcesExt = (*Game).topUpAtLogin
}
