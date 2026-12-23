//go:build !core

package game

// The bots' fleets on the guild's operation missions (local).
//
// A mission is the whole guild's work: every member's ships speed it up, by
// three times at most (wiki EN, Guild), its nodes succeed by the ships all of
// them sent, and a good enough grade pays an extra reward (BWIKI).
//
// When a member sends a fleet to a mission, the bots taking part in the
// operation send theirs to it at once, in the same transaction: the member's
// client asks for the mission right after its own fleet went
// (GUILD_JOIN_MISSION_DONE), so it reads the other members' ships with it.
// The tick has the bots follow the later dispatch windows. Each one's fleet is
// under a member's rules (handleGuildDispatch): one per window of that
// mission, MISSION_MAX_FLEET_CNT at most, none already out on an unfinished
// mission. A bot starts no mission with operation_anytime: with fast timers it
// is done seconds later, and the commander, who had not dispatched to it,
// would lose its report.

import (
	"cmp"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
)

// guildBotOut is what a bot has out in an operation.
type guildBotOut struct {
	busy  map[uint32]bool   // its fleets on unfinished missions
	pages map[uint32]uint32 // the fleets it sent to each mission
	last  map[uint32]uint32 // when the last one went
}

// guildBotsOut is what the bots have out in the operation, by bot id.
func (state *guildOperationState) guildBotsOut() map[uint32]*guildBotOut {
	bots := map[uint32]*guildBotOut{}
	for _, ship := range state.ships {
		if !isGuildBotID(ship.CommanderID) {
			continue
		}
		out := bots[ship.CommanderID]
		if out == nil {
			out = newGuildBotOut()
			bots[ship.CommanderID] = out
		}
		out.pages[ship.EventID] = max(out.pages[ship.EventID], ship.Fleet)
		out.last[ship.EventID] = max(out.last[ship.EventID], ship.DispatchedAt)
		if mission := state.mission(ship.EventID); mission != nil && mission.FinishedAt == 0 {
			out.busy[guildBotFleetOf(ship.CommanderID, ship.ShipID)] = true
		}
	}
	return bots
}

func newGuildBotOut() *guildBotOut {
	return &guildBotOut{busy: map[uint32]bool{}, pages: map[uint32]uint32{}, last: map[uint32]uint32{}}
}

// sendGuildBotFleet sends a fleet of the bot to a mission, telling whether one
// could go. The mission itself is left for the caller to save.
func sendGuildBotFleet(tx *Tx, bot *guildBotData, state *guildOperationState, mission *db.GuildOperationMission, out *guildBotOut, now time.Time) (bool, error) {
	if out.pages[mission.EventID] >= guildMissionMaxFleets || int64(out.last[mission.EventID]) >= guildDispatchWindow(now).Unix() {
		return false, nil
	}
	fleet := uint32(1)
	for ; out.busy[fleet]; fleet++ {
	}
	if fleet > guildMissionMaxFleets {
		return false, nil
	}
	ships := bot.fleetShips(guildBotsConf, fleet)
	if len(ships) == 0 {
		return false, nil
	}
	page, at := out.pages[mission.EventID]+1, uint32(now.Unix())
	for i := range ships {
		ships[i].OperationID, ships[i].EventID, ships[i].CommanderID = state.op.ID, mission.EventID, bot.id()
		ships[i].Fleet, ships[i].Slot, ships[i].DispatchedAt = page, uint32(i+1), at
	}
	ships[0].Efficiency = guildFleetEfficiency(guildBaseEvents[mission.EventID], ships, nil)
	for _, ship := range ships {
		if err := tx.AddGuildMissionShip(tx.ctx, db.AddGuildMissionShipParams{
			OperationID: ship.OperationID, EventID: ship.EventID, CommanderID: ship.CommanderID, Fleet: ship.Fleet,
			Slot: ship.Slot, ShipID: ship.ShipID, TemplateID: ship.TemplateID, SkinID: ship.SkinID,
			Level: ship.Level, Efficiency: ship.Efficiency, DispatchedAt: ship.DispatchedAt,
		}); err != nil {
			return false, err
		}
	}
	if mission.StartTime == 0 {
		mission.StartTime, mission.UpdatedAt = at, at
	}
	mission.Efficiency += ships[0].Efficiency
	state.ships = append(state.ships, ships...)
	out.busy[fleet], out.pages[mission.EventID], out.last[mission.EventID] = true, page, at
	return true, nil
}

// guildBotsFollowFleet has the bots taking part in the operation send a fleet
// to the mission a member just sent one to: the ones online, or all of them
// with operation_anytime.
func guildBotsFollowFleet(tx *Tx, state *guildOperationState, mission *db.GuildOperationMission, now time.Time) error {
	config := guildBotsConf
	if config == nil || !config.OperationDispatch {
		return nil
	}
	bots := guildBotsIn(state.op.GuildID)
	if len(bots) == 0 {
		return nil
	}
	members, err := tx.ListGuildOperationMembers(tx.ctx, state.op.ID)
	if err != nil {
		return err
	}
	joined := map[uint32]bool{}
	for _, member := range members {
		joined[member.CommanderID] = true
	}
	all, sent := state.guildBotsOut(), false
	for i := range bots {
		bot := &bots[i]
		if !joined[bot.id()] {
			continue
		}
		if online, _ := config.presence(bot, now); !online && !config.OperationAnytime {
			continue
		}
		out := all[bot.id()]
		if out == nil {
			out = newGuildBotOut()
		}
		went, err := sendGuildBotFleet(tx, bot, state, mission, out, now)
		if err != nil {
			return err
		}
		sent = sent || went
	}
	if !sent {
		return nil
	}
	return saveGuildMission(tx.ctx, tx.Queries, *mission)
}

// dispatch has the bot send its fleets to the missions open to it, the lowest
// position first and the main one before the side one.
func (t *guildBotsTick) dispatch(bot *guildBotData, state *guildOperationState, out *guildBotOut) error {
	if out == nil {
		out = newGuildBotOut()
	}
	var open []*db.GuildOperationMission
	for i := range state.missions {
		mission := &state.missions[i]
		if mission.FinishedAt == 0 && state.unlocked(mission) && (mission.StartTime != 0 || !t.config.OperationAnytime) {
			open = append(open, mission)
		}
	}
	slices.SortStableFunc(open, func(a, b *db.GuildOperationMission) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position),
			cmp.Compare(guildBaseEvents[a.EventID].SubType, guildBaseEvents[b.EventID].SubType))
	})
	for _, mission := range open {
		went, err := sendGuildBotFleet(t.tx, bot, state, mission, out, t.now)
		if err != nil {
			return err
		}
		if !went {
			continue
		}
		if err := saveGuildMission(t.ctx, t.tx.Queries, *mission); err != nil {
			return err
		}
		t.done["fleets dispatched"]++
	}
	return nil
}

// guildBotsJoinOperation has the bots join the operation their guild just
// started at once, instead of at the next tick: with fast timers its first
// missions are over by then.
func (game *Game) guildBotsJoinOperation(client *connection.Client) {
	if guildBotsConf != nil {
		game.runGuildBots("operation", client)
	}
}

// guildBotsFightBossNow has the bots fight the operation's boss as it appears,
// instead of at the next tick: its bar is as long as all who took part make it,
// and the commander finds it one battle from the end.
func (game *Game) guildBotsFightBossNow(client *connection.Client) {
	if guildBotsConf != nil && guildBotsConf.OperationBoss {
		game.runGuildBots("boss", client)
	}
}

func init() {
	guildBossUpExt = (*Game).guildBotsFightBossNow
	guildOperationStartedExt = (*Game).guildBotsJoinOperation
	guildDispatchedExt = guildBotsFollowFleet
}
