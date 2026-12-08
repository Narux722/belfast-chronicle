package game

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// ActivityConst.ACTIVITY_TYPE_* belfast operates (CS_11202)
const (
	activityType7DaysLogin = 3
	activityTypeMonthSign  = 6
	activityTypeTaskList   = 18
)

// ActivityConst.ACTIVITY_TYPE_* whose new commander data isn't all zeros
const (
	activityTypePTBuff          = 74  // data2 is the event start
	activityTypeIslandDrawAward = 800 // DrawAwardActivity reads data1KeyValueList[1]
)

// ActivityConst.ACTIVITY_TYPE_MILITARY_EXERCISE: always running, a new
// season every exerciseSeasonLength (its activity_template timer is a 2017
// one); data1 is the season start. Like activityTypeMonthSign, its
// ACTIVITYINFO is computed by the server.
const activityTypeMilitaryExercise = 7

// openActivities are the activities running at now: activity_template rows
// whose time is "always" or a timer containing now, and the exercise season.
func openActivities(now time.Time) []activityConfig {
	var open []activityConfig
	for _, config := range activityConfigs {
		if config.Time.Open(now) || config.Type == activityTypeMilitaryExercise {
			open = append(open, config)
		}
	}
	slices.SortFunc(open, func(a, b activityConfig) int { return cmp.Compare(a.ID, b.ID) })
	return open
}

// openActivity is activity id's config, if it runs at now.
func openActivity(id uint32, now time.Time) (activityConfig, bool) {
	config, ok := activityConfigs[id]
	return config, ok && (config.Time.Open(now) || config.Type == activityTypeMilitaryExercise)
}

// newActivityState is what a new commander's ACTIVITYINFO of an activity
// holds: Activity.lua reads every missing field as 0, so only the types that
// start elsewhere set anything.
func newActivityState(config activityConfig) db.CommanderActivity {
	return newActivityStateAt(config, config.Time.Start)
}

// newActivityStateAt is newActivityState for an activity that starts at
// startTime rather than at its activity_template time (a replayed
// mini-event, a Capsule Rerun's activities).
func newActivityStateAt(config activityConfig, startTime time.Time) db.CommanderActivity {
	state := db.CommanderActivity{ActivityID: config.ID}
	start := uint32(0)
	if !startTime.IsZero() {
		start = uint32(startTime.Unix())
	}
	switch config.Type {
	case activityTypeTaskList:
		state.Data1 = start
	case activityTypePTBuff:
		state.Data2 = start
	}
	return state
}

// activity_7_day_sign row: front_drops is the drop of each day of the 7-day
// login
type sevenDaySignConfig struct {
	FrontDrops [][]uint32 `json:"front_drops"`
}

var sevenDaySignConfigs map[uint32]sevenDaySignConfig

// activityState is the stored state of an activity, or the one a new
// commander starts with.
func activityState(ctx context.Context, queries *db.Queries, commanderID uint32, config activityConfig) (db.CommanderActivity, error) {
	row, err := queries.GetActivity(ctx, db.GetActivityParams{CommanderID: commanderID, ActivityID: config.ID})
	if errors.Is(err, sql.ErrNoRows) {
		row, err = newActivityState(config), nil
		row.CommanderID = commanderID
	}
	row = activityStateExt(config, row) // motor: an extension point (motor_ext.go)
	return row, err
}

// monthSignState resets the monthly sign-in when the month changed: data1
// and data2 are the year and month signed in, data3 the re-signs, data1_list
// the days signed.
func monthSignState(state db.CommanderActivity, now time.Time) db.CommanderActivity {
	local := now.In(gamedata.Zone())
	if state.Data1 != uint32(local.Year()) || state.Data2 != uint32(local.Month()) {
		state.Data1, state.Data2, state.Data3, state.Data1List = uint32(local.Year()), uint32(local.Month()), 0, nil
	}
	return state
}

// activityList is SC_11200, ActivityProxy's activities: the ones running at
// their activity_template time, then the ones the commander runs at their
// own (commanderActivities).
func (game *Game) activityList(ctx context.Context, commander db.Commander) (*protobuf.SC_11200, error) {
	rows, err := game.DB.ListActivities(ctx, commander.ID)
	if err != nil {
		return nil, err
	}
	stored := make(map[uint32]db.CommanderActivity, len(rows))
	for _, row := range rows {
		stored[row.ActivityID] = row
	}
	fleets, err := activityFleets(ctx, game.DB.Queries, commander.ID)
	if err != nil {
		return nil, err
	}
	keyValues, err := activityKeyValues(ctx, game.DB.Queries, commander.ID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	own, err := commanderActivities(ctx, game.DB.Queries, commander.ID, now)
	if err != nil {
		return nil, err
	}
	configs := openActivities(now)
	// motor: an extension point (motor_ext.go), the activities the client gets
	if configs, err = mapEventsExt(ctx, game.DB.Queries, configs); err != nil {
		return nil, err
	}
	listed := make(map[uint32]bool, len(configs))
	for _, config := range configs {
		listed[config.ID] = true
	}
	for _, id := range slices.Sorted(maps.Keys(own)) {
		if config, ok := activityConfigs[id]; ok && !listed[id] {
			configs = append(configs, config)
		}
	}
	reply := &protobuf.SC_11200{}
	for _, config := range configs {
		state, ok := stored[config.ID]
		state = activityStateExt(config, state) // motor: an extension point (motor_ext.go)
		if !ok {
			state = newActivityState(config)
			// motor: the activity dispatcher and the passes (passes.go)
			// a pass never stored starts from the pt its claimed tasks
			// gave (passes.go)
			if pass, _, isPass := passOf(config); isPass {
				if state, err = passState(ctx, game.DB.Queries, commander.ID, config, pass); err != nil {
					return nil, err
				}
			}
		}
		stopTime := uint32(0)
		if !config.Time.End.IsZero() {
			stopTime = uint32(config.Time.End.Unix())
		}
		if stop, ok := own[config.ID]; ok && !listed[config.ID] {
			stopTime = stop
		}
		switch config.Type {
		case activityTypeMilitaryExercise:
			start := periodStart(now, exerciseSeasonLength)
			stopTime, state.Data1 = uint32(start.Add(exerciseSeasonLength).Unix()-1), uint32(start.Unix())
		case activityTypeMonthSign:
			state = monthSignState(state, now)
		case activityTypeTaskList: // motor: the day a task list page shows (tasklistday.go)
			if state.Data3, err = taskListShownDay(ctx, game.DB.Queries, commander.ID, config, state, now); err != nil {
				return nil, err
			}
		}

		if stopTime, err = pageStopTimeExt(ctx, game.DB.Queries, commander.ID, config, state, stopTime, now); err != nil { // motor: an extension point (motor_ext.go)
			return nil, err
		}
		info := activityInfo(config, state, stopTime, fleets[config.ID])
		if config.Type == activityTypeCityRebuild {
			if info.Date1KeyValueList, err = cityRebuildBag(ctx, game.DB.Queries, commander.ID, config.ID); err != nil {
				return nil, err
			}
		}
		for _, list := range info.Date1KeyValueList {
			if values, ok := keyValues[config.ID][list.GetKey()]; ok {
				list.ValueList = values
			}
		}
		info.BuffList = activityBuffs(keyValues[config.ID]) // motor: the buffs earned as drops (activitybuffs.go)
		if config.Type == activityTypeIslandDrawAward {
			info.Data2List = islandDrawClaims(keyValues[config.ID])
		}
		// motor: the activity dispatcher and the passes (passes.go)
		if isPassType(config.Type) {
			// the bonus levels claimed (passes.go)
			info.Data2List = passPaidClaims(keyValues, config.ID)
		}
		// the event pages' data kept elsewhere: coupons, collection
		// counts, META shop purchases, PT (eventpages.go)
		if err := eventPageInfo(ctx, game.DB.Queries, commander.ID, config, state, info, keyValues); err != nil {
			return nil, err
		}
		bossSingleVariableInfo(config, info, keyValues[config.ID]) // motor: Letters from Valley Hospital's stages won (bosssinglevariable.go)
		// motor: the boss rush's series passed, the PT ranking and the
		// puzzles' pieces (bossrush.go, puzzle.go)
		if err := localActivityInfo(ctx, game.DB.Queries, commander.ID, config, state, info, keyValues, now); err != nil {
			return nil, err
		}
		reply.ActivityList = append(reply.ActivityList, info)
	}
	return reply, nil
}

// activityInfo is an activity as ActivityProxy takes it (Activity.Create):
// its stored state, when it ends (0 never) and its fleets.
func activityInfo(config activityConfig, state db.CommanderActivity, stopTime uint32, fleets []*protobuf.GROUPINFO_P11) *protobuf.ACTIVITYINFO {
	info := &protobuf.ACTIVITYINFO{
		Id:        proto.Uint32(config.ID),
		StopTime:  proto.Uint32(stopTime),
		Data1:     proto.Uint32(state.Data1),
		Data2:     proto.Uint32(state.Data2),
		Data3:     proto.Uint32(state.Data3),
		Data4:     proto.Uint32(state.Data4),
		Data1List: state.Data1List,
		GroupList: fleets,
	}
	if state.StrData1 != "" {
		info.StrData1 = proto.String(state.StrData1)
	}
	// motor: the holiday villa is a virtual bag too (holidayvilla.go)
	if config.Type == activityTypeIslandDrawAward || config.Type == activityTypeVirtualBag || config.Type == activityTypeHolidayVilla {
		info.Date1KeyValueList = []*protobuf.KEYVALUELIST_P11{{Key: proto.Uint32(1)}}
	}
	if config.Type == activityTypeBossBattleMark2 {
		// ActivityProxy:InitActivityBossData indexes lists 1 and 2 (the
		// stages' expedition drops taken, and their counters) unchecked
		info.Date1KeyValueList = []*protobuf.KEYVALUELIST_P11{{Key: proto.Uint32(1)}, {Key: proto.Uint32(2)}}
	}
	// motor: the building page indexes lists 1 (material) and 2 (levels) unchecked (buildingbuff.go)
	if config.Type == activityTypeBuildingBuff {
		info.Date1KeyValueList = []*protobuf.KEYVALUELIST_P11{{Key: proto.Uint32(1)}, {Key: proto.Uint32(buildingLevelList)}}
	}
	// motor: the crafting station and the gifts index list 1 (islandcamp.go)
	// motor: the Stronghold reads the rewards taken per area from list 1 at
	// login (youmiyastrongholdlayer.lua getKVPList(1, area)); without it they show unclaimed
	if config.Type == activityTypeWorkbench || config.Type == activityTypeSculpture || config.Type == activityTypeStronghold {
		info.Date1KeyValueList = []*protobuf.KEYVALUELIST_P11{{Key: proto.Uint32(1)}}
	}
	return info
}

// commanderActivity is activity id's config, and whether it runs at now for
// the commander: at its activity_template time or at the commander's own
// (commanderActivities).
func (game *Game) commanderActivity(ctx context.Context, commanderID, id uint32, now time.Time) (activityConfig, bool, error) {
	if config, open := openActivity(id, now); open {
		return config, true, nil
	}
	own, err := commanderActivities(ctx, game.DB.Queries, commanderID, now)
	if err != nil {
		return activityConfig{}, false, err
	}
	config, ok := activityConfigs[id]
	_, running := own[id]
	return config, ok && running, nil
}

// handleActivityOperation answers ActivityOperationCommand (CS_11202). The
// client updates the activity's data itself on success (updateActivityData),
// the server only stores it and hands out the awards: there is no SC_11201.
//   - 7-day login (cmd 1): the next day's activity_7_day_sign drop, once per
//     server day.
//   - monthly sign-in (cmd 1): activity_month_sign[month].dayN for the Nth
//     sign-in of the month, once per day.
//   - task list (cmd 1): accepts the activity's tasks.
//   - feast: FeastOpCommand's cmds, see feastOperation.
//   - island outfit draw: islandDrawOperation; the sixth anniversary
//     island and its flower field: islandOperation, flowerFieldOperation.
//   - the passes (cruise, Black Friday): their levels' claims,
//     passOperation (passes.go).
//   - the event pages (eventpages.go): the skin bundle (131), the skin
//     coupons (68, 124), the META shop (119) and the PT rewards (74, 174).
//
// Anything else, or a refused operation, gets result 1 (activity_op_error),
// motor: and an ended activity 3 (common_activity_end);
// motor: every refusal is logged with the activity, its type and the
// request's args (logActivityRefusal).
func (game *Game) handleActivityOperation(client *connection.Client, req *protobuf.CS_11202) error {
	ctx := context.Background()
	config, open, err := game.commanderActivity(ctx, client.CommanderID, req.GetActivityId(), time.Now()) // motor: now moved to signOperation
	if err != nil {
		return err
	}
	// motor: each type's handler, the same activityOperation that events
	// check reads
	if operation := activityOperation(config.Type); open && operation != nil {
		return operation(game, client, config, req)
	}
	// motor: why, for the log
	err = errActivityUnhandled
	if !open {
		err = errActivityNotOpen
	}
	return game.refuseActivityOperation(client, req, config, open, err)
}

// motor: activityOperationFunc is a CS_11202 handler. The dispatcher's
// branches are activityOperation's: events check reads the same
// function, so the types it calls handled are the server's own.
type activityOperationFunc func(game *Game, client *connection.Client, config activityConfig, req *protobuf.CS_11202) error

// activityOperation is the handler of CS_11202 for an open activity of that
// type, nil when the server has none, in the order the dispatcher tried
// them:
func activityOperation(kind uint32) activityOperationFunc {
	switch kind {
	case activityTypeFeast:
		return (*Game).feastOperation
	case activityTypeIslandDrawAward:
		return (*Game).islandDrawOperation
	case activityTypeIsland:
		return (*Game).islandOperation
	case activityTypeFlowerField:
		return (*Game).flowerFieldOperation
	// the passes (passes.go)
	case activityTypeCruise, activityTypeHei5:
		return (*Game).passOperation
	}
	switch {
	// a limited construction's builds (activitybuild.go)
	case isActivityBuild(kind):
		return (*Game).activityBuild
	// the commander level rewards (levelaward.go)
	case kind == activityTypeLevelAward:
		return (*Game).levelAwardOperation
	// the research catch-up's series (teccatchup.go)
	case kind == activityTypeTecCatchup:
		return (*Game).tecCatchupOperation
	// motor: the questlines a tap starts, Akashi's (tapquests.go)
	case kind == activityTypeTapQuest:
		return (*Game).tapQuestOperation
	// the event pages: bundles, coupons, META shop, PT rewards (eventpages.go)
	case isEventPageOperation(kind):
		return (*Game).eventPageOperation
	}
	switch kind {
	// the boss rush and the picture puzzles (bossrush.go, puzzle.go)
	case activityTypeBossRush, activityTypeBossRushDalCollab: // motor: and the DATE A LANE collab's sectors (collabbossrush.go)
		return (*Game).bossRushOperation
	case activityTypePuzzle:
		return (*Game).puzzleOperation
	// the 7-day login, the monthly sign-in and the task lists (cmd 1)
	case activityType7DaysLogin, activityTypeMonthSign, activityTypeTaskList:
		return (*Game).signOperation
	// motor: the skin story pages (skinstories.go)
	case activityTypeSkinStory:
		return (*Game).skinStoryOperation
	// motor: the event's lent ship (npcloans.go)
	case activityTypeNpcCollection:
		return (*Game).npcCollectionOperation
	// motor: the event's buildings (buildingbuff.go)
	case activityTypeBuildingBuff:
		return (*Game).buildingBuffOperation
	// motor: the construction Wishing Well (wishingwell.go)
	case activityTypeBuildPray:
		return (*Game).prayOperation
	// motor: the Monopoly board (monopoly.go)
	case activityTypeMonopoly:
		return (*Game).monopolyOperation
	// motor: "Help me, Miss Lala!" (puzzleconnect.go)
	case activityTypePuzzleConnect:
		return (*Game).puzzleConnectOperation
	// motor: the event's hot spring (hotspring.go)
	case activityTypeHotSpring:
		return (*Game).hotSpringOperation
	// motor: the second hot spring (hotspring2.go)
	case activityTypeHotspring2:
		return (*Game).hotSpring2Operation
	// motor: the Lunar New Year red envelopes (redpackets.go)
	case activityTypeRedPackets:
		return (*Game).redPacketOperation
	// motor: the Spring Festival fireworks (fireworks.go)
	case activityTypeFirework:
		return (*Game).fireworkOperation
	// motor: the beach's board of red envelopes (packetlottery.go)
	case activityTypePacketLottery:
		return (*Game).packetLotteryOperation
	// motor: the single events of a map (singleevents.go)
	case activityTypeSingleEvent:
		return (*Game).singleEventOperation
	// motor: the prize pools (lottery.go)
	case activityTypeLottery:
		return (*Game).lotteryOperation
	// motor: World Within the Painting, tiles and landmarks (worldinpicture.go)
	case activityTypeWorldInPicture:
		return (*Game).worldPictureOperation
	// motor: the castle investigation and its dice (castle.go)
	case activityTypeCastle:
		return (*Game).castleOperation
	// motor: Dreamland, the park's maps and things explored (dreamland.go)
	case activityTypeDreamland:
		return (*Game).dreamlandOperation
	// motor: the Zuma game's rounds and invitation (zuma.go)
	case activityTypeZuma:
		return (*Game).zumaOperation
	// motor: the sign-in done by hand (manualsign.go)
	case activityTypeManualSign:
		return (*Game).manualSignOperation
	// motor: the turntable of missions (turntable.go)
	case activityTypeTurntable:
		return (*Game).turntableOperation
	// motor: the card puzzle page (cardpuzzle.go)
	case activityTypeCardPuzzle:
		return (*Game).cardPuzzleOperation
	// motor: the Sweet Memories delegation (loveletterup.go)
	case activityTypeLoveLetterUp:
		return (*Game).loveLetterUpOperation
	// motor: the holiday villa (holidayvilla.go)
	case activityTypeHolidayVilla:
		return (*Game).villaOperation
	// motor: the cruise (liner.go)
	case activityTypeLiner:
		return (*Game).linerOperation
	// motor: the prize of the New Year shrine (shrine.go)
	case activityTypeShrine:
		return (*Game).shrineOperation
	// motor: Reverse Pac-Man (reversepacman.go)
	case activityTypeReversePacman:
		return (*Game).pacmanOperation
	// motor: the event's boss stages won (bosssingle.go)
	case activityTypeBossSingle:
		return (*Game).bossSingleOperation
	// motor: a ticket for an extra bonus clear of a boss battle stage (activitybossbattle.go)
	case activityTypeBossBattleMark2:
		return (*Game).actBossOperation
	// motor: voting in the popularity election (voting.go)
	case activityTypeVote:
		return (*Game).voteOperation
	// motor: the Springtide Inn (town2.go)
	case activityTypeTown2:
		return (*Game).townOperation
	// motor: the frontier town (frontiertown.go)
	case activityTypeFrontierTown:
		return (*Game).frontierOperation
	// motor: the island's base camp, crafting station and gifts (islandcamp.go)
	case activityTypeBuildingBuff2:
		return (*Game).campOperation
	case activityTypeWorkbench:
		return (*Game).workbenchOperation
	case activityTypeSculpture:
		return (*Game).sculptureOperation
	// motor: the Atelier Yumia stronghold (stronghold.go)
	case activityTypeStronghold:
		return (*Game).strongholdOperation
	// motor: the Luxury Bay mall (mall.go)
	case activityTypeMall:
		return (*Game).mallOperation
	// motor: the event's commissions (eventcommissions.go)
	case activityTypeCollectionEvent:
		return (*Game).eventCommissionOperation
	// motor: the Ninjutsu Dojo of The Ninja Scrolls (train.go)
	case activityTypeTrain:
		return (*Game).trainOperation
	}
	return nil
}

// motor: signOperation is CS_11202 cmd 1 of the 7-day login, the monthly
// sign-in and the task lists (once the dispatcher's own switch); any
// other cmd is refused.
func (game *Game) signOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	var err error
	activityType := config.Type
	if req.GetCmd() != 1 { // motor: an open activity here
		activityType = 0
	}
	switch activityType {
	case activityType7DaysLogin:
		days := sevenDaySignConfigs[config.ConfigID].FrontDrops
		err = game.tx(ctx, client, func(tx *Tx) error {
			queries := tx.Queries
			state, err := activityState(ctx, queries, client.CommanderID, config)
			if err != nil {
				return err
			}
			if int(state.Data1) >= len(days) || (state.Data2 != 0 && sameServerDay(time.Unix(int64(state.Data2), 0), now)) {
				return errRefused
			}
			reply.AwardList = configDrops(days[state.Data1 : state.Data1+1])
			if err := tx.grantDrops(reply.AwardList); err != nil {
				return err
			}
			state.Data1++
			state.Data2 = uint32(now.Unix())
			return queries.SaveActivity(ctx, db.SaveActivityParams(state))
		})
	case activityTypeMonthSign:
		err = game.tx(ctx, client, func(tx *Tx) error {
			queries := tx.Queries
			state, err := activityState(ctx, queries, client.CommanderID, config)
			if err != nil {
				return err
			}
			state = monthSignState(state, now)
			days := state.Data1List
			today := uint32(now.In(gamedata.Zone()).Day())
			if slices.Contains(days, today) || len(days) >= len(monthSignDrops[0]) {
				return errRefused
			}
			reply.AwardList = configDrops([][]uint32{monthSignDrops[state.Data2-1][len(days)]})
			if err := tx.grantDrops(reply.AwardList); err != nil {
				return err
			}
			// motor: the activity dispatcher and the passes (passes.go)
			// "Collect monthly login rewards N times" (the cruise pass,
			// Black Friday's "Log in to the game")
			tx.event(TaskEvent{SubType: TaskSubMonthSign, Count: 1})
			state.Data1List = append(days, today)
			return queries.SaveActivity(ctx, db.SaveActivityParams(state))
		})
	case activityTypeTaskList:
		// the tasks are pushed (SC_20003) before SC_11203
		err = game.tx(ctx, client, func(tx *Tx) error {
			return tx.openTaskListDays(config, now)
		})
	// motor: another cmd (once the dispatcher's own switch)
	default:
		err = errActivityUnhandled // motor: a cmd the page doesn't have
	}
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err) // motor: refused, with its reason in the log
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// motor: refuseActivityOperation answers a refused CS_11202. The client only
// shows "activity_op_error"; the log says which activity and what it asked
// (eventpages.go). An ended activity answers 3 ("common_activity_end"), an
// ended construction 1 ("activity_build_end_tip") [cliente:
// activityoperationcommand.lua, callback de 11203].
func (game *Game) refuseActivityOperation(client *connection.Client, req *protobuf.CS_11202, config activityConfig, open bool, err error) error {
	logActivityRefusal(req, config, open, err)
	if err != errActivityNotOpen || isActivityBuild(config.Type) {
		err = errRefused
	}
	return client.Send(&protobuf.SC_11203{Result: result(err)})
}

// taskListDays are a task list activity's config_data: the tasks of each
// day, a day being one id or a list of them.
func taskListDays(config activityConfig) [][]uint32 {
	var raw []json.RawMessage
	if json.Unmarshal(config.ConfigData, &raw) != nil {
		return nil
	}
	days := make([][]uint32, len(raw))
	for i, day := range raw {
		days[i] = gamedata.IDs(day)
	}
	return days
}

// openTaskListDays answers a task list's CS_11202 cmd 1: a day's tasks are
// handed out once that day is reached, counted in server days from the
// activity's start (data1, the day it starts being day 1). data3 is the day
// the page shows: ActivityOperationCommand sets it to the day of the first
// task held and not claimed (getActivityTask), and the page reads it back
// from SC_11200 at the next login (SkinTemplatePage.OnUpdateFlush).
func (tx *Tx) openTaskListDays(config activityConfig, now time.Time) error {
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	days := taskListDays(config)
	open := len(days)
	if state.Data1 != 0 {
		start := startOfDay(time.Unix(int64(state.Data1), 0))
		open = min(open, int(startOfDay(now).Sub(start).Hours()/24)+1)
	}
	if open < 1 {
		return errRefused
	}
	var due []uint32
	for _, day := range days[:open] {
		due = append(due, day...)
	}
	added, err := acceptTasks(tx.ctx, tx.Queries, tx.commanderID, due, uint32(now.Unix()))
	if err != nil {
		return err
	}
	if added != nil {
		tx.push(added)
	}
	for i, day := range days[:open] {
		for _, id := range day {
			task, err := tx.GetTask(tx.ctx, db.GetTaskParams{CommanderID: tx.commanderID, TaskID: id})
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if task.SubmitTime == 0 {
				state.Data3 = uint32(i + 1)
				return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
			}
		}
	}
	return nil
}
