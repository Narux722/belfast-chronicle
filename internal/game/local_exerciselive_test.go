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

// The clients of the tests have no queue to run a look on: none comes.
func init() { exerciseLiveEvery = 24 * time.Hour }

// TestLocal_ExerciseLive_PageFollowsTheLadder: a commander that was sent its
// season gets its standing and the same rivals again as the bots move, and
// nothing while nothing changed.
func TestLocal_ExerciseLive_PageFollowsTheLadder(t *testing.T) {
	setClock := clockAt(t)
	setClock(0)
	census := shippedCensus(t)
	setExerciseLadder(census, exerciseLadderConfig{})
	t.Cleanup(func() { setExerciseLadder(nil, exerciseLadderConfig{}) })
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	// a commander in the middle of the standings: the bots around it play
	// all day (the weakest ones, a new commander's rivals, hardly score)
	var rivals db.IDList
	setScore := func() {
		t.Helper()
		if err := game.DB.InTx(context.Background(), func(queries *db.Queries) error {
			state, err := loadExercise(context.Background(), queries, commander.ID, time.Now())
			if err != nil {
				return err
			}
			state.Score, state.Rivals = 900, rivals
			return saveExercise(context.Background(), queries, state)
		}); err != nil {
			t.Fatal(err)
		}
	}
	setScore()
	client := fakeClient(commander.ID)
	if err := game.handleSeasonInfo(client, &protobuf.CS_18001{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	sent := firstOne[*protobuf.SC_18002](t, client, 18002)
	known, watched := exerciseWatches.Load(client)
	if !watched || len(sent.GetTargetList()) != exerciseRivals {
		t.Fatalf("watched %v, %d rivals", watched, len(sent.GetTargetList()))
	}
	watch := known.(*exerciseWatch)
	for _, rival := range sent.GetTargetList() {
		rivals = append(rivals, rival.GetId())
	}
	ids := func(list []*protobuf.TARGETINFO) (out []uint32) {
		for _, rival := range list {
			out = append(out, rival.GetId())
		}
		return out
	}

	// the server's clock moved on, as "$ day" does: the standings are the
	// ladder's at that time
	look := func(hours int) []sentOne {
		t.Helper()
		setClock(int64(hours) * 3600)
		setScore() // the commander's season moved with the clock, as "$ day" moves what is stored
		fresh := fakeClient(commander.ID)
		if err := game.pushExerciseStandings(fresh, watch, time.Now()); err != nil {
			t.Fatal(err)
		}
		return sentPackets(t, fresh)
	}

	// looked at again at once: nothing to say
	if got := look(0); len(got) != 0 {
		t.Errorf("%d messages with nothing changed", len(got))
	}

	// the next day and a half, past two refills at least
	if l := exerciseLadder.Load(); l.end-serverNow().Unix() < int64(37*time.Hour/time.Second) {
		t.Skip("the season ends within the hours looked at")
	}
	pushes := 0
	for hour := 3; hour <= 36; hour += 3 {
		list := look(hour)
		if len(list) > 1 {
			t.Fatalf("%d messages from one look", len(list))
		}
		for _, push := range list {
			pushes++
			if !slices.Equal(ids(push.Msg.(*protobuf.SC_18005).GetTargetList()), ids(sent.GetTargetList())) {
				t.Errorf("hour %d: other rivals", hour)
			}
		}
	}
	if pushes == 0 {
		t.Error("the page never moved in a day and a half")
	}
}

// TestLocal_Census_EachFleetIsOneBots: no two bots have the same fleet, so
// no two rivals of a list show the same one, and a rival's fleet has ships of
// its own next to the others'.
func TestLocal_Census_EachFleetIsOneBots(t *testing.T) {
	census := shippedCensus(t)
	owner := map[*censusFleet]uint32{}
	for _, bot := range census.bots {
		for _, fleet := range bot.fleets {
			if other, taken := owner[fleet]; taken {
				t.Errorf("fleet %d is bot %d's and bot %d's", fleet.id, other, bot.n)
			}
			owner[fleet] = bot.n
		}
	}
	if len(owner) != len(census.fleets) {
		t.Errorf("%d of %d fleets have a bot", len(owner), len(census.fleets))
	}
	crew := func(fleet *censusFleet) map[uint32]bool {
		out := map[uint32]bool{}
		for _, ship := range slices.Concat(fleet.main, fleet.vanguard) {
			out[shipGroup(ship.GetTemplateId())] = true
		}
		return out
	}
	// the standings' neighbors by strength, as a commander's rivals are
	// drawn: the bots come strongest first
	same, pairs := 0, 0
	for refill := range 6 {
		for i, bot := range census.bots {
			mine := crew(bot.fleetAt(refill))
			for _, other := range census.bots[i+1 : min(i+13, len(census.bots))] {
				shared := 0
				for group := range crew(other.fleetAt(refill)) {
					if mine[group] {
						shared++
					}
				}
				pairs++
				if shared >= 4 {
					same++
				}
			}
		}
	}
	if same*200 > pairs {
		t.Errorf("%d of %d pairs of neighbors share four ships or more", same, pairs)
	}
}

// TestLocal_Census_MetaShipsAreRepaired: a META ship of a bot carries every
// repair of its rigging.
func TestLocal_Census_MetaShipsAreRepaired(t *testing.T) {
	census := shippedCensus(t)
	seen := 0
	for _, fleet := range census.fleets {
		for _, ship := range slices.Concat(fleet.main, fleet.vanguard) {
			config, meta := metaShips[ownableShips[ship.GetTemplateId()].GroupType]
			if !meta {
				if len(ship.GetMetaRepairList()) != 0 {
					t.Errorf("ship %d is no META ship and has repairs", ship.GetTemplateId())
				}
				continue
			}
			seen++
			want := 0
			for _, repairs := range config.repairs() {
				want += len(repairs)
			}
			if got := len(ship.GetMetaRepairList()); got != want || want == 0 {
				t.Errorf("META ship %d has %d repairs of %d", ship.GetTemplateId(), got, want)
			}
		}
	}
	if seen == 0 {
		t.Error("no META ship in the census")
	}
}
