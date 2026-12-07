package game

// The event's boss stages (activity type 111, BOSSSINGLE):
// r15's 51304, "It's Showtime! Angels' Azur Stage", STAGE-1 to 3.
//
// What the client fixes [cliente: model/vo/activityvos/bosssingleactivity.lua,
// bosssingleenemydata.lua; view/activity/corepage/twopointfivedimensionalseduction/
// twopointfivestagepage.lua; mod/battle/command/gate/battlegaterewardperform.lua;
// controller/command/activity/activityoperationcommand.lua (BOSSSINGLE);
// activity_single_enemy]:
//   - config_data is the stages (activity_single_enemy); a stage opens in its
//     time and once its pre_chapter's expedition is won (IsUnlockByEnemyId:
//     data2_list, the expeditions won); with count > 0 the fights of the day
//     are data1_list by the stage's place;
//   - 51304's page fights its stages as SYSTEM_REWARD_PERFORM battles, played
//     in the client alone: a win above C sends CS_11202 cmd 2 with arg1 the
//     stage's expedition, and on result 0 the client adds it to data2_list;
//     no exp, oil or drops (BattleGateRewardPerform); the stages' missions
//     (29065-29067, sub_type 20 with the expedition as target) are the reward.
// The pages that fight with SYSTEM_BOSS_SINGLE (16, BattleGateBossSingle:
// CS_40001/40003; From Zero to Hero, 5260 in r05): bosssinglebattle.go.

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// data2_list (the expeditions won), kept as a key-value list (not sent as
// such); activityTypeBossSingle (111) is admin_dock.go's
const bossSinglePassed = 0xB0FF6F03

var (
	errBossSingleStage  = refusal{"not a boss stage of the page, or out of its time", resultFailed}
	errBossSingleLocked = refusal{"stage locked: its pre_chapter not won", resultFailed}
)

// activity_single_enemy row
type bossSingleEnemy struct {
	ExpeditionID uint32          `json:"expedition_id"`
	PreChapter   uint32          `json:"pre_chapter"`
	Time         gamedata.Window `json:"time"`
}

var bossSingleEnemies = sync.OnceValue(func() map[uint32]bossSingleEnemy {
	rows, err := gamedata.Table[bossSingleEnemy]("activity_single_enemy")
	if err != nil {
		return map[uint32]bossSingleEnemy{}
	}
	return rows
})

// bossSingleInfo is the page as the client reads it (SC_11200): the
// expeditions won.
func bossSingleInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Data2List = keyValueKeys(lists[bossSinglePassed])
}

// bossSingleOperation is the page's CS_11202: cmd 2, a stage won.
func (game *Game) bossSingleOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	err := error(errActivityUnhandled)
	if req.GetCmd() == 2 {
		err = game.tx(ctx, client, func(tx *Tx) error {
			return tx.winBossSingle(config, req.GetArg1(), time.Now())
		})
	}
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: result(nil)})
}

// winBossSingle keeps a won stage of the page (its expedition): a stage of
// config_data, in its time, its pre_chapter won; it counts as a win with
// the expedition as target.
func (tx *Tx) winBossSingle(config activityConfig, expedition uint32, now time.Time) error {
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	passed := keyValueKeys(lists[config.ID][bossSinglePassed])
	for _, id := range gamedata.IDs(config.ConfigData) {
		enemy, ok := bossSingleEnemies()[id]
		if !ok || enemy.ExpeditionID != expedition {
			continue
		}
		if !enemy.Time.Open(now) {
			return errBossSingleStage
		}
		if pre := enemy.PreChapter; pre != 0 && !slices.Contains(passed, bossSingleEnemies()[pre].ExpeditionID) {
			return errBossSingleLocked
		}
		tx.event(TaskEvent{SubType: TaskSubWin, Target: expedition, Count: 1})
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, bossSinglePassed, expedition, 1)
	}
	return errBossSingleStage
}
