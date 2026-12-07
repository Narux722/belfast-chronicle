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
	"slices"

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

