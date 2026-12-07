package game

// motor: the sign-in the commander does by hand (activity type 109,
// MANUAL_SIGN): 5082 (Black Friday 2023), 5654, 5705, 41376 and
// 51153.
//
// What the client fixes [cliente: model/vo/activityvos/manualsignactivity.lua;
// controller/command/activity/activitymanualsigncommand.lua,
// manualsigndonecommand.lua; model/proxy/activityproxy.lua (the sign-in it
// asks for by itself); activity_event_sign]:
//   - CS_11202 cmd 1 signs today: the day's index since the start joins
//     data1_list and data1 counts it, once a day;
//   - cmd 2 takes the prizes of the days signed and not taken yet, in order:
//     the n-th day signed gives drop_display[n] of the activity's row of
//     activity_event_sign (an empty entry gives nothing), up to its last. The
//     client lists them in arg_list, adds them to data2_list and counts them
//     in data2.

import (
	"encoding/json"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeManualSign = 109        // ACTIVITY_TYPE_MANUAL_SIGN
	manualSignTaken        = 0xB0FF6D02 // data2_list: the prizes taken (a key-value list, the row has no such column)
)

var (
	errManualSigned = refusal{"signed in today already", resultFailed}
	errManualPrize  = refusal{"no sign-in prize to take", resultFailed}
)

// manualSignDrops are activity_event_sign's drop_display, by activity: a
// day's drop, nil for a day without one.
var manualSignDrops = sync.OnceValue(func() map[uint32][][]uint32 {
	rows, _ := gamedata.Table[struct {
		DropDisplay []json.RawMessage `json:"drop_display"`
	}]("activity_event_sign")
	out := map[uint32][][]uint32{}
	for id, row := range rows {
		days := make([][]uint32, len(row.DropDisplay))
		for i, raw := range row.DropDisplay {
			var drop []uint32
			if json.Unmarshal(raw, &drop) == nil && len(drop) == 3 {
				days[i] = drop
			}
		}
		out[id] = days
	}
	return out
})

// manualSignInfo is the page's data2_list.
func manualSignInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Data2List = slices.Sorted(slices.Values(keyValueKeys(lists[manualSignTaken])))
}

