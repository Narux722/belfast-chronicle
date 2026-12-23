package game

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// storyChapterRewards are the CN and JP wikis' lists of the story's missions:
// coins, tokens, Emergency Repair Packs and Complete Repair Packs, the same in
// every mission of a chapter.
var storyChapterRewards = map[uint32][4]uint32{
	20: {100, 5, 1, 0},
	21: {200, 5, 1, 0},
	22: {500, 5, 1, 1},
	23: {1000, 10, 1, 1},
	26: {1500, 10, 1, 1},
}

// siteReward is what "Investigate Siren Research Facility" shows, in coins.
const siteReward = 100

func missionReward(t *testing.T, id uint32) map[[2]uint32]uint32 {
	t.Helper()
	if id/1000 == 3 {
		return map[[2]uint32]uint32{{dropTypeWorldItem, worldItemCoins}: siteReward}
	}
	list, ok := storyChapterRewards[id/100]
	if !ok {
		t.Fatalf("no wiki has mission %d", id)
	}
	want := map[[2]uint32]uint32{
		{dropTypeWorldItem, worldItemCoins}: list[0], {dropTypeWorldItem, worldItemTokens}: list[1], {dropTypeWorldItem, worldItemRepair}: list[2],
	}
	if list[3] > 0 {
		want[[2]uint32{dropTypeWorldItem, worldItemCompleteRepair}] = list[3]
	}
	if id == 2607 { // the last one brings the operation's commemorative medal, a piece of furniture
		want[[2]uint32{dropTypeFurniture, 212}] = 1
	}
	return want
}

func dropCounts(drops []*protobuf.DROPINFO) map[[2]uint32]uint32 {
	counts := map[[2]uint32]uint32{}
	for _, drop := range drops {
		counts[[2]uint32{drop.GetType(), drop.GetId()}] += drop.GetNumber()
	}
	return counts
}

// TestOracle_Siren_MissionRewards: every mission of the story and of the
// research facilities is paid by the event that closes it, what the wikis list,
// but 1-1, which they list without a reward.
func TestOracle_Siren_MissionRewards(t *testing.T) {
	official(t)
	rng := rand.New(rand.NewPCG(1, 1))
	missions := 0
	for id, config := range worldTasks {
		if config.Drop != 0 || len(config.Show) == 0 {
			continue
		}
		drop := worldPaidMissions()[id]
		if id == 2050 {
			if drop != 0 {
				t.Errorf("1-1 is paid by drop %d", drop)
			}
			continue
		}
		missions++
		if drop == 0 {
			t.Errorf("mission %d: nothing pays it", id)
			continue
		}
		if got, want := dropCounts(worldEventLoot(rng, drop, 1, worldZoneExplorable)), missionReward(t, id); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("mission %d, drop %d: %v, want %v", id, drop, got, want)
		}
	}
	if missions != 31+12 {
		t.Errorf("%d missions, want the 31 of the story and the 12 facilities", missions)
	}
}

// TestOracle_Siren_StoryFleets: the coins a story map's fleets left in
// recordings of the official game, the least and the most seen by chapter: the
// "Pawns" and the large fleets of chapters 1, 2, 4 and 5. The
// engine's are within a fifth of them.
func TestOracle_Siren_StoryFleets(t *testing.T) {
	official(t)
	for drop, seen := range map[uint32][2]uint32{
		1003101: {21, 35}, 1003201: {22, 38}, 1003401: {115, 206}, 1003501: {210, 295},
		1003102: {71, 79}, 1003104: {71, 79}, 1003202: {121, 130}, 1003402: {712, 744}, 1003502: {1063, 1363},
	} {
		most := uint32(0)
		for seed := range uint64(300) {
			drops := worldEventLoot(worldRand(seed), drop, 1, worldZoneExplorable)
			if len(drops) != 1 || drops[0].GetType() != dropTypeWorldItem || drops[0].GetId() != worldItemCoins {
				t.Fatalf("drop %d gives %v", drop, drops)
			}
			most = max(most, drops[0].GetNumber())
			if n := float64(drops[0].GetNumber()); n < float64(seen[0])*0.8 || n > float64(seen[1])*1.2 {
				t.Fatalf("drop %d gives %v coins, %v were seen", drop, n, seen)
			}
		}
		if most < seen[0] {
			t.Errorf("drop %d gives %d coins at most, %v were seen", drop, most, seen)
		}
	}
}

// TestEngine_Siren_ClosingEventPays: the events themselves, run whole: the ones
// with a boss's drop before the mission's, the ones without the next mission, and
// the one a facility ends with.
func TestEngine_Siren_ClosingEventPays(t *testing.T) {
	official(t)
	for _, c := range []struct{ event, mission uint32 }{
		{20330, 2000}, {20740, 2004}, {21020, 2100}, {21530, 2105}, {22440, 2204}, {23210, 2302}, {26311, 2603}, {26730, 2607}, {89111, 3101},
	} {
		op := &worldOp{state: &worldState{}, m: &worldMap{RandomID: 203, TemplateID: worldRandomMaps[203].Templates[0][0]}, rng: worldRand(1)}
		drops := eventEffects(c.event, worldEffectDrop)
		if len(drops) == 0 {
			t.Fatalf("event %d drops nothing", c.event)
		}
		op.dropAwards(effectParams(drops[len(drops)-1]))
		if got, want := dropCounts(op.drops), missionReward(t, c.mission); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("event %d closes mission %d and gives %v, want %v", c.event, c.mission, got, want)
		}
	}
}

// TestEngine_Siren_MissionArrears: a world of a server that didn't pay the
// missions gets the rewards it lacks the first time it is asked for, once, with
// a mail; the missions a server paid when they were handed in aren't paid again,
// and neither is anything in a world that starts now.
func TestEngine_Siren_MissionArrears(t *testing.T) {
	official(t)
	unpaid, before := worldMissionsUnpaidSince+1, worldMissionsUnpaidSince-1
	for _, c := range []struct {
		name  string
		tasks []worldTask
		paid  []uint32
	}{
		{"nothing closed", []worldTask{{ID: 2050, AcceptTime: 1, SubmitTime: unpaid, Progress: 1}, {ID: 2000, AcceptTime: unpaid}}, nil},
		{"closed before", []worldTask{{ID: 2000, AcceptTime: 1, SubmitTime: before, Progress: 1}}, nil},
		{"both", []worldTask{{ID: 2000, AcceptTime: 1, SubmitTime: before, Progress: 1}, {ID: 2001, AcceptTime: 1, SubmitTime: unpaid, Progress: 1}}, []uint32{2001}},
		{"closed and not handed in", []worldTask{{ID: 2002, AcceptTime: 1, Progress: 1}}, []uint32{2002}},
		{"the end of the story and a facility", []worldTask{{ID: 2607, AcceptTime: 1, SubmitTime: unpaid, Progress: 1}, {ID: 3101, AcceptTime: 1, SubmitTime: unpaid, Progress: 1}}, []uint32{2607, 3101}},
	} {
		game := newGame(t)
		commander := newTestCommander(t, game.DB, time.Now())
		worldOfTest(t, game, commander.ID, 2, c.tasks...)
		want := map[[2]uint32]uint32{}
		for _, id := range c.paid {
			for item, n := range missionReward(t, id) {
				want[item] += n
			}
		}
		for visit := range 2 {
			if err := game.handleWorldState(fakeClient(commander.ID), &protobuf.CS_33000{Type: proto.Uint32(0)}); err != nil {
				t.Fatal(err)
			}
			inTx(t, game, commander.ID, func(tx *Tx) error {
				state, err := tx.worldState(time.Now())
				if err != nil {
					return err
				}
				for item, n := range want {
					if item[0] == dropTypeWorldItem && state.item(item[1]) != n {
						t.Errorf("%s, visit %d: %d of item %d, want %d", c.name, visit, state.item(item[1]), item[1], n)
					}
				}
				if len(c.paid) == 0 && len(state.Items) != 0 {
					t.Errorf("%s, visit %d: items %v", c.name, visit, state.Items)
				}
				if !state.MissionsPaid || !state.reset(time.Now()).MissionsPaid {
					t.Errorf("%s, visit %d: it would be paid again", c.name, visit)
				}
				return nil
			})
			mails, err := game.DB.ListInboxMails(t.Context(), commander.ID)
			if err != nil {
				t.Fatal(err)
			}
			if (len(mails) == 1) != (len(c.paid) > 0) || len(mails) > 1 {
				t.Fatalf("%s, visit %d: %d mails", c.name, visit, len(mails))
			}
			if slices.Contains(c.paid, 2607) && fmt.Sprint(mails[0].Attachments) != "[[5 212 1]]" {
				t.Errorf("%s: the medal's mail brings %v", c.name, mails[0].Attachments)
			}
		}
	}
	state := &worldState{}
	state.startOperation(time.Now())
	if !state.MissionsPaid {
		t.Error("a world that starts now would get arrears")
	}
}
