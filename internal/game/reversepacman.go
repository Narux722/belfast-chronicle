package game

// Reverse Pac-Man (activity type 137, REVERSE_PACMAN): r13's
// 51131, "A Slightly Paranormal State of Affairs". The chase is played in
// the client; the server keeps the progress, charges and pays what the
// tables say.
//
// What the client fixes [cliente: controller/command/reversepacman/*;
// model/vo/activityvos/reversepacmanactivity.lua (a VirtualBagActivity);
// view/activity/reversepacman/reversepacmantools.lua, technology/hr/
// reversepacmantechnologyhrview.lua; model/vo/drop.lua; activity_chasing_level
// and _character; the activity's config_client]:
//   - data1KeyValueList[1] is the event's items (the activity's virtual bag),
//     [2] each level's best time, [3] each hired role's favorability;
//   - CS_11202 cmd 1 hires arg1 (a role of chasing_char, its unlock story
//     seen): the client takes need [item, count] off the bag and adds
//     love_point; cmd 2 gives arg1 a gift (arg2 giftItemID): one gift off,
//     favorability + 1; cmd 3 passes level arg1 in arg2 seconds
//     (UpdatePassStage keeps the best time) and shows award_list; cmd 4 adds
//     1 favorability (a level-up story's option); favorability stops at
//     love_level's last value;
//   - the items (virtual_type 103, link_id the activity: the invitation
//     letter, the gift, the skills) are no type the client's Drop adds to
//     the bag: the server keeps them there and sends the activity again
//     (SC_11201) after the reply that gave them.

import (
	"encoding/json"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

const (
	activityTypeReversePacman = 137 // ACTIVITY_TYPE_REVERSE_PACMAN

	pacmanStageList        = 2 // data1KeyValueList[2]: level -> best time
	pacmanFavorabilityList = 3 // data1KeyValueList[3]: role -> favorability
	vitemTypeActivityPT    = 103
)

var (
	errPacmanRole  = refusal{"not a role of the page, locked, hired already or not hired", resultFailed}
	errPacmanTop   = refusal{"favorability at its top", resultFailed}
	errPacmanLevel = refusal{"not a level, not open yet or no time", resultFailed}
	errPacmanGift  = refusal{"not the page's gift item", resultFailed}
)

// activity_chasing_character row
type pacmanRole struct {
	Need          []uint32   `json:"need"` // [item, count]
	LovePoint     uint32     `json:"love_point"`
	LoveLevel     [][]uint32 `json:"love_level"` // [level, favorability]
	UnlockStoryID uint32     `json:"unlock_story_id"`
}

// activity_chasing_level row
type pacmanLevel struct {
	FirstClearReward [][]uint32        `json:"first_clear_reward"`
	UnlockDate       []json.RawMessage `json:"unlock_date"` // [[[y,m,d],[h,m,s]]]
}

// the page's config_client
type pacmanPage struct {
	ChasingChar     []uint32 `json:"chasing_char"`
	GiftItemID      uint32   `json:"giftItemID"`
	InterviewItemID uint32   `json:"interviewItemID"`
}

// maxFavorability is love_level's last value.
func (role pacmanRole) maxFavorability() uint32 {
	if len(role.LoveLevel) == 0 || len(role.LoveLevel[len(role.LoveLevel)-1]) < 2 {
		return 0
	}
	return role.LoveLevel[len(role.LoveLevel)-1][1]
}

// open is whether a level's unlock_date has passed (IsUnlockStage).
func (level pacmanLevel) open(now time.Time) bool {
	if len(level.UnlockDate) == 0 {
		return false
	}
	var at [2][3]int
	if json.Unmarshal(level.UnlockDate[0], &at) != nil {
		return false
	}
	date := time.Date(at[0][0], time.Month(at[0][1]), at[0][2], at[1][0], at[1][1], at[1][2], 0, gamedata.Zone())
	return !now.Before(date)
}

// pacmanInfo is the page as the client reads it: its three key-value lists.
func pacmanInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Date1KeyValueList = nil
	for _, key := range []uint32{virtualBagList, pacmanStageList, pacmanFavorabilityList} {
		info.Date1KeyValueList = append(info.Date1KeyValueList, &protobuf.KEYVALUELIST_P11{Key: proto.Uint32(key), ValueList: lists[key]})
	}
}

