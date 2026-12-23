package game

// Stage rewards: ACTIVITY_TYPE_STORY_AWARD (59), the "always" activity 30209
// whose page (StoryAwardPage) lists activity_event_chapter_award[config_id]'s
// chapters, twelve from 1-2 to 6-4, each with its award_display: "one-time
// rewards that require you to clear (100%) stages" [W EN: Beginner Rewards,
// Stage Reward]. Claiming one sends CS_11202 cmd 1, arg1 the chapter; on result
// 0 the client adds arg1 to data1_list (the claimed ones,
// ActivityOperationCommand) and shows award_list. A chapter is cleared with its
// progress at 100 (Chapter:isClear).

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const activityTypeStageAward = 59 // ActivityConst.ACTIVITY_TYPE_STORY_AWARD

// stageAwards are activity_event_chapter_award's rewards by row: chapter ->
// [type, id, count] drops.
var stageAwards = sync.OnceValue(func() map[uint32]map[uint32][][]uint32 {
	rows, err := gamedata.Table[struct {
		Chapters []uint32     `json:"chapter"`
		Awards   [][][]uint32 `json:"award_display"`
	}]("activity_event_chapter_award")
	awards := map[uint32]map[uint32][][]uint32{}
	if err != nil {
		logger.WithFields("StageAward").Warn(fmt.Sprintf("activity_event_chapter_award: %v", err))
		return awards
	}
	for id, row := range rows {
		awards[id] = map[uint32][][]uint32{}
		for i, chapter := range row.Chapters {
			if i < len(row.Awards) {
				awards[id][chapter] = row.Awards[i]
			}
		}
	}
	return awards
})

var (
	errStageAwardUnknown = refusal{"no reward for that stage", resultFailed}
	errStageAwardClaimed = refusal{"stage reward already claimed", resultFailed}
	errStageNotCleared   = refusal{"stage not cleared", resultFailed}
)

// stageAwardOperation answers a stage reward claim (cmd 1, arg1 the chapter).
func (game *Game) stageAwardOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	reply := &protobuf.SC_11203{Result: result(nil)}
	chapter := req.GetArg1()
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		awards, known := stageAwards()[config.ConfigID][chapter]
		if req.GetCmd() != 1 || !known {
			return errStageAwardUnknown
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		if slices.Contains(state.Data1List, chapter) {
			return errStageAwardClaimed
		}
		progress, err := chapterProgress(tx.ctx, tx.Queries, tx.commanderID, chapter)
		if err != nil {
			return err
		}
		if progress.Progress < 100 {
			return errStageNotCleared
		}
		reply.AwardList = configDrops(awards)
		if err := tx.grantDrops(reply.AwardList); err != nil {
			return err
		}
		state.Data1List = append(state.Data1List, chapter)
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
