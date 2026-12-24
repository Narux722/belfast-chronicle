package game

// motor: the turntable of missions (activity type 61, TURNTABLE):
// 5096, the Shinobi Mission Board of The Ninja Scrolls: Azur Flash, with
// activity_event_turning row 2 (7 missives of 2 missions).
//
// What the client fixes [client: view/activity/subpages/senrankagurataskpage.lua;
// controller/command/activity/activityoperationcommand.lua (TURNTABLE);
// model/proxy/activityproxy.lua and model/vo/activity.lua (TURNTABLE);
// activity_event_turning]:
//   - data1 is when the days start (the page's day is DiffDay(data1, now)+1),
//     data2 whether the final prize was taken, data3 the missives opened,
//     data4 the missive in course (0: none) and data1_list, one entry per
//     place of the board (#nameList, as many as total_num), the missive each
//     place opened (0: still closed);
//   - CS_11202 cmd 1 with arg1 = a closed place opens a missive: the page asks
//     with data3 below the day and below total_num; the server draws one of
//     the missives not opened yet and answers its index in number[1]; the
//     client puts it in data4 and in data1_list[arg1] and counts it in data3.
//     Its missions are task_table[index]: TaskProxy must have them (the page
//     and Activity:readyToAchieve read each one's status);
//   - cmd 2 closes the missive in course (data4 = 0) once its missions are
//     claimed (the page and ActivityProxy ask by themselves);
//   - cmd 1 without arg1 takes the final prize, when the total_num missives
//     are done (data3 = total_num, data4 = 0): data2 = 1, data3 + 1.
//
// The first board, Good Morning Azur Lane (30274, row 1, type 1), is a wheel and
// has no places: its button always asks cmd 1 without arg1, a spin while
// data3 is below total_num and the final prize after the seventh [client:
// view/activity/subpages/hololivemorningpage.lua startBtn, checkAward].
//
// The final prize isn't in the client's rows. [wiki EN: The Ninja Scrolls:
// Azur Flash, "Shinobi Mission Board": "Every day for up to 7 days, you will
// be able to open 1 Shinobi Missive, each containing 2 Missions. Complete all
// 7 Missives to obtain the limited collab furniture Shinobi Sliding Door"]:
// furniture 305118 (Shinobi Sliding Doors, icon chuanglamenslicon). The
// wheel's: "You'll receive the event-exclusive furniture 'Indoor Ocean' once
// you clear all the missions" [client: gametip hololive_goodmorning].

import (
	"context"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const activityTypeTurntable = 61 // ACTIVITY_TYPE_TURNTABLE

// turntablePrizes are the final prizes, by activity (see above).
var turntablePrizes = map[uint32][]uint32{
	5096:  {dropTypeFurniture, 305118, 1},
	30274: {dropTypeFurniture, 55121, 1},
}

var (
	errTurntablePlace = refusal{"turntable: that place is opened or unknown", resultFailed}
	errTurntableEarly = refusal{"turntable: no missive to open today", resultFailed}
	errTurntableBusy  = refusal{"turntable: a missive is in course", resultFailed}
	errTurntableNone  = refusal{"turntable: no missive in course", resultFailed}
	errTurntableTasks = refusal{"turntable: the missive's missions aren't claimed", resultFailed}
	errTurntablePrize = refusal{"turntable: the final prize isn't due", resultFailed}
)

// turningWheel is the type of the row of a board without places.
const turningWheel = 1

type turningRow struct {
	Type      uint32     `json:"type"`
	TotalNum  int        `json:"total_num"`
	TaskTable [][]uint32 `json:"task_table"`
}

// turningRows are activity_event_turning's rows.
var turningRows = sync.OnceValue(func() map[uint32]turningRow {
	rows, _ := gamedata.Table[turningRow]("activity_event_turning")
	return rows
})

// turntableTasks are the open turntables' missions: SC_20001 lists them once
// claimed too, since the page and Activity:readyToAchieve read the status of
// every mission of the missive in course from TaskProxy
// (getTaskById or getFinishTaskById, a nil one is a Lua error;
// model/vo/activity.lua TURNTABLE).
func turntableTasks(now time.Time) map[uint32]bool {
	ids := map[uint32]bool{}
	for _, config := range openActivities(now) {
		if config.Type != activityTypeTurntable {
			continue
		}
		for _, group := range turningRows()[config.ConfigID].TaskTable {
			for _, id := range group {
				ids[id] = true
			}
		}
	}
	return ids
}

// turntableInfo is the page's data1 (when the days start) and its board, one
// entry per place.
func turntableInfo(config activityConfig, state db.CommanderActivity, info *protobuf.ACTIVITYINFO) {
	if info.GetData1() == 0 && !config.Time.Start.IsZero() {
		info.Data1 = proto.Uint32(uint32(config.Time.Start.Unix()))
	}
	row := turningRows()[config.ConfigID]
	board := slices.Clone(state.Data1List)
	for len(board) < row.TotalNum {
		board = append(board, 0)
	}
	info.Data1List = board
}

// turntableOperation is the page's CS_11202.
func (game *Game) turntableOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		row := turningRows()[config.ConfigID]
		for len(state.Data1List) < row.TotalNum {
			state.Data1List = append(state.Data1List, 0)
		}
		place := int(req.GetArg1())
		if row.Type == turningWheel && place == 0 && int(state.Data3) < row.TotalNum {
			place = slices.Index(state.Data1List, 0) + 1 // a spin: the first one free
		}
		switch {
		case req.GetCmd() == 1 && place > 0:
			index, err := tx.turntableOpen(config, row, &state, place, now)
			if err != nil {
				return err
			}
			reply.Number = []uint32{index}
		case req.GetCmd() == 2:
			if err := tx.turntableClose(row, &state); err != nil {
				return err
			}
		case req.GetCmd() == 1:
			if int(state.Data3) != row.TotalNum || state.Data4 != 0 || state.Data2 != 0 {
				return errTurntablePrize
			}
			state.Data2, state.Data3 = 1, state.Data3+1
			if prize := turntablePrizes[config.ID]; prize != nil {
				reply.AwardList = mergeDrop(nil, prize[0], prize[1], prize[2])
				if err := tx.grantDrops(reply.AwardList); err != nil {
					return err
				}
			}
		default:
			return errActivityUnhandled
		}
		tx.questStateChanged() // the letters done, 99 (questmore.go)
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

// turntableOpen opens a missive at place (1-based): one of the missives not
// opened yet, drawn; its missions go to the commander (SC_20003).
func (tx *Tx) turntableOpen(config activityConfig, row turningRow, state *db.CommanderActivity, place int, now time.Time) (uint32, error) {
	if place > len(state.Data1List) || state.Data1List[place-1] != 0 {
		return 0, errTurntablePlace
	}
	if state.Data4 != 0 {
		return 0, errTurntableBusy
	}
	day := activityDayIndex(config, now)
	if int(state.Data3) >= min(max(day, 1), row.TotalNum) {
		return 0, errTurntableEarly
	}
	var left []uint32
	for index := 1; index <= row.TotalNum && index <= len(row.TaskTable); index++ {
		if !slices.Contains(state.Data1List, uint32(index)) {
			left = append(left, uint32(index))
		}
	}
	if len(left) == 0 {
		return 0, errTurntableEarly
	}
	index := left[rand.IntN(len(left))]
	state.Data1List[place-1] = index
	state.Data3++
	state.Data4 = index
	added, err := acceptTasks(tx.ctx, tx.Queries, tx.commanderID, row.TaskTable[index-1], uint32(now.Unix()))
	if err != nil {
		return 0, err
	}
	if added != nil {
		tx.push(added)
	}
	return index, nil
}

// turntableClose closes the missive in course once its missions are claimed.
func (tx *Tx) turntableClose(row turningRow, state *db.CommanderActivity) error {
	if state.Data4 == 0 || int(state.Data4) > len(row.TaskTable) {
		return errTurntableNone
	}
	for _, id := range row.TaskTable[state.Data4-1] {
		task, held, err := tx.tecCatchupTask(id)
		if err != nil {
			return err
		}
		if !held || task.SubmitTime == 0 {
			return errTurntableTasks
		}
	}
	state.Data4 = 0
	return nil
}
