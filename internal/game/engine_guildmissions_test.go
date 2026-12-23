package game

import (
	"math"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// guildAtWork is a guild of its commander alone with an operation just
// started and joined, as the official server has them.
type guildAtWork struct {
	t         *testing.T
	game      *Game
	commander uint32
	guild     uint32
	start     time.Time
}

func newGuildAtWork(t *testing.T, operation uint32) *guildAtWork {
	t.Helper()
	official(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, guildCreateCost) })
	client := fakeClient(c.ID)
	if err := game.handleCreateGuild(client, &protobuf.CS_60001{
		Faction: proto.Uint32(guildFactionAzurLane), Policy: proto.Uint32(guildPolicyPower), Name: proto.String("At work"), Manifesto: proto.String(""),
	}); err != nil {
		t.Fatal(err)
	}
	g := &guildAtWork{t: t, game: game, commander: c.ID, guild: firstOne[*protobuf.SC_60002](t, client, 60002).GetId(), start: serverNow()}
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := createGuildOperation(tx.ctx, tx.Queries, g.guild, operation, g.start); err != nil {
			return err
		}
		state, _, err := openGuildOperation(tx.ctx, tx.Queries, g.guild, g.start)
		if err != nil {
			return err
		}
		return tx.JoinGuildOperation(tx.ctx, db.JoinGuildOperationParams{OperationID: state.op.ID, CommanderID: c.ID, JoinedAt: uint32(g.start.Unix())})
	})
	return g
}

// at runs fn on the operation settled to after its start.
func (g *guildAtWork) at(after time.Duration, fn func(tx *Tx, state *guildOperationState)) {
	g.t.Helper()
	now := g.start.Add(after)
	inTx(g.t, g.game, g.commander, func(tx *Tx) error {
		state, open, err := openGuildOperation(tx.ctx, tx.Queries, g.guild, now)
		if err != nil || !open {
			g.t.Fatalf("no operation at %v: %v", after, err)
		}
		if err := state.settle(tx.ctx, tx.Queries, now); err != nil {
			return err
		}
		fn(tx, state)
		return nil
	})
}

// send adds a fleet of that efficiency, of whom, to the first mission: what
// handleGuildDispatch does with it.
func (g *guildAtWork) send(tx *Tx, state *guildOperationState, after time.Duration, whom, fleet, efficiency uint32) {
	g.t.Helper()
	mission, at := &state.missions[0], uint32(g.start.Add(after).Unix())
	if mission.StartTime == 0 {
		mission.StartTime, mission.UpdatedAt = at, at
	}
	mission.Efficiency += efficiency
	if err := saveGuildMission(tx.ctx, tx.Queries, *mission); err != nil {
		g.t.Fatal(err)
	}
	if err := tx.AddGuildMissionShip(tx.ctx, db.AddGuildMissionShipParams{
		OperationID: state.op.ID, EventID: mission.EventID, CommanderID: whom, Fleet: fleet, Slot: 1,
		ShipID: whom*10 + fleet, TemplateID: 101171, SkinID: 101170, Level: 100, Efficiency: efficiency, DispatchedAt: at,
	}); err != nil {
		g.t.Fatal(err)
	}
}

// TestEngine_Guild_MissionSpeedIsRetroactive: the EN wiki's own example. At
// half of its base time with next to no efficiency, a mission reaches the one
// that doubles its speed: it is done there and then, and its report says so.
func TestEngine_Guild_MissionSpeedIsRetroactive(t *testing.T) {
	g := newGuildAtWork(t, 1)
	var base, half time.Duration
	g.at(0, func(tx *Tx, state *guildOperationState) {
		event := guildBaseEvents[state.missions[0].EventID]
		base = time.Duration(event.Workload/guildEfficiencyBase) * time.Second
		half = base / 2
		g.send(tx, state, 0, g.commander, 1, 1)
	})
	g.at(half, func(tx *Tx, state *guildOperationState) {
		mission := state.missions[0]
		if done := mission.Work / float64(guildBaseEvents[mission.EventID].Workload); mission.FinishedAt != 0 || math.Abs(done-.5) > .01 {
			t.Fatalf("at half its time: %.3f done, finished at %d", done, mission.FinishedAt)
		}
		g.send(tx, state, half, g.commander, 2, guildEfficiencyNormal/2)
		info := state.eventBase(state.missions[0], g.commander)
		if info.GetStartTime() != mission.StartTime || info.GetCompleteTime() > uint32(g.start.Add(half).Unix()) {
			t.Errorf("the client is told %d to %d, %d s long, started %d", info.GetStartTime(), info.GetCompleteTime(), info.GetCompleteTime()-info.GetStartTime(), mission.StartTime)
		}
	})
	g.at(half, func(tx *Tx, state *guildOperationState) {
		mission := state.missions[0]
		if mission.FinishedAt != uint32(g.start.Add(half).Unix()) {
			t.Fatalf("with the efficiency that doubles the speed: finished at %d, want %d (%.3f done)", mission.FinishedAt, g.start.Add(half).Unix(), mission.Work/float64(guildBaseEvents[mission.EventID].Workload))
		}
		for _, node := range state.nodes {
			if node.EventID == mission.EventID && node.Status == guildNodeAhead {
				t.Errorf("node at %d %% never passed", node.Position)
			}
		}
		reports, err := tx.ListGuildReportsAfter(tx.ctx, db.ListGuildReportsAfterParams{GuildID: g.guild, Count: 10})
		if err != nil || len(reports) != 1 {
			t.Fatalf("%d reports, want one: %v", len(reports), err)
		}
	})
}

// TestEngine_Guild_MissionOfAMemberWhoLeft: a fleet that leaves with its
// member slows the mission down but takes nothing back of what was done, and
// one that had its time ends when the time left says.
func TestEngine_Guild_MissionOfAMemberWhoLeft(t *testing.T) {
	g := newGuildAtWork(t, 1)
	const other = 9_000_001
	g.at(0, func(tx *Tx, state *guildOperationState) {
		g.send(tx, state, 0, g.commander, 1, 1)
		g.send(tx, state, 0, other, 1, guildEfficiencyNormal/2)
	})
	var work, workload float64
	g.at(4*time.Hour, func(tx *Tx, state *guildOperationState) {
		work, workload = state.missions[0].Work, float64(guildBaseEvents[state.missions[0].EventID].Workload)
		if want := 2 * float64(guildEfficiencyBase) * 4 * 3600; math.Abs(work-want) > want/100 {
			t.Fatalf("four hours at twice the speed: %v, want %v", work, want)
		}
		if err := state.withdraw(tx.ctx, tx.Queries, other, g.start.Add(4*time.Hour)); err != nil {
			t.Fatal(err)
		}
	})
	g.at(5*time.Hour, func(tx *Tx, state *guildOperationState) {
		if mission := state.missions[0]; mission.Efficiency != 1 || mission.Work != work || mission.FinishedAt != 0 {
			t.Fatalf("an hour later: %v done, was %v; efficiency %d", mission.Work, work, mission.Efficiency)
		}
	})
	end := time.Duration(workload/float64(guildEfficiencyBase)) * time.Second
	g.at(end, func(tx *Tx, state *guildOperationState) {
		if mission := state.missions[0]; mission.FinishedAt == 0 || mission.FinishedAt > uint32(g.start.Add(end).Unix()) {
			t.Fatalf("at its base time: finished at %d, %v of %v done", mission.FinishedAt, mission.Work, workload)
		}
	})
}
