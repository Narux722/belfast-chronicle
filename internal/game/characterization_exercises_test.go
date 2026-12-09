//go:build !core

package game

// Exercise bots (exercise.go, admin_social.go and exercisebots.go):
// positions, rivals and ranking with and without bots.

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// positionExpected is a commander's place with score among the bots: by
// score, and on a tie after the lower ids.
func positionExpected(commanderID uint32, score int64) uint32 {
	place := uint32(1)
	for _, bot := range exerciseBotList {
		if int64(bot.score) > score || (int64(bot.score) == score && bot.id < commanderID) {
			place++
		}
	}
	return place
}

func TestCharacterization_Exercises_Positions(t *testing.T) {
	t.Run("with_bots", func(t *testing.T) {
		if len(exerciseBotList) == 0 {
			t.Fatal("real exercise_bots.json without bots")
		}
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		standings, err := listExerciseStandings(context.Background(), game.DB.Queries, dayShop)
		if err != nil {
			t.Fatal(err)
		}
		if len(standings) != 1+len(exerciseBotList) {
			t.Fatalf("%d positions, expected %d", len(standings), 1+len(exerciseBotList))
		}
		for i := 1; i < len(standings); i++ {
			a, b := standings[i-1], standings[i]
			if a.Score < b.Score || (a.Score == b.Score && a.ID > b.ID) {
				t.Fatalf("order: %d (%d) before %d (%d)", a.ID, a.Score, b.ID, b.Score)
			}
		}
		if got, want := standings.rank(c.ID), positionExpected(c.ID, 0); got != want {
			t.Fatalf("the new commander is %d, expected %d", got, want)
		}
		t.Logf("%d bots; the new commander stays %d", len(exerciseBotList), standings.rank(c.ID))
	})
	t.Run("without_bots", func(t *testing.T) {
		if err := withConfig(t, exerciseBotsFile, withEnabled(t, exerciseBotsFile, false), loadExerciseBots); err != nil {
			t.Fatal(err)
		}
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		standings, err := listExerciseStandings(context.Background(), game.DB.Queries, dayShop)
		if err != nil {
			t.Fatal(err)
		}
		if len(standings) != 1 || standings.rank(c.ID) != 1 {
			t.Fatalf("standings %v", standings)
		}
	})
}

// rivals picks the commander's rivals as on asking for them again.
func rivals(t *testing.T, game *Game, commanderID uint32) ([]*protobuf.TARGETINFO, exerciseStandings) {
	t.Helper()
	standings, err := listExerciseStandings(context.Background(), game.DB.Queries, dayShop)
	if err != nil {
		t.Fatal(err)
	}
	r, err := game.pickRivals(context.Background(), game.DB.Queries, standings, commanderID, dayShop)
	if err != nil {
		t.Fatal(err)
	}
	return r, standings
}

// nearby are the ids of the n positions closest to the commander: first
// those above (from the closest), then those below.
func nearby(standings exerciseStandings, commanderID uint32, n int) []uint32 {
	place := int(standings.rank(commanderID)) - 1
	var ids []uint32
	for i := place - 1; i >= 0 && len(ids) < n; i-- {
		ids = append(ids, standings[i].ID)
	}
	for i := place + 1; i < len(standings) && len(ids) < n; i++ {
		ids = append(ids, standings[i].ID)
	}
	return ids
}

func TestCharacterization_Exercises_Rivals(t *testing.T) {
	check := func(t *testing.T, r []*protobuf.TARGETINFO, standings exerciseStandings, well []uint32) {
		t.Helper()
		if len(r) != min(exerciseRivals, len(well)) {
			t.Fatalf("%d rivals, pool %v", len(r), well)
		}
		for i, rival := range r {
			if !slices.Contains(well, rival.GetId()) {
				t.Errorf("rival %d outside the pool %v", rival.GetId(), well)
			}
			if rival.GetRank() != standings.rank(rival.GetId()) {
				t.Errorf("rival %d with rank %d, it is %d", rival.GetId(), rival.GetRank(), standings.rank(rival.GetId()))
			}
			if i > 0 && r[i-1].GetRank() > rival.GetRank() {
				t.Error("rivals not sorted by rank")
			}
			if exerciseBotOf(rival.GetId()) == nil || len(rival.GetVanguardShipList())+len(rival.GetMainShipList()) == 0 {
				t.Errorf("rival %d without a bot fleet", rival.GetId())
			}
		}
	}
	t.Run("pool_equal_to_rivals", func(t *testing.T) {
		if err := withConfig(t, exerciseBotsFile, withFields(t, exerciseBotsFile, map[string]any{"enabled": true, "rival_pool": exerciseRivals}), loadExerciseBots); err != nil {
			t.Fatal(err)
		}
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		r, standings := rivals(t, game, c.ID)
		well := nearby(standings, c.ID, exerciseRivals)
		check(t, r, standings, well)
	})
	t.Run("real_config", func(t *testing.T) {
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		r, standings := rivals(t, game, c.ID)
		check(t, r, standings, nearby(standings, c.ID, exerciseRivalPool))
		t.Logf("pool %d, %d rivals", exerciseRivalPool, len(r))
	})
	t.Run("without_bots", func(t *testing.T) {
		if err := withConfig(t, exerciseBotsFile, withEnabled(t, exerciseBotsFile, false), loadExerciseBots); err != nil {
			t.Fatal(err)
		}
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		if r, _ := rivals(t, game, c.ID); len(r) != 0 {
			t.Fatalf("%d rivals without bots or other commanders", len(r))
		}
	})
}

// The season (CS_18001) keeps the rivals; the panel shows them as bots.
func TestCharacterization_Exercises_SeasonAndPanel(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	client := fakeClient(c.ID)
	if err := game.handleSeasonInfo(client, &protobuf.CS_18001{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	season := firstOne[*protobuf.SC_18002](t, client, 18002)
	if len(season.GetTargetList()) != exerciseRivals {
		t.Fatalf("%d rivales", len(season.GetTargetList()))
	}
	// asking for it again does not draw them again
	client = fakeClient(c.ID)
	if err := game.handleSeasonInfo(client, &protobuf.CS_18001{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	other := firstOne[*protobuf.SC_18002](t, client, 18002)
	for i, r := range other.GetTargetList() {
		if r.GetId() != season.GetTargetList()[i].GetId() {
			t.Fatalf("the rivals changed: %d -> %d", season.GetTargetList()[i].GetId(), r.GetId())
		}
	}
	view, err := game.Exercise(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Rivals) != exerciseRivals {
		t.Fatalf("the panel shows %d rivals", len(view.Rivals))
	}
	for _, r := range view.Rivals {
		if !r.Bot || r.Tier == "" {
			t.Errorf("the panel's rival %d: bot %v, tier %q", r.ID, r.Bot, r.Tier)
		}
	}
}

func TestCharacterization_Exercises_Ranking(t *testing.T) {
	ranking := func(t *testing.T) []*protobuf.ARENARANK {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		client := fakeClient(c.ID)
		if err := game.handleArenaRank(client, &protobuf.CS_18006{Type: proto.Uint32(0)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_18007](t, client, 18007).GetArenaRankLsit()
	}
	t.Run("with_bots", func(t *testing.T) {
		list := ranking(t)
		if len(list) != min(1+len(exerciseBotList), exerciseRankListMax) {
			t.Fatalf("%d in the ranking", len(list))
		}
		bots := 0
		for _, r := range list {
			if bot := exerciseBotOf(r.GetId()); bot != nil {
				bots++
				if r.GetDisplay().GetIcon() != bot.icon || r.GetName() != bot.name {
					t.Errorf("bot %d: %v", r.GetId(), r)
				}
			}
		}
		if bots != len(exerciseBotList) {
			t.Fatalf("%d bots in the ranking, there are %d", bots, len(exerciseBotList))
		}
	})
	t.Run("without_bots", func(t *testing.T) {
		if err := withConfig(t, exerciseBotsFile, withEnabled(t, exerciseBotsFile, false), loadExerciseBots); err != nil {
			t.Fatal(err)
		}
		if list := ranking(t); len(list) != 1 {
			t.Fatalf("%d in the ranking", len(list))
		}
	})
}
