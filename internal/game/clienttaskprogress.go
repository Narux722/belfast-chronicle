package game

// Activity task progress the client works out itself (local). For some
// sub_types Task:getProgress (model/vo/task/task.lua) doesn't read the
// progress the server sent but counts on its own: the PT an activity
// gathered, the stories read... The client then shows the task done and
// claims it (CS_20205), but nothing on the server records those, its stored
// progress stays 0 and handleSubmitActivityTasks refused the claim
// ("Collect a total of 10,000 Romantic Grails", 25756: 1032 on 51404, with
// 200,300 PT gathered). Here the server counts them the client's way when a
// claim comes:
//   - 1032 TASK_SUB_TYPE_PT_PLUS: the total PT of activity target_id
//     (ActivityPtData:GetTotalPtCount, what SC_11200 sends as its data1:
//     ptTotal);
//   - 1001 TASK_SUB_TYPE_PT: the same for the running PT activity whose PT is
//     resource target_id, or the total of its PT ranking when no PT page
//     counts it (ActivityProxy:GetPTActivityByRes);
//   - 1005 TASK_SUB_STROY: the stories of target_id read
//     (NewStoryMgr:GetPlayedFlag, commander_stories).
// The other client-side sub types (1000 items held, 1002 resources, 1003 /
// 1006 / 1007 virtual items) hand items in or read activity data the server
// doesn't keep yet: left as they are.

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// taskSubBuySupplyShop is task_data_template sub_type 52: goods bought in
// the general (supply) shop, target the item (29211 "Buy 20 Gear Skin Boxes
// (Romantic Academia) from the Supply Shop"). Nothing recorded it: buyGoods
// (shopping.go) does now.
const taskSubBuySupplyShop = 52

const (
	taskSubJoinGuild = 403  // TASK_SUB_TYPE_JOIN_GUILD: 1 while in a guild
	taskSubPT        = 1001 // TASK_SUB_TYPE_PT
	taskSubStories   = 1005 // TASK_SUB_STROY
	taskSubPTPlus    = 1032 // TASK_SUB_TYPE_PT_PLUS
)

// clientTaskProgress is the progress the client counts for a task of
// config, ok false when its sub type isn't one the server works out here.
func clientTaskProgress(ctx context.Context, queries *db.Queries, commanderID uint32, config taskConfig, now time.Time) (uint32, bool, error) {
	switch config.SubType {
	case taskSubJoinGuild:
		// the commander manual's "Join a guild" (23069), claimed with
		// CS_20005 (taskClaim)
		_, inGuild, err := guildMembership(ctx, queries, commanderID)
		if inGuild {
			return 1, true, err
		}
		return 0, true, err
	case taskSubPTPlus:
		ids := gamedata.IDs(config.TargetID)
		if len(ids) == 0 {
			return 0, true, nil
		}
		total, err := activityPTTotal(ctx, queries, commanderID, ids[0])
		return total, true, err
	case taskSubPT:
		ids := gamedata.IDs(config.TargetID)
		if len(ids) == 0 {
			return 0, true, nil
		}
		tables := eventPages()
		for _, activity := range openActivities(now) {
			if !isPTPage(activity.Type) {
				continue
			}
			if row, ok := tables.pts[activity.ConfigID]; ok && row.Pt == ids[0] {
				total, err := activityPTTotal(ctx, queries, commanderID, activity.ID)
				return total, true, err
			}
		}
		for _, activity := range openActivities(now) {
			// the Investigation Funds of A Slightly Paranormal State of Affairs
			// (27610-27613): the ranking alone keeps them, in its data1
			if activity.Type == activityTypePtRank && activity.ConfigID == ids[0] {
				state, err := activityState(ctx, queries, commanderID, activity)
				return state.Data1, true, err
			}
		}
		return 0, true, nil
	case taskSubVitem: // a frontier town's ingots to hand in (frontiertown.go)
		if progress, ok, err := frontierTaskProgress(ctx, queries, commanderID, config, now); ok || err != nil {
			return progress, ok, err
		}
		// any other activity's bag item (virtualbag.go)
		return vitemTaskProgress(ctx, queries, commanderID, config)
	case taskSubGiveVItem: // a virtual item of the event's bag to hand in (eventmissionkinds.go)
		return giveVItemProgress(ctx, queries, commanderID, config)
	case taskSubVitems: // an activity's items to hand in (holidayvilla.go)
		progress, err := vitemsTaskProgress(ctx, queries, commanderID, config)
		return progress, true, err
	case TaskSubCollabBossDefeat: // motor: a DATE A LANE sector seized (collabbossrush.go)
		progress, err := collabBossDefeatProgress(ctx, queries, config, now)
		return progress, true, err
	case taskSubStories:
		var wanted []uint32
		if json.Unmarshal(config.TargetID, &wanted) != nil {
			wanted = gamedata.IDs(config.TargetID)
		}
		read, err := queries.ListStories(ctx, commanderID)
		if err != nil {
			return 0, true, err
		}
		count := uint32(0)
		for _, id := range wanted {
			if slices.Contains(read, id) {
				count++
			}
		}
		return count, true, nil
	}
	// the sub types worked out from the commander's state (questprogress.go)
	return newQuestState(ctx, queries, commanderID).progress(config)
}

// activityPTTotal is the PT activity id's total as the client counts it
// (ptTotal), 0 when it isn't a PT activity.
func activityPTTotal(ctx context.Context, queries *db.Queries, commanderID, id uint32) (uint32, error) {
	activity, ok := activityConfigs[id]
	if !ok || (!isPTPage(activity.Type)) {
		return 0, nil
	}
	row, ok := eventPages().pts[activity.ConfigID]
	if !ok {
		return 0, nil
	}
	state, err := activityState(ctx, queries, commanderID, activity)
	if err != nil {
		return 0, err
	}
	return ptTotal(ctx, queries, commanderID, state, row)
}
