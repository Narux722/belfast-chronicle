//go:build !core

package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// closeActivity leaves id closed during the test (its window in the past).
func closeActivity(t *testing.T, id uint32) {
	t.Helper()
	old, existed := activityConfigs[id]
	if !existed {
		t.Fatalf("%d: not in activity_template", id)
	}
	closed := old
	closed.Time = gamedata.Window{Start: time.Unix(0, 0), End: time.Unix(1, 0)}
	activityConfigs[id] = closed
	t.Cleanup(func() { activityConfigs[id] = old })
}

// TestEngine_BulinOfShopInOthersRuns: the 2023 (4733, r02) and 2025 (5879,
// r08) runs of the Bulins puzzle hide a clue in NewShopsScene, which client
// 9.3.397 does not open; like 5267, they go to NewShopMainScene without
// changing the order.
func TestEngine_BulinOfShopInOthersRuns(t *testing.T) {
	rows, err := gamedata.Table[struct {
		PickupViews json.RawMessage `json:"pickup_views"`
		Pickup      []uint32        `json:"pickup_picturepuzzle"`
	}]("activity_event_picturepuzzle")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{4733, 5879} {
		var views []string
		if err := json.Unmarshal(rows[id].PickupViews, &views); err != nil {
			t.Fatalf("pickup_views de %d: %s", id, rows[id].PickupViews)
		}
		if !slices.Contains(views, "NewShopMainScene") || slices.Contains(views, "NewShopsScene") {
			t.Errorf("pickup_views de %d: %v", id, views)
		}
		if len(views) != len(rows[id].Pickup) {
			t.Errorf("%d: %d screens for %d pieces", id, len(views), len(rows[id].Pickup))
		}
	}
}

// TestEngine_CluesOfMapOfOtherRuns: the map clues of 2025 (5879: 1-4 and
// 2-4, boxes 10133-10134) and 2026 (50493: boxes 10145-10146) come out like
// 2024's, and completing gives its skin; 2023's (4733) uses 2024's boxes and
// each box gives the open puzzle's clue.
func TestEngine_CluesOfMapOfOtherRuns(t *testing.T) {
	ctx := context.Background()
	chapterMap := func(t *testing.T, game *Game, commanderID, chapter uint32) *chapterSession {
		t.Helper()
		session := &chapterSession{template: chapterTemplateFor(chapter, false)}
		session.info = newChapter(session.template, sortieFleets{}, uint32(time.Now().Unix()))
		if err := placePuzzleClues(ctx, game.DB.Queries, commanderID, session, time.Now()); err != nil {
			t.Fatal(err)
		}
		return session
	}
	boxes := func(s *chapterSession) []uint32 {
		var out []uint32
		for _, cell := range s.info.CellList {
			if cell.GetItemType() == attachBox && puzzleClueDrops(cell.GetItemId()) != nil {
				out = append(out, cell.GetItemId())
			}
		}
		return out
	}
	cases := []struct {
		activity uint32
		clues    []struct{ chapter, box, piece uint32 }
		skin      uint32
	}{
		{5879, []struct{ chapter, box, piece uint32 }{{104, 10133, 65583}, {204, 10134, 65585}}, 100021},
		{50493, []struct{ chapter, box, piece uint32 }{{104, 10145, 60602}, {204, 10146, 60604}}, 100002},
		{4733, []struct{ chapter, box, piece uint32 }{{102, 10129, 60306}, {202, 10130, 60308}, {104, 10131, 60310}, {204, 10132, 60312}}, 0},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.activity), func(t *testing.T) {
			for _, other := range []uint32{5267, 4733, 5879, 50493} {
				if other != tc.activity {
					closeActivity(t, other)
				}
			}
			openTestActivity(t, tc.activity, activityTypePuzzle)
			game := newGame(t)
			c := newTestCommander(t, game.DB, dayShop)
			for _, p := range tc.clues {
				got := boxes(chapterMap(t, game, c.ID, p.chapter))
				if !slices.Contains(got, p.box) {
					t.Fatalf("%d, chapter %d: boxes %v, expected %d", tc.activity, p.chapter, got, p.box)
				}
				drops := puzzleClueDrops(p.box)
				if len(drops) != 1 || drops[0].GetId() != p.piece {
					t.Fatalf("%d: box %d gives %v, expected piece %d", tc.activity, p.box, drops, p.piece)
				}
			}
			if tc.skin == 0 {
				return
			}
			row, err := gamedata.Table[struct {
				Drop   []uint32 `json:"drop_picturepuzzle"`
				Pickup []uint32 `json:"pickup_picturepuzzle"`
			}]("activity_event_picturepuzzle")
			if err != nil {
				t.Fatal(err)
			}
			inTx(t, game, c.ID, func(tx *Tx) error {
				for _, piece := range row[tc.activity].Drop {
					if err := tx.grantDrops(puzzleClueDrops(boxOf(tc.clues, piece))); err != nil {
						return err
					}
				}
				return nil
			})
			for _, piece := range append(slices.Clone(row[tc.activity].Drop), row[tc.activity].Pickup...) {
				if r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(tc.activity), Cmd: proto.Uint32(2), Arg1: proto.Uint32(piece)}).GetResult(); r != 0 {
					t.Fatalf("%d: placing piece %d: result %d", tc.activity, piece, r)
				}
			}
			end := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(tc.activity), Cmd: proto.Uint32(1)})
			if end.GetResult() != 0 || !slices.ContainsFunc(end.GetAwardList(), func(d *protobuf.DROPINFO) bool { return d.GetType() == 7 && d.GetId() == tc.skin }) {
				t.Errorf("%d: completing gives result %d, rewards %v; expected skin %d", tc.activity, end.GetResult(), end.GetAwardList(), tc.skin)
			}
		})
	}
}

// boxOf is the box of clue piece.
func boxOf(clues []struct{ chapter, box, piece uint32 }, piece uint32) uint32 {
	for _, p := range clues {
		if p.piece == piece {
			return p.box
		}
	}
	return 0
}

// TestEngine_SecretStageOfBulins: the Bulin's button launches
// config_client.lastChapter (AprilFoolDiscoveryRePage:GetLinkStage); in the
// four runs it must be the puzzle's stage
// (activity_event_picturepuzzle.chapter). 2023's (4733) said 136004.
func TestEngine_SecretStageOfBulins(t *testing.T) {
	activities, err := gamedata.Table[struct {
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	puzzles, err := gamedata.Table[struct {
		Chapter uint32 `json:"chapter"`
	}]("activity_event_picturepuzzle")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{4733, 5267, 5879, 50493} {
		var cc struct {
			LastChapter uint32 `json:"lastChapter"`
		}
		if err := json.Unmarshal(activities[id].ConfigClient, &cc); err != nil {
			t.Fatalf("%d: %v", id, err)
		}
		if cc.LastChapter != puzzles[id].Chapter {
			t.Errorf("%d: lastChapter %d, the puzzle's stage is %d", id, cc.LastChapter, puzzles[id].Chapter)
		}
	}
}

// TestEngine_BulinOfShopInScreenOfTheClient: Golden Awakening's (5267) shop
// clue points to client 9.3.397's shop, NewShopMainScene
// (ShowAprilFoolBulin looks by __cname); nothing opens NewShopsScene any
// more.
func TestEngine_BulinOfShopInScreenOfTheClient(t *testing.T) {
	rows, err := gamedata.Table[struct {
		PickupViews json.RawMessage `json:"pickup_views"`
	}]("activity_event_picturepuzzle")
	if err != nil {
		t.Fatal(err)
	}
	var views []string
	if err := json.Unmarshal(rows[5267].PickupViews, &views); err != nil {
		t.Fatalf("pickup_views de 5267: %s", rows[5267].PickupViews)
	}
	if !slices.Contains(views, "NewShopMainScene") || slices.Contains(views, "NewShopsScene") {
		t.Errorf("pickup_views de 5267: %v", views)
	}
}
