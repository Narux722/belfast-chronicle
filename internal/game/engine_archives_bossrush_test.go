package game

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOracle_FilesBossRush_Data: the server's boss rush archives are the
// client's re_map_template rows played through their activity
// (activity_type 3 or 4), with their series and each one's progress.
func TestOracle_FilesBossRush_Data(t *testing.T) {
	client := tableClient(t, "re_map_template")
	rushes, err := archiveRushes()
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for id, theRow := range client {
		row, _ := theRow.(map[string]any)
		if row == nil {
			continue
		}
		kind, _ := row["activity_type"].(float64)
		activity, _ := row["activity_id"].(float64)
		if kind != remasterTypeSEA && kind != remasterTypeSIA {
			continue
		}
		seen++
		rush, ok := rushes[uint32(activity)]
		// the client's lists come as position maps (normalizeTest)
		series, _ := row["config_data"].(map[string]any)
		theProgress, _ := row["chapter_progress"].(map[string]any)
		if !ok || len(rush.series) != len(series) || len(rush.progress) != len(theProgress) || len(series) == 0 {
			t.Fatalf("re_map_template %s (activity %v): %+v on the server, %v and %v in the client", id, activity, rush, series, theProgress)
		}
		for i := range rush.series {
			place := strconv.Itoa(i + 1)
			if float64(rush.series[i]) != series[place] || float64(rush.progress[i]) != theProgress[place] {
				t.Errorf("re_map_template %s: series %d, %v/%v in the client and %d/%d on the server", id, i, series[place], theProgress[place], rush.series[i], rush.progress[i])
			}
		}
		if permanentType(uint32(activity)) != permanentTypeRemaster {
			t.Errorf("activity %v is not a permanent archive", activity)
		}
	}
	if seen == 0 || seen != len(rushes) {
		t.Fatalf("%d boss rush archives in the client, %d on the server", seen, len(rushes))
	}
}

// TestEngine_FilesBossRush_Progress: a boss rush archive's progress comes
// from the series passed, goes in SC_11210 and CS_11216 is answered 0 when
// the game sends that progress (or less); more than the server counts, or
// another activity, is refused.
func TestEngine_FilesBossRush_Progress(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	rushes, err := archiveRushes()
	if err != nil {
		t.Fatal(err)
	}
	var activity uint32
	var rush archiveRush
	for id, r := range rushes {
		if len(r.series) >= 2 && (activity == 0 || id < activity) {
			activity, rush = id, r
		}
	}
	if activity == 0 {
		t.Fatal("no boss rush archives in the data")
	}
	record := func(act, theProgress uint32) uint32 {
		t.Helper()
		client := fakeClient(commander.ID)
		if err := game.handleArchiveProgress(client, &protobuf.CS_11216{ActId: proto.Uint32(act), Progress: proto.Uint32(theProgress)}); err != nil {
			t.Fatal(err)
		}
		for _, e := range sentPackets(t, client) {
			if msg, ok := e.Msg.(*protobuf.SC_11217); ok {
				return msg.GetResult()
			}
		}
		t.Fatal("no SC_11217")
		return 0
	}
	sentOne := func() map[uint32]uint32 {
		t.Helper()
		state, err := permanentState(ctx, game.DB.Queries, commander.ID)
		if err != nil {
			t.Fatal(err)
		}
		theProgress := map[uint32]uint32{}
		for _, kv := range state.GetProgress() {
			theProgress[kv.GetKey()] = kv.GetValue()
		}
		return theProgress
	}

	if got := sentOne(); len(got) != 0 {
		t.Fatalf("progress without having played: %v", got)
	}
	if r := record(activity, rush.progress[0]); r == 0 {
		t.Fatal("a progress without any series passed was accepted")
	}
	// the first series passed with one fleet, the second with several
	if err := game.DB.SetActivityKeyValue(ctx, commander.ID, activity, bossRushPassedSingle, rush.series[0], 1); err != nil {
		t.Fatal(err)
	}
	if r := record(activity, rush.progress[0]); r != 0 {
		t.Fatalf("CS_11216 with the first series' progress: result %d", r)
	}
	if r := record(activity, rush.progress[1]); r == 0 {
		t.Fatal("the progress of a series not passed was accepted")
	}
	if err := game.DB.SetActivityKeyValue(ctx, commander.ID, activity, bossRushPassedMulti, rush.series[1], 1); err != nil {
		t.Fatal(err)
	}
	if r := record(activity, rush.progress[1]); r != 0 {
		t.Fatalf("CS_11216 with the second series' progress: result %d", r)
	}
	if got := sentOne(); len(got) != 1 || got[activity] != rush.progress[1] {
		t.Fatalf("SC_11210 progress: %v, wanted %d in activity %d", got, rush.progress[1], activity)
	}
	if r := record(21, 0); r == 0 {
		t.Fatal("the progress of an activity that is not a boss rush archive was accepted")
	}
}
