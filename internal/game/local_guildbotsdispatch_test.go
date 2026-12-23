//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// guildBotsAtWork is a new commander in a guild with its bots, an operation
// just started and joined, with the official mission times: the game, the
// commander and its guild.
func guildBotsAtWork(t *testing.T) (*Game, uint32, uint32) {
	t.Helper()
	if guildBotsConf == nil {
		t.Skip("guild_bots.json is off")
	}
	old, theView, speed := guildBotsConf, guildBots.view.Load(), guildMissionSpeedExt
	t.Cleanup(func() { guildBotsConf = old; guildBots.view.Store(theView); guildMissionSpeedExt = speed })
	guildMissionSpeedExt = func(_ guildBaseEventConfig, speed float64) float64 { return speed }
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	config := *old
	config.CommanderID, config.OperationAnytime, config.OperationDispatch = c.ID, true, true
	guildBotsConf = &config
	guildBots.view.Store(nil)
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, guildCreateCost) })
	client := fakeClient(c.ID)
	if err := game.handleCreateGuild(client, &protobuf.CS_60001{
		Faction: proto.Uint32(guildFactionAzurLane), Policy: proto.Uint32(guildPolicyPower), Name: proto.String("Missions"), Manifesto: proto.String(""),
	}); err != nil {
		t.Fatal(err)
	}
	guildID := firstOne[*protobuf.SC_60002](t, client, 60002).GetId()
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.SetGuildLevel(tx.ctx, db.SetGuildLevelParams{Level: 5, ID: guildID}); err != nil {
			return err
		}
		return tx.AddGuildCapital(tx.ctx, db.AddGuildCapitalParams{Capital: 20000, ID: guildID})
	})
	client = fakeClient(c.ID)
	if err := game.handleActivateGuildOperation(client, &protobuf.CS_61001{ChapterId: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_61002](t, client, 61002).GetResult(); got != 0 {
		t.Fatalf("starting the operation: result %d", got)
	}
	joinGuildOperation(t, game, c.ID)
	return game, c.ID, guildID
}

func joinGuildOperation(t *testing.T, game *Game, commander uint32) {
	t.Helper()
	client := fakeClient(commander)
	if err := game.handleJoinGuildOperation(client, &protobuf.CS_61031{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_61032](t, client, 61032).GetResult(); got != 0 {
		t.Fatalf("joining the operation: result %d", got)
	}
}

// dispatchFleet sends four new ships of the commander to a mission.
func dispatchFleet(t *testing.T, game *Game, commander, eventID uint32) (uint32, []uint32) {
	t.Helper()
	var ids []uint32
	inTx(t, game, commander, func(tx *Tx) error {
		for range guildMissionMaxShips {
			ship, err := tx.addShip(101171, 0)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		return nil
	})
	client, start := fakeClient(commander), time.Now()
	if err := game.handleGuildDispatch(client, &protobuf.CS_61007{EventTid: proto.Uint32(eventID), ShipIds: ids}); err != nil {
		t.Fatal(err)
	}
	t.Logf("a fleet sent in %v", time.Since(start))
	return firstOne[*protobuf.SC_61008](t, client, 61008).GetResult(), ids
}

// guildOperationAt runs fn on the guild's operation at now.
func guildOperationAt(t *testing.T, game *Game, commander, guildID uint32, now time.Time, fn func(tx *Tx, state *guildOperationState) error) {
	t.Helper()
	inTx(t, game, commander, func(tx *Tx) error {
		state, open, err := openGuildOperation(tx.ctx, tx.Queries, guildID, now)
		if err != nil || !open {
			t.Fatalf("no operation at %v: %v", now, err)
		}
		return fn(tx, state)
	})
}

// botFleets counts the fleets the bots have on a mission, by bot.
func botFleets(state *guildOperationState, eventID uint32) map[uint32]uint32 {
	fleets := map[uint32]uint32{}
	for _, ship := range state.missionShips(eventID) {
		if isGuildBotID(ship.CommanderID) {
			fleets[ship.CommanderID] = max(fleets[ship.CommanderID], ship.Fleet)
		}
	}
	return fleets
}

func allSent(fleets map[uint32]uint32, bots int, n uint32) bool {
	if len(fleets) != bots {
		return false
	}
	for _, sent := range fleets {
		if sent != n {
			return false
		}
	}
	return true
}

// TestLocal_GuildBots_FollowFleet: the bots join an operation when it starts,
// and send a fleet to the mission the commander sends one to, which its client
// reads right after. They follow one fleet a window for each mission, start
// none, and leave the commander's fleet and its report as they were.
func TestLocal_GuildBots_FollowFleet(t *testing.T) {
	game, commander, guildID := guildBotsAtWork(t)
	ctx, now := context.Background(), serverNow()
	bots := len(guildBotsIn(guildID))
	var first uint32
	guildOperationAt(t, game, commander, guildID, now, func(tx *Tx, state *guildOperationState) error {
		members, err := tx.ListGuildOperationMembers(ctx, state.op.ID)
		if err != nil {
			return err
		}
		if len(members) != bots+1 {
			t.Fatalf("%d in the operation once it started, want the commander and %d bots", len(members), bots)
		}
		first = state.missions[0].EventID
		return nil
	})
	look := func() *protobuf.EVENT_BASE {
		t.Helper()
		client := fakeClient(commander)
		if err := game.handleRefreshGuildMission(client, &protobuf.CS_61023{EventTid: proto.Uint32(first)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_61024](t, client, 61024).GetEventInfo()
	}
	if got := look(); got.GetStartTime() != 0 || len(got.Shipinevent) != 0 {
		t.Fatalf("before the commander's fleet the mission has %d ships, started at %d", len(got.Shipinevent), got.GetStartTime())
	}

	got, ids := dispatchFleet(t, game, commander, first)
	if got != 0 {
		t.Fatalf("the commander's fleet: result %d", got)
	}
	info := look()
	users := map[uint32]int{}
	for _, ship := range info.Shipinevent {
		users[ship.GetUserId()]++
	}
	if len(users) != bots+1 || users[commander] != guildMissionMaxShips {
		t.Fatalf("%d members on the mission, want %d; %d ships of the commander's", len(users), bots+1, users[commander])
	}
	if len(info.Personship) != 1 || info.Personship[0].GetPageId() != 1 || !slices.Equal(info.Personship[0].ShipIds, ids) {
		t.Fatalf("the commander's fleets: %v, want %v", info.Personship, ids)
	}
	event := guildBaseEvents[first]
	length := float64(info.GetCompleteTime() - info.GetStartTime())
	alone := float64(event.Workload) / float64(guildEfficiencyBase)
	if length < alone/float64(guildEfficiencyMax) || length > alone {
		t.Fatalf("the mission takes %.0f s, alone %.0f", length, alone)
	}
	t.Logf("%d members, efficiency %d: %.1f h, %.1f h without fleets", len(users), info.GetEfficiency(), length/3600, alone/3600)

	// the same window: the commander's second fleet waits, and a second
	// member's doesn't bring the bots again
	if got, _ := dispatchFleet(t, game, commander, first); got == 0 {
		t.Fatal("two fleets in a window")
	}
	other := newTestCommander(t, game.DB, time.Now()).ID
	inTx(t, game, other, func(tx *Tx) error {
		return tx.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: other, GuildID: guildID, Duty: guildDutyOrdinary, JoinTime: uint32(now.Unix())})
	})
	joinGuildOperation(t, game, other)
	if got, _ := dispatchFleet(t, game, other, first); got != 0 {
		t.Fatalf("another member's fleet: result %d", got)
	}
	guildOperationAt(t, game, commander, guildID, now, func(tx *Tx, state *guildOperationState) error {
		if fleets := botFleets(state, first); !allSent(fleets, bots, 1) {
			t.Fatalf("the bots' fleets in the first window: %v", fleets)
		}
		for _, mission := range state.missions {
			if mission.EventID != first && (mission.StartTime != 0 || len(state.missionShips(mission.EventID)) != 0) {
				t.Fatalf("mission %d started without the commander", mission.EventID)
			}
		}
		return nil
	})

	// the next window: the tick has the bots follow it, asleep ones too with
	// operation_anytime
	next := startOfDay(now).AddDate(0, 0, 1).Add(time.Duration(guildDispatchResets[0])*time.Hour + time.Minute)
	guildOperationAt(t, game, commander, guildID, next, func(tx *Tx, state *guildOperationState) error {
		mission := state.mission(first)
		guildBotsConf.OperationAnytime = false
		night := startOfDay(next).AddDate(0, 0, 1).Add(3 * time.Hour)
		if err := guildBotsFollowFleet(tx, state, mission, night); err != nil {
			return err
		}
		if fleets := botFleets(state, first); !allSent(fleets, bots, 1) {
			t.Fatalf("the bots sent a fleet while offline: %v", fleets)
		}
		guildBotsConf.OperationAnytime = true
		if err := guildBotsFollowFleet(tx, state, mission, next); err != nil {
			return err
		}
		if fleets := botFleets(state, first); !allSent(fleets, bots, 2) {
			t.Fatalf("the bots' fleets in the second window: %v", fleets)
		}
		return nil
	})

	// the mission done: the commander has its report, and the bots go to the
	// next mission in the same window
	guildOperationAt(t, game, commander, guildID, next, func(tx *Tx, state *guildOperationState) error {
		if err := state.settle(ctx, tx.Queries, next.AddDate(0, 0, 9)); err != nil {
			return err
		}
		if mission := state.mission(first); mission.FinishedAt == 0 || mission.Score != guildScoreS {
			t.Fatalf("the first mission: finished at %d, score %d", mission.FinishedAt, mission.Score)
		}
		var second *db.GuildOperationMission
		for i := range state.missions {
			if mission := &state.missions[i]; mission.Position == 2 && guildBaseEvents[mission.EventID].SubType == 1 {
				second = mission
			}
		}
		second.StartTime, second.UpdatedAt = uint32(next.Unix()), uint32(next.Unix())
		if err := guildBotsFollowFleet(tx, state, second, next); err != nil {
			return err
		}
		if fleets := botFleets(state, second.EventID); !allSent(fleets, bots, 1) {
			t.Fatalf("the bots' fleets on the second mission: %v", fleets)
		}
		return nil
	})
	client := fakeClient(commander)
	if err := game.handleGuildReports(client, &protobuf.CS_61017{Index: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	reports := firstOne[*protobuf.SC_61018](t, client, 61018).Reports
	if len(reports) != 1 || reports[0].GetEventId() != first || reports[0].GetStatus() != guildReportUnlocked {
		t.Fatalf("the commander's reports: %v", reports)
	}
}

// TestLocal_GuildBots_TickFollowsWindows: between the commander's fleets the
// tick sends the bots' in every window of the missions already started, up to
// MISSION_MAX_FLEET_CNT, and starts none.
func TestLocal_GuildBots_TickFollowsWindows(t *testing.T) {
	game, commander, guildID := guildBotsAtWork(t)
	bots := len(guildBotsIn(guildID))
	now := serverNow()
	var first uint32
	guildOperationAt(t, game, commander, guildID, now, func(tx *Tx, state *guildOperationState) error {
		first = state.missions[0].EventID
		return nil
	})
	if got, _ := dispatchFleet(t, game, commander, first); got != 0 {
		t.Fatalf("the commander's fleet: result %d", got)
	}
	done, err := game.advanceGuildBots(context.Background(), now.Add(time.Second), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := done["fleets dispatched"]; n != 0 {
		t.Fatalf("%d more fleets in the same window", n)
	}
	next := startOfDay(now).AddDate(0, 0, 1).Add(time.Duration(guildDispatchResets[0])*time.Hour + time.Minute)
	if done, err = game.advanceGuildBots(context.Background(), next, nil); err != nil {
		t.Fatal(err)
	}
	guildOperationAt(t, game, commander, guildID, next, func(tx *Tx, state *guildOperationState) error {
		mission := state.mission(first)
		if mission.FinishedAt != 0 { // the shortest ones are over by the next window
			return nil
		}
		if fleets := botFleets(state, first); !allSent(fleets, bots, 2) || done["fleets dispatched"] != bots {
			t.Fatalf("the bots' fleets after the tick: %v (%v)", fleets, done)
		}
		return nil
	})
}

// TestLocal_GuildBots_BossOneBattleAway: with the bots, the boss is beaten in
// one battle of the commander, any battle, as soon as its client learns that it
// is up, however long everybody's fleets made its bar.
func TestLocal_GuildBots_BossOneBattleAway(t *testing.T) {
	game, commander, guildID := guildBotsAtWork(t)
	least := guildBotsConf.bossMin
	guildBotsConf.bossMin = guildBotsConf.bossMax // enough of them for the whole bar, whatever the draw
	t.Cleanup(func() { guildBotsConf.bossMin = least })
	now := serverNow()
	var first, last uint32
	guildOperationAt(t, game, commander, guildID, now, func(tx *Tx, state *guildOperationState) error {
		first = state.missions[0].EventID
		return nil
	})
	if got, _ := dispatchFleet(t, game, commander, first); got != 0 {
		t.Fatalf("sending the fleet: %d", got)
	}
	bots := len(guildBotsIn(guildID))
	guildOperationAt(t, game, commander, guildID, now, func(tx *Tx, state *guildOperationState) error {
		if got := state.participants(); got != bots+1 {
			t.Fatalf("%d members took part, want the commander and %d bots", got, bots)
		}
		for i := range state.missions { // all of them done
			mission := &state.missions[i]
			mission.StartTime, mission.FinishedAt = uint32(now.Unix()), uint32(now.Unix())
			if err := saveGuildMission(tx.ctx, tx.Queries, *mission); err != nil {
				return err
			}
			if mission.Position == state.lastPosition() && guildBaseEvents[mission.EventID].SubType == 1 {
				last = mission.EventID
			}
		}
		return nil
	})
	client := fakeClient(commander)
	if err := game.handleRefreshGuildMission(client, &protobuf.CS_61023{EventTid: proto.Uint32(last)}); err != nil {
		t.Fatal(err)
	}
	var boss db.GuildOperation
	guildOperationAt(t, game, commander, guildID, now, func(tx *Tx, state *guildOperationState) error {
		boss = state.op
		return nil
	})
	if !boss.BossActive || boss.BossHp != guildBossBar(boss.OperationID, bots+1) || boss.BossHp-boss.BossDamage != 150 {
		t.Fatalf("with %d bots the boss has %d of %d left", bots, boss.BossHp-boss.BossDamage, boss.BossHp)
	}
	ships, err := game.DB.ListShipsByCommander(t.Context(), commander)
	if err != nil {
		t.Fatal(err)
	}
	stage := guildBosses[boss.BossID].stage
	client = fakeClient(commander)
	if err := game.beginGuildBoss(client, &protobuf.CS_40001{System: proto.Uint32(systemGuild), Data: proto.Uint32(stage), ShipIdList: []uint32{ships[0].ID}}); err != nil {
		t.Fatal(err)
	}
	if err := game.finishGuildBoss(client, &protobuf.CS_40003{
		System: proto.Uint32(systemGuild), Data: proto.Uint32(stage), Score: proto.Uint32(1),
		EnemyInfo: []*protobuf.ENEMYINFO{{EnemyId: proto.Uint32(stage), DamageTaken: proto.Uint32(1), TotalHp: proto.Uint32(1_000_000)}},
	}); err != nil {
		t.Fatal(err)
	}
	if reply := firstOne[*protobuf.SC_40004](t, client, 40004); reply.GetResult() != 0 || reply.GetDropInfo()[0].GetNumber() != 150 {
		t.Fatalf("the last battle: %v", reply)
	}
	if _, err := game.DB.GetOpenGuildOperation(t.Context(), db.GetOpenGuildOperationParams{GuildID: guildID, Now: uint32(now.Unix())}); err == nil {
		t.Fatal("after the commander's battle the operation is still open")
	}
}
