package game

// motor: the cruise (activity type 114, LINER): 5335, the liner of
// the anniversary of 2024-05 ("Heart-Pounding Holiday Cruise").
//
// What the client fixes [cliente: model/vo/activityvos/lineractivity.lua;
// model/vo/liner/linertime.lua and the group VOs;
// controller/command/activity/activitylineropcommand.lua;
// view/activity/liner/linerscene.lua, linermediator.lua,
// linerlogbookmediator.lua, pages/]:
//   - config_data lists the time groups (a day each), the room groups and
//     the event groups. The times of the day groups, in order, are the
//     cruise's steps: data1 is the step the commander is at (1 at first; past
//     the last one, the cruise is over) and data2 the room of an event step;
//   - a step (activity_liner_time) is a room to visit with its story (type 1
//     and 4, param {room, story}), rooms to explore (type 2, param how many,
//     any of the room groups' not explored yet: data4_list) or rooms in order
//     (type 3, param {{room, 1, story, {clues}} or {room, 2, story}}), each
//     with its clues to click or its story;
//   - CS_11202 cmd 1, arg1 the room and arg2 the clue: the client asks once
//     the story played, adds the room to data4_list or the clue to the step's
//     events (date1_key_value_list, {key room, value clue}), moves to the
//     next room when a room's clues are all done and to the next step when
//     the step is (the events start again, data2 back to 1);
//   - cmd 2, 3 and 4 take the prize of a day group (arg1 its place in
//     config_data; its steps done), a room group (its rooms explored) and an
//     event group (its clues found; arg2 the conclusion chosen, any of them):
//     drop_display of the group, flagged in data1_list, data2_list and
//     data3_list by place (data3_list keeps the conclusion).
//
// The ship's name is another activity's (5322, CS_26160, activitystore.go).

import (
	"slices"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeLiner = 114 // ACTIVITY_TYPE_LINER

	linerStepTarget  = 1 // LinerTime.TYPE
	linerStepExplore = 2
	linerStepEvent   = 3
	linerStepStory   = 4
	linerRoomClue    = 1 // LinerTime.EVENT_SUB_TYPE

	// key-value lists (the row has no such columns)
	linerExplored    = 0xB0FF7201 // data4_list: order -> room
	linerEvents      = 0xB0FF7202 // the step's clues found: clue -> room
	linerTimeAwards  = 0xB0FF7203 // data1_list: day group's place -> 1
	linerRoomAwards  = 0xB0FF7204 // data2_list: room group's place -> 1
	linerEventAwards = 0xB0FF7205 // data3_list: event group's place -> conclusion
)

var (
	errLinerOver  = refusal{"the cruise is over", resultFailed}
	errLinerRoom  = refusal{"not the room or the clue of the cruise's step", resultFailed}
	errLinerAward = refusal{"the group's prize isn't earned yet, or was taken", resultFailed}
)

type linerGroup struct {
	IDs         []uint32 `json:"ids"`
	DropDisplay []uint32 `json:"drop_display"`
}

// linerEventRoom is a room of an event step: its clues, none when the room
// is a story.
type linerEventRoom struct {
	room  uint32
	clue  bool
	clues []uint32
}

// linerFlags is a key-value list as the list the client indexes by place.
func linerFlags(list []*protobuf.KEYVALUE_P11, places int) []uint32 {
	flags := make([]uint32, places)
	for _, entry := range list {
		if place := int(entry.GetKey()); place >= 1 && place <= places {
			flags[place-1] = entry.GetValue()
		}
	}
	return flags
}

// linerExploredRooms are the rooms explored, in the order they were.
func linerExploredRooms(list []*protobuf.KEYVALUE_P11) []uint32 {
	sorted := slices.Clone(list)
	slices.SortFunc(sorted, func(a, b *protobuf.KEYVALUE_P11) int { return int(a.GetKey()) - int(b.GetKey()) })
	rooms := make([]uint32, 0, len(sorted))
	for _, entry := range sorted {
		rooms = append(rooms, entry.GetValue())
	}
	return rooms
}

