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
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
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

type linerStep struct {
	ID    uint32          `json:"id"`
	Type  uint32          `json:"type"`
	Param json.RawMessage `json:"param"`
}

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

var (
	linerSteps = sync.OnceValue(func() map[uint32]linerStep {
		rows, _ := gamedata.Table[linerStep]("activity_liner_time")
		return rows
	})
	linerTimeGroups = sync.OnceValue(func() map[uint32]linerGroup {
		rows, _ := gamedata.Table[linerGroup]("activity_liner_time_group")
		return rows
	})
	linerRoomGroups = sync.OnceValue(func() map[uint32]linerGroup {
		rows, _ := gamedata.Table[linerGroup]("activity_liner_room_group")
		return rows
	})
	linerEventGroups = sync.OnceValue(func() map[uint32]linerGroup {
		rows, _ := gamedata.Table[linerGroup]("activity_liner_event_group")
		return rows
	})
)

// linerPlan is an activity's cruise: its groups and its steps in order.
type linerPlan struct {
	timeGroups, roomGroups, eventGroups []uint32
	steps                               []linerStep
}

func linerPlanOf(config activityConfig) linerPlan {
	var groups [][]uint32
	_ = json.Unmarshal(config.ConfigData, &groups)
	plan := linerPlan{}
	if len(groups) < 3 {
		return plan
	}
	plan.timeGroups, plan.roomGroups, plan.eventGroups = groups[0], groups[1], groups[2]
	for _, group := range plan.timeGroups {
		for _, id := range linerTimeGroups()[group].IDs {
			plan.steps = append(plan.steps, linerSteps()[id])
		}
	}
	return plan
}

// room is the room of a step that is one room and its story.
func (step linerStep) room() uint32 {
	var param []json.RawMessage
	var room uint32
	if json.Unmarshal(step.Param, &param) == nil && len(param) > 0 {
		_ = json.Unmarshal(param[0], &room)
	}
	return room
}

// explores is how many rooms an explore step asks for (tonumber(param)).
func (step linerStep) explores() int {
	if step.Type != linerStepExplore {
		return 0
	}
	var n int
	if json.Unmarshal(step.Param, &n) == nil {
		return n
	}
	var text string
	if json.Unmarshal(step.Param, &text) == nil {
		n, _ = strconv.Atoi(text)
	}
	return n
}

// rooms are the rooms of an event step, in order.
func (step linerStep) rooms() []linerEventRoom {
	if step.Type != linerStepEvent {
		return nil
	}
	var param [][]json.RawMessage
	_ = json.Unmarshal(step.Param, &param)
	var rooms []linerEventRoom
	for _, entry := range param {
		if len(entry) < 2 {
			continue
		}
		var room linerEventRoom
		var kind uint32
		_ = json.Unmarshal(entry[0], &room.room)
		_ = json.Unmarshal(entry[1], &kind)
		room.clue = kind == linerRoomClue
		if len(entry) > 3 {
			_ = json.Unmarshal(entry[3], &room.clues) // {} when there are none
		}
		rooms = append(rooms, room)
	}
	return rooms
}

// linerStepAt is the step data1 names (1 at first) and its place; over once
// data1 is past the last.
func (plan linerPlan) stepAt(data1 uint32) (step linerStep, at int, over bool) {
	at = max(int(data1), 1)
	if at > len(plan.steps) {
		return linerStep{}, at, true
	}
	return plan.steps[at-1], at, false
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

// linerInfo is the cruise as LinerActivity reads it.
func linerInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	plan := linerPlanOf(config)
	if info.GetData1() == 0 {
		info.Data1 = proto.Uint32(1)
	}
	if info.GetData2() == 0 {
		info.Data2 = proto.Uint32(1)
	}
	info.Data1List = linerFlags(lists[linerTimeAwards], len(plan.timeGroups))
	info.Data2List = linerFlags(lists[linerRoomAwards], len(plan.roomGroups))
	info.Data3List = linerFlags(lists[linerEventAwards], len(plan.eventGroups))
	info.Data4List = linerExploredRooms(lists[linerExplored])
	info.Date1KeyValueList = nil
	for _, entry := range lists[linerEvents] {
		info.Date1KeyValueList = append(info.Date1KeyValueList, &protobuf.KEYVALUELIST_P11{Key: proto.Uint32(entry.GetValue()), Value: proto.Uint32(entry.GetKey())})
	}
}

// linerOperation is the cruise's CS_11202.
func (game *Game) linerOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		all, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
		if err != nil {
			return err
		}
		lists := all[config.ID]
		plan := linerPlanOf(config)
		if req.GetCmd() == 1 {
			return tx.linerVisit(config, plan, state, lists, req.GetArg1(), req.GetArg2())
		}
		drops, err := tx.linerAward(config, plan, state, lists, req.GetCmd(), req.GetArg1(), req.GetArg2())
		reply.AwardList = drops
		return err
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// linerVisit is cmd 1: a room visited, explored or a clue found.
func (tx *Tx) linerVisit(config activityConfig, plan linerPlan, state db.CommanderActivity, lists map[uint32][]*protobuf.KEYVALUE_P11, room, clue uint32) error {
	step, at, over := plan.stepAt(state.Data1)
	if over {
		return errLinerOver
	}
	done := false
	switch step.Type {
	case linerStepTarget, linerStepStory:
		if room != step.room() {
			return errLinerRoom
		}
		done = true
	case linerStepExplore:
		explored := linerExploredRooms(lists[linerExplored])
		known := false
		for _, group := range plan.roomGroups {
			known = known || slices.Contains(linerRoomGroups()[group].IDs, room)
		}
		asked := 0
		for _, earlier := range plan.steps[:at] {
			asked += earlier.explores()
		}
		if !known || slices.Contains(explored, room) || len(explored) >= asked {
			return errLinerRoom
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, linerExplored, uint32(len(explored)+1), room); err != nil {
			return err
		}
		done = len(explored)+1 >= asked
	case linerStepEvent:
		rooms := step.rooms()
		place := max(int(state.Data2), 1)
		if place > len(rooms) || rooms[place-1].room != room {
			return errLinerRoom
		}
		found := keyValueKeys(lists[linerEvents])
		roomDone := true
		if rooms[place-1].clue {
			if !slices.Contains(rooms[place-1].clues, clue) || slices.Contains(found, clue) {
				return errLinerRoom
			}
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, linerEvents, clue, room); err != nil {
				return err
			}
			found = append(found, clue)
			for _, wanted := range rooms[place-1].clues {
				roomDone = roomDone && slices.Contains(found, wanted)
			}
		}
		switch {
		case roomDone && place == len(rooms):
			done = true
		case roomDone:
			state.Data2 = uint32(place + 1)
		default:
			state.Data2 = uint32(place)
		}
	default:
		return errLinerRoom
	}
	state.Data1 = uint32(at)
	if done {
		state.Data1, state.Data2 = uint32(at+1), 1
		if err := tx.DeleteActivityKeyValueList(tx.ctx, tx.commanderID, config.ID, linerEvents); err != nil {
			return err
		}
	}
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// linerCluesFound are the clues of the steps done and of the one at hand.
func linerCluesFound(plan linerPlan, at int, lists map[uint32][]*protobuf.KEYVALUE_P11) []uint32 {
	found := keyValueKeys(lists[linerEvents])
	for _, step := range plan.steps[:min(at-1, len(plan.steps))] {
		for _, room := range step.rooms() {
			found = append(found, room.clues...)
		}
	}
	return found
}

// linerAward is cmd 2, 3 and 4: the prize of a group whose steps, rooms or
// clues are complete.
func (tx *Tx) linerAward(config activityConfig, plan linerPlan, state db.CommanderActivity, lists map[uint32][]*protobuf.KEYVALUE_P11, cmd, place, choice uint32) ([]*protobuf.DROPINFO, error) {
	_, at, _ := plan.stepAt(state.Data1)
	var group linerGroup
	var listKey, flag uint32 = 0, 1
	earned := false
	switch cmd {
	case 2:
		if place < 1 || int(place) > len(plan.timeGroups) {
			return nil, errLinerAward
		}
		group, listKey = linerTimeGroups()[plan.timeGroups[place-1]], linerTimeAwards
		// its last step done: the steps before the group's and its own
		steps := 0
		for _, id := range plan.timeGroups[:place] {
			steps += len(linerTimeGroups()[id].IDs)
		}
		earned = at > steps
	case 3:
		if place < 1 || int(place) > len(plan.roomGroups) {
			return nil, errLinerAward
		}
		group, listKey = linerRoomGroups()[plan.roomGroups[place-1]], linerRoomAwards
		explored := linerExploredRooms(lists[linerExplored])
		earned = len(group.IDs) > 0
		for _, room := range group.IDs {
			earned = earned && slices.Contains(explored, room)
		}
	case 4:
		if place < 1 || int(place) > len(plan.eventGroups) || choice == 0 {
			return nil, errLinerAward
		}
		group, listKey, flag = linerEventGroups()[plan.eventGroups[place-1]], linerEventAwards, choice
		found := linerCluesFound(plan, at, lists)
		earned = len(group.IDs) > 0
		for _, clue := range group.IDs {
			earned = earned && slices.Contains(found, clue)
		}
	default:
		return nil, errActivityUnhandled
	}
	taken := false
	for _, entry := range lists[listKey] {
		taken = taken || entry.GetKey() == place && entry.GetValue() != 0
	}
	if !earned || taken {
		return nil, errLinerAward
	}
	var drops []*protobuf.DROPINFO
	if len(group.DropDisplay) == 3 {
		drops = configDrops([][]uint32{group.DropDisplay})
		if err := tx.grantDrops(drops); err != nil {
			return nil, err
		}
	}
	return drops, tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, listKey, place, flag)
}
