package game

import (
	"context" // motor: weighedShips reads the ships
	"database/sql"
	"errors"
	"maps" // motor: weighedShips reads the ships
	"math"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// handleGuildDispatch sends a fleet of the commander's ships to a mission of
// the open operation (GuildJoinMissionCommand, CS_61007): a member that
// joined the operation, the mission unlocked and running, up to
// GuildConst.MISSION_MAX_SHIP_CNT ships not already out on another of the
// operation's missions, one more fleet (up to MISSION_MAX_FLEET_CNT) per
// dispatch window (guildset operation_member_dispatch_reset hours,
// GuildMission:CanFormation). The first fleet starts the mission; each
// raises its efficiency, so its speed (guildMissionSpeed). On result 0 the
// client adds the fleet at the next page and the dispatch time itself.
// Built from the Lua alone.
func (game *Game) handleGuildDispatch(client *connection.Client, req *protobuf.CS_61007) error {
	err := game.guildOperationRequest(client, func(tx *Tx, member db.GuildMember, state *guildOperationState, now time.Time) error {
		ctx := tx.ctx
		mission := state.mission(req.GetEventTid())
		if mission == nil || mission.FinishedAt != 0 || !state.unlocked(mission) {
			return errRefused
		}
		if _, err := tx.GetGuildOperationMember(ctx, db.GetGuildOperationMemberParams{OperationID: state.op.ID, CommanderID: client.CommanderID}); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errRefused
			}
			return err
		}
		ids := req.GetShipIds()
		if len(ids) == 0 || len(ids) > guildMissionMaxShips || len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
			return errRefused
		}
		fleets, last := map[uint32]bool{}, uint32(0)
		for _, ship := range state.ships {
			if ship.CommanderID != client.CommanderID {
				continue
			}
			if ship.EventID == mission.EventID {
				fleets[ship.Fleet] = true
				last = max(last, ship.DispatchedAt)
			}
			if busy := state.mission(ship.EventID); busy != nil && busy.FinishedAt == 0 && slices.Contains(ids, ship.ShipID) {
				return errRefused
			}
		}
		if len(fleets) >= guildMissionMaxFleets || last != 0 && !guildDispatchWindow(now).After(time.Unix(int64(last), 0)) {
			return errRefused
		}
		owned, err := shipsByID(ctx, tx.Queries, client.CommanderID, ids)
		if err != nil {
			return err
		}
		fleet := uint32(len(fleets) + 1)
		at := uint32(now.Unix())
		rows := make([]db.GuildOperationShip, 0, len(ids))
		for i, id := range ids {
			ship, ok := owned[id]
			if !ok {
				return errRefused
			}
			rows = append(rows, db.GuildOperationShip{
				OperationID: state.op.ID, EventID: mission.EventID, CommanderID: client.CommanderID,
				Fleet: fleet, Slot: uint32(i + 1), ShipID: ship.ID, TemplateID: ship.TemplateID,
				SkinID: ship.SkinID, Level: ship.Level, DispatchedAt: at,
			})
		}
		weighed, err := weighShips(ctx, tx.Queries, client.CommanderID, ids) // motor: shippower.go
		if err != nil {
			return err
		}
		rows[0].Efficiency = guildFleetEfficiency(guildBaseEvents[mission.EventID], rows, weighed)
		if mission.StartTime == 0 {
			mission.StartTime, mission.UpdatedAt = at, at
		}
		mission.Efficiency += rows[0].Efficiency
		if err := saveGuildMission(ctx, tx.Queries, *mission); err != nil {
			return err
		}
		for _, row := range rows {
			if err := tx.AddGuildMissionShip(ctx, db.AddGuildMissionShipParams{
				OperationID: row.OperationID, EventID: row.EventID, CommanderID: row.CommanderID, Fleet: row.Fleet,
				Slot: row.Slot, ShipID: row.ShipID, TemplateID: row.TemplateID, SkinID: row.SkinID,
				Level: row.Level, Efficiency: row.Efficiency, DispatchedAt: row.DispatchedAt,
			}); err != nil {
				return err
			}
		}
		state.ships = append(state.ships, rows...)
		return guildDispatchedExt(tx, state, mission, now) // motor: an extension point (motor_ext.go)
	})
	if err != nil && !refused(err) {
		return err
	}
	return client.Send(&protobuf.SC_61008{Result: result(err)})
}

// guildFleetEfficiency is a dispatched fleet's efficiency as the client
// shows it (GuildMission.CalcMyEffect): (20 + total level^0.7) x
// (1 + power / (power + 12500)), the power being each ship's combat power
// (Ship:getShipCombatPower): the one of weighed, or, for a ship that isn't
// there, from its level's attributes, without gear.
// motor: with what the client's "Efficiency Increased" adds to it
// (GuildMissionFormationPage:CalcEffectAddition): each ship of a type the
// mission recommends (ship_type_effect, "CL, CA increased efficiency"), and
// twice the whole for a fleet with enough ships of an elite mission's class
// (extra_squadron, "3 Brooklyn-class CL or more").
// motor: the official server's total goes up by more than what the client shows:
// in eight fleets sent in recordings of 2020 to 2023, 10 to 34 % more (151 and 16
// of recommended types, 215 to 223; 115 of an elite's class, 262, 288). Its
// formula isn't known, so this is the client's.
func guildFleetEfficiency(event guildBaseEventConfig, ships []db.GuildOperationShip, weighed map[uint32]weighedShip) uint32 {
	levels, power := 0.0, 0.0
	kinds, squadron := uint32(0), uint32(0) // motor: the recommended types and the squadron
	for _, ship := range ships {
		levels += float64(ship.Level)
		if own, ok := weighed[ship.ShipID]; ok { // motor: the power the client weighs, of the ships whose owner is here
			power += own.power
		} else {
			power += shipCombatPower(ship)
		}
		stats := guildShipAttrs[ship.TemplateID]
		kinds += guildShipEffect(event.ShipType, stats.Type)
		if slices.Contains(stats.TagList, event.ExtraSquadron) {
			squadron++
		}
	}
	efficiency := uint32(math.Floor((20+math.Pow(levels, 0.7))*(1+power/(power+12500)))) + kinds
	if event.Type == guildMissionElite && squadron >= event.ExtraSquadronNum && event.ExtraSquadronPct > 0 {
		efficiency = efficiency * event.ExtraSquadronPct / 100
	}
	return efficiency
}

// weigh reads the members' ships on the running missions with attribute
// targets, which the client counts with all a ship has
// (GuildMissionFormationPage:CalcScoreAddition).
func (state *guildOperationState) weigh(ctx context.Context, queries *db.Queries) error {
	targets := false
	for _, mission := range state.missions {
		event := guildBaseEvents[mission.EventID]
		targets = targets || mission.StartTime != 0 && mission.FinishedAt == 0 && len(event.AttrAcc)+len(event.AttrCount) > 0
	}
	if !targets {
		return nil
	}
	owned, err := queries.ListGuildMissionOwnShips(ctx, state.op.ID)
	if err != nil {
		return err
	}
	byOwner := map[uint32][]uint32{}
	for _, ship := range owned {
		if mission := state.mission(ship.EventID); mission != nil && mission.FinishedAt == 0 {
			byOwner[ship.CommanderID] = append(byOwner[ship.CommanderID], ship.ShipID)
		}
	}
	state.weighed = map[uint32]weighedShip{}
	for owner, ids := range byOwner {
		ships, err := weighShips(ctx, queries, owner, ids)
		if err != nil {
			return err
		}
		maps.Copy(state.weighed, ships)
	}
	return nil
}

// guildMissionElite is guild_base_event type 2 (GuildMission:IsEliteType).
const guildMissionElite = 2

// guildShipEffect is what a mission gives for one ship of that type or
// nationality: the first of its [value, amount] pairs that names it.
func guildShipEffect(effects [][2]uint32, value uint32) uint32 {
	for _, effect := range effects {
		if effect[0] == value {
			return effect[1]
		}
	}
	return 0 // motor: a ship it doesn't name adds nothing
}

// shipCombatPower is a ship's combat power (Ship:getShipCombatPower) from
// its level's attributes, without gear.
func shipCombatPower(ship db.GuildOperationShip) float64 {
	attr := func(id uint32) float64 { return guildShipAttr(ship, id) }
	// attribute_info_by_type: durability 1, cannon 2, torpedo 3,
	// antiaircraft 4, air 5, reload 6, hit 8, dodge 9, speed 10,
	// antisub 12
	return math.Floor(attr(1)/5 + attr(2) + attr(3) + attr(4) + attr(5) + attr(12) + attr(6) + attr(8)*2 + attr(9)*2 + attr(10))
}
