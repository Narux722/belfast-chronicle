//go:build !core

package game

// Faster ship enhancement (local, 2026-11-29).
//
// In handleModShip (CS_12017, dockyard.go), each material ship gives its own
// ship_data_strengthen.attr_exp (usually ~12-20 per stat). With
// data/EN/server/ship_enhance.json:
//
//	{"enabled": true, "multiplier": 20, "full_in_ships": 0, "push_ship": true}
//
// the enhancement exp is multiplied by multiplier (and if full_in_ships > 0,
// each material also grants at least ceil(ceiling / full_in_ships) on every
// enhanceable stat).
//
// Because SC_12018 carries only result (ModShipCommand computes the vanilla
// addition locally), push_ship sends SC_12010 after SC_12018 (PushAfterReply)
// with the updated SHIPINFO so BayProxy replaces the ship in memory; closing
// and reopening the ship's Enhance screen shows the real server stats without
// relogging.

import (
	"context"
	"fmt"
	"math"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type shipEnhanceConfig struct {
	enabled     bool
	multiplier  float64
	fullInShips uint32
	pushShip    bool
}

var shipEnhance shipEnhanceConfig

func loadShipEnhance() error {
	shipEnhance = shipEnhanceConfig{}
	raw, err := gamedata.ServerFile("ship_enhance.json")
	if err != nil || raw == nil {
		return err
	}
	file := struct {
		Enabled     bool    `json:"enabled"`
		Multiplier  float64 `json:"multiplier"`
		FullInShips uint32  `json:"full_in_ships"`
		PushShip    bool    `json:"push_ship"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		return fmt.Errorf("ship_enhance.json: %w", err)
	}
	if !file.Enabled {
		return nil
	}
	mult := file.Multiplier
	if mult <= 0 {
		mult = 1
	}
	mult = min(mult, 1000)
	if mult == 1 && file.FullInShips == 0 {
		return nil
	}
	shipEnhance = shipEnhanceConfig{
		enabled:     true,
		multiplier:  mult,
		fullInShips: file.FullInShips,
		pushShip:    file.PushShip,
	}
	logger.WithFields("ShipEnhance").Info(fmt.Sprintf("on: exp x%g, full_in_ships=%d (push SC_12010: %v)", shipEnhance.multiplier, shipEnhance.fullInShips, shipEnhance.pushShip))
	return nil
}

// shipEnhanceGain applies ship_enhance.json's multiplier (and optional
// full_in_ships floor) to an attribute's enhancement exp.
func shipEnhanceGain(base float64, buff float64, ceiling uint32, materials int) uint32 {
	total := base * (1 + buff)
	if shipEnhance.enabled && shipEnhance.multiplier > 1 {
		total *= shipEnhance.multiplier
	}
	gain := uint32(math.Min(math.Floor(total), math.MaxUint32))
	if shipEnhance.enabled && shipEnhance.fullInShips > 0 && ceiling > 0 && materials > 0 {
		perShip := (uint64(ceiling) + uint64(shipEnhance.fullInShips) - 1) / uint64(shipEnhance.fullInShips)
		floor := min(perShip*uint64(materials), uint64(ceiling))
		gain = max(gain, uint32(floor))
	}
	return gain
}

// pushEnhancedShip queues SC_12010 after SC_12018 with the ship's updated
// SHIPINFO so BayProxy sees the server's real strength_list without relogging,
// and logs the resulting strengths.
func pushEnhancedShip(ctx context.Context, queries *db.Queries, client *connection.Client, shipID uint32, materials int) error {
	if !shipEnhance.enabled {
		return nil
	}
	ship, err := queries.GetShip(ctx, db.GetShipParams{ID: shipID, CommanderID: client.CommanderID})
	if err != nil {
		return err
	}
	rows, err := queries.ListShipStrengths(ctx, shipID)
	if err == nil {
		var parts []string
		for _, r := range rows {
			parts = append(parts, fmt.Sprintf("%d=%d", r.AttrID, r.Exp))
		}
		logger.WithFields("ShipEnhance", logger.FieldValue("commander", client.CommanderID), logger.FieldValue("ship", shipID), logger.FieldValue("materials", materials)).Info(fmt.Sprintf("enhanced: strengths %v", parts))
	}
	if !shipEnhance.pushShip {
		return nil
	}
	list, err := shipList(ctx, queries, client.CommanderID, []db.Ship{ship})
	if err != nil {
		return err
	}
	if len(list.GetShiplist()) == 0 {
		return nil
	}
	return client.PushAfterReply(&protobuf.SC_12010{ShipList: list.GetShiplist()})
}

// localEnhanceGain is an attribute's EXP gain of an Enhance (the Enhance's
// hook): the fast Enhance's (shipEnhanceGain), the official gain as is for
// the attribute it ignores.
func localEnhanceGain(attr, official uint32, base, buff float64, ceiling uint32, materials int) uint32 {
	if attr == shipModIgnoredAttr {
		return official
	}
	return shipEnhanceGain(base, buff, ceiling, materials)
}

// The layer comes in through the engine's extension points.
func init() {
	enhanceGainExt = localEnhanceGain
	enhanceReplyExt = pushEnhancedShip
}
