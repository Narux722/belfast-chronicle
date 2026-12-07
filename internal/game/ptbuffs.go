package game

// The idol training of the PT pages with buffs (ACTIVITY_TYPE_PT_BUFF 74 and
// its MARK2 174; Heart-Linking Harmony 5308 in r05, Vacation Lane 50806 in
// h03; static audit of the rotations, M2).
//
// What the client fixes [cliente: view/activity/data/activityptdata.lua,
// Update / CanTrain / GetCurBuffInfos / isInBuffTime;
// view/activity/subpages/idolv3ptpage.lua, showMsgBox;
// controller/command/activity/activitynewptopcommand.lua, cmd 3;
// view/helper/buffhelper.lua [ACTIVITY_TYPE_PT_BUFF]]:
//   - data3_list are the buffs in force, one per activity_event_pt buff_group
//     (a group is a buff's levels); BuffHelper turns each into an
//     ActivityBuff for the battles;
//   - data2_list are the training points spent: target_buff values (PT
//     targets); CanTrain is the first one not spent that is at most the
//     page's level + 1, and the page offers the training when it is at most
//     the level (the targets claimed in a row);
//   - cmd 3 trains: arg1 that point, arg2 the next level of a buff in force;
//     the client puts arg1 in data2_list and arg2 in place of the old level,
//     and shows award_list;
//   - a group's last level gives its drop_display item [buff, drop] (the wiki
//     EN, Heart-Linking Harmony "Idol Training": "Once maxed, each of them
//     will give a unique event item");
//   - only while isInBuffTime (buff_time before the server's now, "always",
//     or "stop").
// The buffs start at their first level (the wiki: the three buffs "will stay
// for the duration of the event, can be upgraded"; GetCurBuffInfos shows
// nothing without them).
//
// Kept in commander_activity_key_values: ptBuffTrainedList (target -> 1) and
// ptBuffLevelList (group from 1 -> the buff in force), never sent as data1
// key-value lists.

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	ptBuffTrainedList = 0xB0FF4A02 // data2_list: the targets spent training
	ptBuffLevelList   = 0xB0FF4A03 // data3_list: group (from 1) -> buff in force
)

var (
	errPtBuffTime error = refusal{"the page's buff time is over", resultFailed}
	errPtBuffNext error = refusal{"not the next level of a buff in force", resultFailed}
)

// ptBuffGroups are a PT page's buff groups (activity_event_pt buff_group),
// nil without them.
func ptBuffGroups(row eventPtRow) [][]uint32 {
	var groups [][]uint32
	if json.Unmarshal(row.BuffGroup, &groups) != nil {
		return nil
	}
	return groups
}

// ptInBuffTime is ActivityPtData:isInBuffTime at now.
func ptInBuffTime(row eventPtRow, now time.Time) bool {
	var word string
	if json.Unmarshal(row.BuffTime, &word) == nil {
		return word == "always"
	}
	var when [2][3]int
	if json.Unmarshal(row.BuffTime, &when) != nil {
		return false
	}
	end := time.Date(when[0][0], time.Month(when[0][1]), when[0][2], when[1][0], when[1][1], when[1][2], 0, gamedata.Zone())
	return now.Before(end)
}

// ptLevel is ActivityPtData's level: the targets claimed in a row.
func ptLevel(row eventPtRow, state db.CommanderActivity) uint32 {
	claimed := slices.Sorted(slices.Values(state.Data1List))
	level := uint32(0)
	for i, target := range claimed {
		if i >= len(row.Target) || target != row.Target[i] {
			break
		}
		level = uint32(i) + 1
	}
	return level
}

// ptBuffsInForce are the buff in force of each group: its first level until
// trained.
func ptBuffsInForce(groups [][]uint32, levels []*protobuf.KEYVALUE_P11) []uint32 {
	inForce := make([]uint32, len(groups))
	for g, group := range groups {
		if len(group) > 0 {
			inForce[g] = group[0]
		}
	}
	for _, entry := range levels {
		if g := int(entry.GetKey()) - 1; g >= 0 && g < len(inForce) && slices.Contains(groups[g], entry.GetValue()) {
			inForce[g] = entry.GetValue()
		}
	}
	return inForce
}

// ptBuffAward is the drop_display item of a group's last level.
func ptBuffAward(row eventPtRow, buff uint32) []uint32 {
	var pairs [][2]json.RawMessage
	if json.Unmarshal(row.DropDisplay, &pairs) != nil {
		return nil
	}
	for _, pair := range pairs {
		var id uint32
		var drop []uint32
		if json.Unmarshal(pair[0], &id) == nil && id == buff && json.Unmarshal(pair[1], &drop) == nil && len(drop) >= 3 {
			return drop
		}
	}
	return nil
}

// ptBuffInfo is the page's data2_list and data3_list.
func ptBuffInfo(row eventPtRow, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	groups := ptBuffGroups(row)
	if len(groups) == 0 {
		return
	}
	info.Data2List = keyValueKeys(lists[ptBuffTrainedList])
	info.Data3List = ptBuffsInForce(groups, lists[ptBuffLevelList])
}

// trainPTBuff is the page's cmd 3: target spends a training point to raise
// a buff in force to next.
func (tx *Tx) trainPTBuff(config activityConfig, row eventPtRow, state db.CommanderActivity, target, next uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	groups := ptBuffGroups(row)
	if len(groups) == 0 {
		return nil, errEventPageCmd
	}
	if !ptInBuffTime(row, now) {
		return nil, errPtBuffTime
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	mine := lists[config.ID]
	switch {
	case !slices.Contains(gamedata.IDs(row.TargetBuff), target):
		return nil, errPtTarget
	case slices.Contains(keyValueKeys(mine[ptBuffTrainedList]), target):
		return nil, errPtClaimed
	case target > ptLevel(row, state):
		return nil, errPtNotReached
	}
	inForce := ptBuffsInForce(groups, mine[ptBuffLevelList])
	group, level := -1, 0
	for g, buffs := range groups {
		if k := slices.Index(buffs, next); k > 0 && inForce[g] == buffs[k-1] {
			group, level = g, k
		}
	}
	if group < 0 {
		return nil, errPtBuffNext
	}
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, ptBuffTrainedList, target, 1); err != nil {
		return nil, err
	}
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, ptBuffLevelList, uint32(group)+1, next); err != nil {
		return nil, err
	}
	var drops []*protobuf.DROPINFO
	if level == len(groups[group])-1 {
		if drop := ptBuffAward(row, next); drop != nil {
			drops = mergeDrop(drops, drop[0], drop[1], drop[2])
		}
	}
	return drops, tx.grantDrops(drops)
}
