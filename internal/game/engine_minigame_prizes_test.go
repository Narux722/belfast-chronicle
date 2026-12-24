package game

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// playHub sends an operation to a mini-game hub.
func playHub(t *testing.T, game *Game, commander, hub, cmd uint32, args ...uint32) *protobuf.SC_26104 {
	t.Helper()
	client := fakeClient(commander)
	if err := game.handleMiniGameOperation(client, &protobuf.CS_26103{Hubid: proto.Uint32(hub), Cmd: proto.Uint32(cmd), Args1: args}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_26104](t, client, 26104)
}

// finishHub leaves a hub with its rounds played.
func finishHub(t *testing.T, game *Game, commander uint32, hub miniGameHubConfig) {
	t.Helper()
	inTx(t, game, commander, func(tx *Tx) error {
		if _, err := miniGameHubStates(tx.ctx, tx.Queries, commander, hub.ID, time.Now()); err != nil {
			return err
		}
		for played := range hub.RewardNeed {
			if n, err := tx.CompleteMiniGameStage(tx.ctx, db.CompleteMiniGameStageParams{CommanderID: commander, HubID: hub.ID, UsedCnt: played}); err != nil || n == 0 {
				return fmt.Errorf("hub %d, round %d: %d rows, %v", hub.ID, played+1, n, err)
			}
		}
		return nil
	})
}

// TestEngine_MiniGame_NoFinalRewardTakenForNothing: the final reward of a hub gives
// something, or its rounds are known to have given it all; one nobody knows is refused,
// and can be claimed the day it is known. It was taken as given, with nothing: two
// invitations were lost.
func TestEngine_MiniGame_NoFinalRewardTakenForNothing(t *testing.T) {
	game := newGame(t)
	for _, id := range slices.Sorted(maps.Keys(miniGameHub)) {
		hub := miniGameHub[id]
		if len(hub.games) == 0 || hub.RewardNeed == 0 {
			continue
		}
		openTestHub(t, id, 60)
		commander := newTestCommander(t, game.DB, time.Now()).ID
		finishHub(t, game, commander, hub)
		reply := playHub(t, game, commander, id, miniGameUltimate)
		_, listed := miniGameStageDrops().finals[id]
		nothing := listed || hub.Reward == 0 && len(hub.ultimate) == 0
		switch {
		case reply.GetResult() != 0:
			t.Logf("hub %d (activity %d): its final reward isn't known, refused", id, hub.ActID)
			if states, err := miniGameHubStates(t.Context(), game.DB.Queries, commander, id, time.Now()); err != nil || states[id].row.Ultimate != 0 {
				t.Errorf("hub %d is refused and marked as taken: %v", id, err)
			}
		case len(reply.GetAwardList()) == 0 && !nothing:
			t.Errorf("hub %d (activity %d): its final reward is taken as given and gives nothing", id, hub.ActID)
		}
	}
	for hub, want := range map[uint32][2]uint32{
		3: {dropTypeEquip, 89060}, 32: {dropTypeItem, 60235}, 55: {dropTypeItem, 60491},
	} {
		drops, _ := miniGameFinal(miniGameHub[hub])
		if len(drops) != 1 || drops[0][0] != want[0] || drops[0][1] != want[1] {
			t.Errorf("hub %d's final reward: %v, want %v", hub, drops, want)
		}
	}
}

// TestEngine_MiniGame_NothingTwice: no hub gives at the end what its last round just
// gave: the Small Hot Spring of Operation Hot Spring came twice.
func TestEngine_MiniGame_NothingTwice(t *testing.T) {
	for _, id := range slices.Sorted(maps.Keys(miniGameHub)) {
		hub := miniGameHub[id]
		final, known := miniGameFinal(hub)
		if !known || hub.RewardNeed == 0 {
			continue
		}
		for _, drop := range miniGameRound(hub, nil, hub.RewardNeed-1) {
			if slices.ContainsFunc(final, func(f []uint32) bool { return f[0] == drop.GetType() && f[1] == drop.GetId() }) {
				t.Errorf("hub %d gives %d:%d with its last round and at the end", id, drop.GetType(), drop.GetId())
			}
		}
	}
}

// TestEngine_MiniGame_EveryPrizeCanBeHeld: what server/minigame_stage_drops.json gives is
// something the commander can keep.
func TestEngine_MiniGame_EveryPrizeCanBeHeld(t *testing.T) {
	file := miniGameStageDrops()
	check := func(what string, id uint32, lists ...[][]uint32) {
		for _, list := range lists {
			for _, drop := range resolveMysteryDrops(configDrops(list)) {
				if !mailStorable(drop.GetType(), drop.GetId()) {
					t.Errorf("%s %d gives %d:%d, which nothing keeps", what, id, drop.GetType(), drop.GetId())
				}
			}
		}
	}
	for id, rounds := range file.games {
		check("game", id, rounds...)
	}
	for id, rounds := range file.hubs {
		check("hub", id, rounds...)
	}
	for id, tiers := range file.tiers {
		check("tier of hub", id, tiers...)
	}
	for id, final := range file.finals {
		check("end of hub", id, final)
	}
	if len(file.hubs) == 0 || len(file.finals) == 0 || len(file.tiers) == 0 {
		t.Error("the file was not read")
	}
}

// TestEngine_MiniGame_PrizeOfTheTier: the stands of Summer Festival give what the client's
// help says for each tier, the last one for whoever reaches none. They gave the stamp
// alone.
func TestEngine_MiniGame_PrizeOfTheTier(t *testing.T) {
	for id, hub := range miniGameHub { // the ones whose rounds have several tiers
		if _, exists := activityConfigs[hub.ActID]; !exists && id == 28 {
			continue // the fireworks of 2022, whose activity (4204) no table has and whose prizes no source says
		}
		if tiers := gamedata.IDs(hub.Signets); len(tiers) > 1 && len(miniGameStageDrops().tiers[id]) != len(tiers) {
			t.Errorf("hub %d has %d tiers and the file %d", id, len(tiers), len(miniGameStageDrops().tiers[id]))
		}
	}
	openTestHub(t, 1, 10)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	for _, c := range []struct{ tier, coins, food uint32 }{{1, 150, 1}, {2, 130, 1}, {3, 110, 0}, {4, 100, 0}, {0, 100, 0}} {
		reply := playHub(t, game, commander, 1, miniGameComplete, c.tier, 0, 2)
		if reply.GetResult() != 0 {
			t.Fatalf("tier %d: result %d", c.tier, reply.GetResult())
		}
		if coins, food := givenOf(reply.GetAwardList(), dropTypeResource, ResourceGold), givenOf(reply.GetAwardList(), dropTypeItem, 50004); coins != c.coins || food != c.food {
			t.Errorf("tier %d: %d coins and %d of food, want %d and %d", c.tier, coins, food, c.coins, c.food)
		}
	}
}

// TestEngine_MiniGame_RoundsOfTheirRun: a hub whose run gave another list than the one the
// client kept gives its own.
func TestEngine_MiniGame_RoundsOfTheirRun(t *testing.T) {
	for _, c := range []struct{ hub, round, kind, id, count uint32 }{
		{21, 1, dropTypeItem, 59798, 1},      // Juju Wrangler, 2021
		{23, 6, dropTypeItem, 20012, 2},      // Manjuu Salvaging Crew
		{36, 0, dropTypeResource, 523, 150},  // Operation Hot Spring, with its points
		{36, 6, dropTypeFurniture, 95128, 1}, // and its own list
		{42, 6, dropTypeEquipSkin, 1300, 1},  // Sweet Workshop, 2023
		{57, 1, dropTypeItem, 50004, 10},     // Manjuu Cake Tower
	} {
		if got := givenOf(miniGameRound(miniGameHub[c.hub], nil, c.round), c.kind, c.id); got != c.count {
			t.Errorf("hub %d, round %d: %d of %d:%d, want %d", c.hub, c.round+1, got, c.kind, c.id, c.count)
		}
	}
}
