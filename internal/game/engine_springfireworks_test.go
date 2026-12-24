package game

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_SpringFireworks: the twelve fireworks of the party come from the bosses of the
// campaign from chapter 3 on, hard maps too, and from the Joint Operation's battles, each
// one once; launching one gives 400 Festivity Pts.
func TestEngine_SpringFireworks(t *testing.T) {
	for _, year := range []struct{ puzzle, points uint32 }{{5788, 466}, {50422, 622}} {
		t.Run(fmt.Sprint(year.puzzle), func(t *testing.T) {
			closeTestActivity(t, 5788+50422-year.puzzle) // the other year's, which the data may have open
			openTestActivity(t, year.puzzle, activityTypePuzzle)
			withVariable(t, &rollPuzzleWin, func() uint32 { return 0 })
			game := newGame(t)
			c := newTestCommander(t, game.DB, time.Now())
			win := func(template *chapterTemplate) []*protobuf.DROPINFO {
				t.Helper()
				drops, err := puzzleWinDrops(t.Context(), game.DB.Queries, c.ID, template, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				return drops
			}
			if drops := win(chapterTemplates[204]); len(drops) != 0 {
				t.Errorf("%d: 2-4 brings %v", year.puzzle, drops)
			}
			if got := campaignChapterOf(&chapterTemplate{mapID: 203}); got != 3 {
				t.Errorf("chapter 3's hard map is of chapter %d", got)
			}
			var got []uint32
			for i := range 13 {
				template := chapterTemplates[304]
				if i%2 == 1 {
					template = nil // a Joint Operation battle
				}
				drops := win(template)
				if i == 12 {
					if len(drops) != 0 {
						t.Errorf("%d: a thirteenth firework, %v", year.puzzle, drops)
					}
					break
				}
				if len(drops) != 1 || drops[0].GetType() != dropTypeVItem || slices.Contains(got, drops[0].GetId()) {
					t.Fatalf("%d: win %d brings %v, with %v", year.puzzle, i+1, drops, got)
				}
				got = append(got, drops[0].GetId())
				inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
			}
			r := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(year.puzzle), Cmd: proto.Uint32(puzzleActivate), Arg1: proto.Uint32(got[0])})
			if drops := dropsOf(r.GetAwardList()); r.GetResult() != 0 || drops[[2]uint32{dropTypeResource, year.points}] != 400 {
				t.Errorf("%d: launching gives %v, result %d", year.puzzle, drops, r.GetResult())
			}
			rollPuzzleWin = func() uint32 { return 9999 }
			if drops := win(chapterTemplates[304]); len(drops) != 0 {
				t.Errorf("%d: a firework against the odds", year.puzzle)
			}
		})
	}
}
