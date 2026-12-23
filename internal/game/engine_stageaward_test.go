package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_StageAward: a stage's reward is given once, with the stage at
// 100 % and not before; the page says twelve, the wiki's.
func TestEngine_StageAward(t *testing.T) {
	config := openTestActivity(t, 30209, activityTypeStageAward)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	awards := stageAwards()[config.ConfigID]
	if len(awards) != 12 {
		t.Fatalf("%d stages with a reward, the client's page has 12", len(awards))
	}
	claim := func(chapter uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(config.ID), Cmd: proto.Uint32(1), Arg1: proto.Uint32(chapter)})
	}
	progress := func(chapter, percent uint32) {
		t.Helper()
		if err := game.DB.SaveChapterProgress(context.Background(), db.SaveChapterProgressParams{CommanderID: c.ID, ChapterID: chapter, Progress: percent}); err != nil {
			t.Fatal(err)
		}
	}
	for chapter, drops := range awards {
		progress(chapter, 99)
		if claim(chapter).GetResult() == 0 {
			t.Errorf("%d: given with the stage at 99 %%", chapter)
		}
		progress(chapter, 100)
		reply := claim(chapter)
		if reply.GetResult() != 0 || len(reply.GetAwardList()) != len(drops) {
			t.Fatalf("%d: result %d, %d of %d rewards", chapter, reply.GetResult(), len(reply.GetAwardList()), len(drops))
		}
		if claim(chapter).GetResult() == 0 {
			t.Errorf("%d: given twice", chapter)
		}
	}
	// 1-2's: a +6 T3 Autoloader and a T3 Defense Skillbook
	if first := awards[102]; len(first) != 2 || first[0][1] != 2246 || first[1][1] != 16013 {
		t.Errorf("1-2's: %v", first)
	}
	progress(103, 100)
	if claim(103).GetResult() == 0 {
		t.Error("1-3 has no reward and one was given")
	}
	if s := stateOf(t, game, c.ID, config); len(s.Data1List) != len(awards) {
		t.Errorf("claimed: %v", s.Data1List)
	}
}
