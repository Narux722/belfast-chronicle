package game

// The events of the campaign and event maps: what the client's
// map_event_list and map_event_template put on a stage beside its waves.
//
// map_event_list names a stage's events, on a first clear (event_list) and in
// Clearing Mode (event_list_loop; none on most). An event is a
// map_event_template row:
//
//   - address: the cell it stands on, if it has one. It goes to the client as
//     a cell of the map with item_type 9 (AttachStory), item_id the event,
//     item_data its type and item_flag its preinstall, the numbers of
//     ChapterConst [client: model/vo/chapterleveldata.lua update;
//     view/level/levelgrid.lua updateAttachment]. Type 3 (StoryTrigger) is a
//     layer of its own (cellAttachments): it shares its cell with whatever
//     stands there, so it is a second entry of the cell list.
//   - effect: what happens when it springs. "enemy" brings fleets, each its
//     expedition (or one of several) and its cell; "flag", "flag_if" and
//     "flag_random" change a status of the sortie (extra_flag_list), from one
//     to another, 0 being none; the client gives the status its strategy
//     (chapter_status_effect): the icon, the text and the buff in battle.
//
//   - "jump" and "jumpsub" are a portal (type 4), Dreamwaker's Butterfly's: a
//     fleet that ends its move on it, or a submarine fleet sent there, comes
//     out on the cell the effect names ("Every portal has a fixed destination
//     point it teleports to" [W EN]), unless another fleet stands on it
//     [client: controller/command/stage/chapteroproutine.lua
//     doTeleportByPortal, which moves it on its side from the event's id on
//     the cell]. Clearing Mode has none: its maps have no walls to jump.
//
//   - an obstacle (type 2) blocks its cell while its flag is 3 and lets
//     through once it is 4 [client: model/vo/chapterleveldata.lua
//     existBarrier]: the seals, the ice and the walls of the labyrinth. A
//     story (type 1) is a cell a fleet can stop on and not go through until
//     its scene was seen (OpStory, 10; doPlayStory).
//
// The client doesn't read the other effects, nor do its tables say when an event springs: that is the
// server's. An event with a cell is on the map from the start; one without
// it springs as the map opens, unless map_events.json gives another moment,
// with its source. That the fleets of the events are there from the start is
// what the rows' own waves count on: the SP of Revelations of Dust (1710041)
// has 4 Siren fleets in its events and enemy_refresh [0,0,0,0,9], whose 9
// fleets come after the 4th battle (chapterwaves.go).
//
// What a sortie remembers of its events goes in its ambushed list, as the
// waves do (chapterwaves.go).

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	attachStory = 9 // ChapterConst.AttachStory: an event's cell

	eventStory    = 1 // ChapterConst.Story
	eventObstacle = 2 // ChapterConst.StoryObstacle
	eventTrigger  = 3 // ChapterConst.StoryTrigger, a layer over its cell
	eventPortal   = 4 // ChapterConst.EventTeleport

	opStory = 10 // ChapterConst.OpStory

	cellFlagTriggerActive   = 3 // ChapterConst.CellFlagTriggerActive
	cellFlagTriggerDisabled = 4 // ChapterConst.CellFlagTriggerDisabled
)

const (
	markEvents = markWaves + 6 // [markEvents, 1]: the sortie has its events
	markSprung = 1 << 18       // [markSprung | event, times it sprang]
)

// eventFleet is a fleet an "enemy" effect brings: one of its expeditions, on
// its cell.
type eventFleet struct {
	expeditions []uint32
	at          [2]uint32
}

// statusChange is a "flag" or "flag_if" effect: the status from gives way to
// to; 0 is none.
type statusChange struct {
	from, to uint32
}

// statusDraw is a "flag_random" effect: one of the statuses, by weight (0:
// none).
type statusDraw struct {
	from    uint32
	options []weightedExpedition // id, weight
}

// stageEvent is a map_event_template row as the server uses it.
type stageEvent struct {
	id, kind, flag uint32
	at             [2]uint32
	hasCell        bool
	fleets         []eventFleet
	status         []statusChange
	draws          []statusDraw
	jump, jumpSub  *[2]uint32  // where a portal leads a fleet and a submarine fleet
	fire           bool        // a missile lands (chaptermissiles.go)
	boxes          []eventBox  // boxes it puts on the map (chaptergathering.go)
	flags          []eventFlag // flags it puts on cells (chapterhazard.go)
	spring         eventSpring
}

// The moments of map_events.json.
const (
	springOpen    = ""        // as the map opens
	springBattles = "battles" // after count battles against the map's fleets, as a wave (chapterwaves.go)
	springBattle  = "battle"  // after each battle won
	springDown    = "down"    // once every fleet of those expeditions is down
	springEach    = "each"    // each time a fleet of those expeditions goes down
	springStand   = "stand"   // when a fleet ends its move on the event's cell, once
	springCells   = "cells"   // once the fleet of each of those cells is down
	springBoss    = "boss"    // as the boss comes out
	springStory   = "story"   // when a fleet reads the story of that event
	springMoves   = "moves"   // every count moves of the player's, the first of the stage's such events whose status is on
	springMove    = "move"    // after the count-th move of the player's, once
	springSteps   = "steps"   // once the player's fleets have gone count cells
	springAfter   = "after"   // right after that event
	springStatus  = "status"  // its cell is blocked with those statuses on (0: none of the walls'), and only then
	springTurn    = "turn"    // after each battle won, the first of the stage's such events whose status is on
	springNever   = "never"   // not by the server
)

// eventSpring is when an event springs.
type eventSpring struct {
	when        string
	count       uint32
	expeditions []uint32    // down, each
	cells       [][2]uint32 // cells
	statuses    []uint32    // status
	story       uint32      // story
	after       uint32      // after
	tool        uint32      // tool (chaptergathering.go)
}

const mapEventsFile = "map_events.json"

// mapEventSprings is map_events.json by event, none in a region without it.
func mapEventSprings() (map[uint32]eventSpring, error) {
	raw, err := gamedata.ServerFile(mapEventsFile)
	if err != nil || raw == nil {
		return nil, err
	}
	var file struct {
		Springs []struct {
			When     string                 `json:"when"`
			Count    uint32                 `json:"count"`
			Events   []uint32               `json:"events"`
			Fleets   map[uint32][]uint32    `json:"fleets"`   // by event, the expeditions it waits for
			Cells    map[uint32][][2]uint32 `json:"cells"`    // by event, the cells of the fleets it waits for
			Statuses map[uint32][]uint32    `json:"statuses"` // by event, the statuses it blocks with
			Stories  map[uint32]uint32      `json:"stories"`  // by event, the story it waits for
			After    map[uint32]uint32      `json:"after"`    // by event, the one it follows
			At       map[uint32]uint32      `json:"at"`       // by event, the move it comes after
			Tools    map[uint32]uint32      `json:"tools"`    // by event, the Atelier's tool it asks for
		} `json:"springs"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	springs := map[uint32]eventSpring{}
	for _, row := range file.Springs {
		for _, id := range row.Events {
			springs[id] = eventSpring{when: row.When, count: row.Count}
		}
		for id, expeditions := range row.Fleets {
			springs[id] = eventSpring{when: row.When, expeditions: expeditions}
		}
		for id, cells := range row.Cells {
			springs[id] = eventSpring{when: row.When, cells: cells}
		}
		for id, statuses := range row.Statuses {
			springs[id] = eventSpring{when: row.When, statuses: statuses}
		}
		for id, tool := range row.Tools {
			springs[id] = eventSpring{when: row.When, tool: tool}
		}
		for id, move := range row.At {
			springs[id] = eventSpring{when: row.When, count: move}
		}
		for id, after := range row.After {
			springs[id] = eventSpring{when: row.When, after: after}
		}
		for id, story := range row.Stories {
			springs[id] = eventSpring{when: row.When, story: story}
		}
	}
	return springs, nil
}

// mapEvents are map_event_template's rows by id.
var mapEvents = sync.OnceValue(func() map[uint32]*stageEvent {
	var rows map[uint32]struct {
		Type       uint32          `json:"type"`
		Preinstall uint32          `json:"preinstall"`
		Address    json.RawMessage `json:"address"` // [row, column] or empty
		Effect     json.RawMessage `json:"effect"`  // [[name, arguments...], ...] or empty
	}
	if _, err := gamedata.Feature(gamedata.Load("map_event_template", &rows)); err != nil {
		logger.WithFields("Chapter").Warn("map_event_template: " + err.Error())
		return nil
	}
	springs, err := mapEventSprings()
	if err != nil {
		logger.WithFields("Chapter").Warn(mapEventsFile + ": " + err.Error())
	}
	events := make(map[uint32]*stageEvent, len(rows))
	for id, row := range rows {
		event := &stageEvent{id: id, kind: row.Type, flag: row.Preinstall, spring: springs[id]}
		var at []uint32
		if json.Unmarshal(row.Address, &at) == nil && len(at) == 2 {
			event.at, event.hasCell = [2]uint32{at[0], at[1]}, true
		}
		event.readEffects(row.Effect)
		events[id] = event
	}
	return events
})

// readEffects fills what the event does. An entry that isn't a list
// (World-Spanning Arclight's "random_buff", whose name the EN client's table
// lost) is left out: chapterssss.go does those.
func (event *stageEvent) readEffects(raw json.RawMessage) {
	var effects []json.RawMessage
	if json.Unmarshal(raw, &effects) != nil {
		return
	}
	for _, effect := range effects {
		var parts []json.RawMessage
		var name string
		if json.Unmarshal(effect, &parts) != nil || len(parts) == 0 || json.Unmarshal(parts[0], &name) != nil {
			continue
		}
		switch name {
		case "enemy":
			if len(parts) > 1 {
				event.fleets = append(event.fleets, readEventFleets(parts[1])...)
			}
		case "flag", "flag_if":
			var change statusChange
			if len(parts) == 3 && json.Unmarshal(parts[1], &change.from) == nil && json.Unmarshal(parts[2], &change.to) == nil {
				event.status = append(event.status, change)
			}
		case "flag_random":
			var draw statusDraw
			var options [][2]uint32
			if len(parts) == 3 && json.Unmarshal(parts[1], &draw.from) == nil && json.Unmarshal(parts[2], &options) == nil {
				for _, option := range options {
					draw.options = append(draw.options, weightedExpedition{id: option[0], weight: option[1]})
				}
				event.draws = append(event.draws, draw)
			}
		case "box":
			var boxes [][]json.RawMessage
			if len(parts) != 3 || json.Unmarshal(parts[2], &boxes) != nil {
				continue
			}
			for _, entry := range boxes {
				var box eventBox
				if len(entry) == 2 && json.Unmarshal(entry[0], &box.id) == nil && json.Unmarshal(entry[1], &box.at) == nil {
					event.boxes = append(event.boxes, box)
				}
			}
		case "fire":
			event.fire = true
		case "map_flag":
			// a rectangle, or one cell in the collaborations' (chaptermarked.go)
			args := make([]uint32, len(parts)-1)
			for i := range args {
				_ = json.Unmarshal(parts[i+1], &args[i])
			}
			switch len(args) {
			case 5:
				event.flags = append(event.flags, eventFlag{from: [2]uint32{args[0], args[1]}, to: [2]uint32{args[2], args[3]}, flag: args[4]})
			case 3:
				event.flags = append(event.flags, eventFlag{from: [2]uint32{args[0], args[1]}, to: [2]uint32{args[0], args[1]}, flag: args[2]})
			}
		case "jump", "jumpsub":
			var to [2]uint32
			if len(parts) == 3 && json.Unmarshal(parts[1], &to[0]) == nil && json.Unmarshal(parts[2], &to[1]) == nil {
				if name == "jump" {
					event.jump = &to
				} else {
					event.jumpSub = &to
				}
			}
		}
	}
}

// readEventFleets reads an "enemy" effect: [[expedition or expeditions, [row,
// column]], ...].
func readEventFleets(raw json.RawMessage) []eventFleet {
	var entries [][]json.RawMessage
	if json.Unmarshal(raw, &entries) != nil {
		return nil
	}
	var fleets []eventFleet
	for _, entry := range entries {
		var fleet eventFleet
		var single uint32
		if len(entry) != 2 || json.Unmarshal(entry[1], &fleet.at) != nil {
			continue
		}
		if json.Unmarshal(entry[0], &single) == nil {
			fleet.expeditions = []uint32{single}
		} else if json.Unmarshal(entry[0], &fleet.expeditions) != nil || len(fleet.expeditions) == 0 {
			continue
		}
		fleets = append(fleets, fleet)
	}
	return fleets
}

// stageEventIDs are map_event_list's events by stage, on a first clear and in
// Clearing Mode.
var stageEventIDs = sync.OnceValue(func() map[uint32][2][]uint32 {
	var rows map[uint32]struct {
		First    json.RawMessage `json:"event_list"`
		Clearing json.RawMessage `json:"event_list_loop"`
	}
	if _, err := gamedata.Feature(gamedata.Load("map_event_list", &rows)); err != nil {
		logger.WithFields("Chapter").Warn("map_event_list: " + err.Error())
		return nil
	}
	stages := make(map[uint32][2][]uint32, len(rows))
	for id, row := range rows {
		stages[id] = [2][]uint32{gamedata.IDs(row.First), gamedata.IDs(row.Clearing)}
	}
	return stages
})

// stageEvents are a stage's events in the mode it is played in.
func stageEvents(chapterID uint32, clearing bool) []*stageEvent {
	mode := 0
	if clearing {
		mode = 1
	}
	var events []*stageEvent
	for _, id := range stageEventIDs()[chapterID][mode] {
		if event := mapEvents()[id]; event != nil {
			events = append(events, event)
		}
	}
	return events
}

// sprung is whether an event that springs once did.
func (session *chapterSession) sprung(event *stageEvent) bool {
	_, ok := session.marker(markSprung | event.id)
	return ok
}

// openEvents puts the stage's events on the map that opens.
func (session *chapterSession) openEvents() {
	for _, event := range session.template.events {
		if event.hasCell {
			session.placeEventCell(event)
		}
	}
	for _, event := range session.template.events {
		if !event.hasCell && event.spring.when == springOpen && !session.sprung(event) {
			session.springEvent(event)
		}
	}
	session.setMarker(markEvents, 1)
	if session.template.hasMissiles() && len(session.aimedAt()) == 0 {
		session.aim()
	}
	session.springBossOut()
	session.turnWalls()
	session.newCells = nil // the client is told the whole map as it opens
}

// placeEventCell puts an event on its cell as the map opens with it.
func (session *chapterSession) placeEventCell(event *stageEvent) {
	if session.eventCell(event) != nil {
		return
	}
	if event.kind == eventPortal || event.kind == eventObstacle || event.kind == eventStory { // it is what its cell holds
		if cell := session.cell(event.at[0], event.at[1]); cell != nil && cell.GetItemType() == attachNone {
			setCell(cell, attachStory, event.id, event.flag)
			cell.ItemData = proto.Uint32(event.kind)
		}
		return
	}
	if event.kind != eventTrigger {
		return
	}
	session.info.CellList = append(session.info.CellList, &protobuf.CHAPTERCELLINFO_P13{
		Pos:      cellPos(event.at[0], event.at[1]),
		ItemType: proto.Uint32(attachStory),
		ItemId:   proto.Uint32(event.id),
		ItemFlag: proto.Uint32(event.flag),
		ItemData: proto.Uint32(event.kind),
	})
}

// eventCell is an event's entry of the cell list.
func (session *chapterSession) eventCell(event *stageEvent) *protobuf.CHAPTERCELLINFO_P13 {
	for _, cell := range session.info.GetCellList() {
		if cell.GetItemType() == attachStory && cell.GetItemId() == event.id {
			return cell
		}
	}
	return nil
}

// springEvent does what an event says: its fleets come out, its statuses
// change and its cell goes out, or shows up if it was hidden. What the client
// has to be told is kept in session.newCells; statusNews tells the statuses.
func (session *chapterSession) springEvent(event *stageEvent) {
	session.setMarker(markSprung|event.id, 1)
	for _, fleet := range event.fleets {
		session.placeEventFleet(fleet)
	}
	if event.fire {
		session.fireMissile()
	}
	for _, rule := range event.flags {
		session.flagCells(rule)
	}
	for _, box := range event.boxes {
		if cell := session.nearestFree(box.at); cell != nil {
			setCell(cell, attachBox, box.id, cellFlagActive)
			session.newCells = append(session.newCells, cell)
		}
	}
	for _, draw := range event.draws {
		if pick := weightedPick(rand.Uint32N, draw.options, func(option weightedExpedition) uint32 { return option.weight }); pick >= 0 {
			session.changeStatus(statusChange{from: draw.from, to: draw.options[pick].id})
		}
	}
	for _, change := range event.status {
		session.changeStatus(change)
	}
	if cell := session.eventCell(event); cell != nil && event.hasCell {
		if cell.GetItemFlag() == cellFlagTriggerActive {
			session.turnEventCell(cell, cellFlagTriggerDisabled)
		} else {
			session.turnEventCell(cell, cellFlagTriggerActive)
		}
	}
	for _, next := range session.template.events {
		if next.spring.when == springAfter && next.spring.after == event.id {
			session.springEvent(next)
		}
	}
}

// turnEventCell gives an event's cell another flag.
func (session *chapterSession) turnEventCell(cell *protobuf.CHAPTERCELLINFO_P13, flag uint32) {
	if cell.GetItemFlag() == flag {
		return
	}
	cell.ItemFlag = proto.Uint32(flag)
	session.newCells = append(session.newCells, cell)
}

// springBossOut springs the events that wait for the boss, once it is on the
// map.
func (session *chapterSession) springBossOut() {
	out := slices.ContainsFunc(session.info.GetCellList(), func(cell *protobuf.CHAPTERCELLINFO_P13) bool { return cell.GetItemType() == attachBoss })
	for _, event := range session.template.events {
		if out && event.spring.when == springBoss && !session.sprung(event) {
			session.springEvent(event)
		}
	}
	if out {
		session.openSite() // chaptergathering.go
	}
}

// turnWalls blocks and clears the walls that follow the sortie's status.
func (session *chapterSession) turnWalls() {
	now := uint32(0)
	for _, event := range session.template.events {
		for _, status := range event.spring.statuses {
			if status != 0 && slices.Contains(session.info.GetExtraFlagList(), status) {
				now = status
			}
		}
	}
	for _, event := range session.template.events {
		if cell := session.eventCell(event); cell != nil && event.spring.when == springStatus {
			flag := uint32(cellFlagTriggerDisabled)
			if slices.Contains(event.spring.statuses, now) {
				flag = cellFlagTriggerActive
			}
			session.turnEventCell(cell, flag)
		}
	}
}

// endMove does the events of the cell a move of the player's ended on: a
// portal and the one that springs there.
func (session *chapterSession) endMove(group *protobuf.GROUPINCHAPTER_P13) {
	session.jumpPortal(group)
	session.standOnEvent(group)
}

// springAfterMove springs the event due after a move of the player's: one
// every count moves, the first whose status is on, or that gives the first
// one.
func (session *chapterSession) springAfterMove() {
	moves := session.friendlyMoves()
	for _, event := range session.template.events {
		if !session.sprung(event) && (event.spring.when == springSteps && session.info.GetMoveStepCount() >= event.spring.count ||
			event.spring.when == springMove && moves >= event.spring.count) {
			session.springEvent(event)
		}
	}
	for _, event := range session.template.events {
		if event.spring.when != springMoves || moves == 0 || moves%max(event.spring.count, 1) != 0 {
			continue
		}
		if session.statusOn(event) {
			session.springEvent(event)
			break
		}
	}
	session.turnWalls()
}

// statusOn is whether an event that changes the status has the one it changes
// from: it's its turn.
func (session *chapterSession) statusOn(event *stageEvent) bool {
	return slices.ContainsFunc(event.status, func(change statusChange) bool {
		return change.from == 0 && !session.sprung(event) || change.from != 0 && slices.Contains(session.info.GetExtraFlagList(), change.from)
	})
}

// blocked is whether an obstacle keeps (row, column), a fleet that can't be
// attacked, or a mine or the transport of a Grand Capture (chaptercapture.go).
func (session *chapterSession) blocked(row, column uint32) bool {
	cell := session.cell(row, column)
	if session.mined(row, column) || session.transportOn(row, column) || untouchable(session.champion(row, column)) {
		return true
	}
	return cell != nil && cell.GetItemType() == attachStory && cell.GetItemData() == eventObstacle && cell.GetItemFlag() == cellFlagTriggerActive
}

// unread is whether (row, column) has a story a fleet hasn't read: it stops
// there and doesn't go through [client: considerAsObstacle].
func (session *chapterSession) unread(row, column uint32) bool {
	cell := session.cell(row, column)
	return cell != nil && cell.GetItemType() == attachStory && cell.GetItemFlag() == cellFlagActive
}

// readStory is OpStory: the fleet read the story of its cell, which opens the
// way it closed.
func (session *chapterSession) readStory(groupID uint32) *protobuf.SC_13104 {
	group := session.group(groupID)
	if group == nil || !session.unread(group.GetPos().GetRow(), group.GetPos().GetColumn()) {
		return opReply(errRefused)
	}
	cell := session.standingCell(group)
	cell.ItemFlag = proto.Uint32(cellFlagDisabled)
	for _, event := range session.template.events {
		if event.spring.when == springStory && event.spring.story == cell.GetItemId() && !session.sprung(event) {
			session.springEvent(event)
		}
	}
	return opReply(nil)
}

// placeEventFleet puts an event's fleet on its cell. Inferred: with a fleet
// or an enemy on it, it comes out on the nearest free one.
func (session *chapterSession) placeEventFleet(fleet eventFleet) {
	if cell := session.nearestFree(fleet.at); cell != nil {
		if cell := session.putFleet(cell, fleet.expeditions[rand.IntN(len(fleet.expeditions))]); cell != nil {
			session.newCells = append(session.newCells, cell)
		}
	}
}

// changeStatus gives the sortie the status to in place of from: when it has
// from, or in any case with from 0.
func (session *chapterSession) changeStatus(change statusChange) {
	if change.from != 0 {
		at := slices.Index(session.info.GetExtraFlagList(), change.from)
		if at < 0 {
			return
		}
		session.info.ExtraFlagList = slices.Delete(session.info.ExtraFlagList, at, at+1)
	}
	if change.to != 0 && !slices.Contains(session.info.GetExtraFlagList(), change.to) {
		session.info.ExtraFlagList = append(session.info.ExtraFlagList, change.to)
	}
}

// springAfterBattle springs the events that wait for battles or for fleets to
// go down, as SC_13105 answers a battle.
func (session *chapterSession) springAfterBattle() {
	for _, event := range session.template.events {
		switch event.spring.when {
		case springBattle:
			session.springUpTo(event, session.info.GetKillCount())
		case springEach:
			_, down := session.fleetsOf(event.spring.expeditions)
			session.springUpTo(event, uint32(down))
		case springBattles:
			if !session.sprung(event) && session.mapFleetBattles() >= event.spring.count {
				session.springEvent(event)
			}
		case springDown:
			if standing, down := session.fleetsOf(event.spring.expeditions); !session.sprung(event) && standing == 0 && down > 0 {
				session.springEvent(event)
			}
		case springCells:
			if !session.sprung(event) && session.cellsBeaten(event.spring.cells) {
				session.springEvent(event)
			}
		}
	}
	if at := slices.IndexFunc(session.template.events, func(event *stageEvent) bool { return event.spring.when == springTurn && session.statusOn(event) }); at >= 0 {
		session.springEvent(session.template.events[at])
	}
	session.springClues() // a puzzle's box that comes after some battles (puzzleclues.go)
	session.springBossOut()
	session.turnWalls()
}

// cellsBeaten is whether a fleet went down on each of those cells and none
// stands.
func (session *chapterSession) cellsBeaten(cells [][2]uint32) bool {
	return !slices.ContainsFunc(cells, func(at [2]uint32) bool {
		cell := session.cell(at[0], at[1])
		return session.champion(at[0], at[1]) != nil || !isEnemyAttach(cell.GetItemType()) || cell.GetItemFlag() != cellFlagDisabled
	})
}

// springUpTo springs an event the times it lacks to have sprung n.
func (session *chapterSession) springUpTo(event *stageEvent, n uint32) {
	for done, _ := session.marker(markSprung | event.id); done < n; done++ {
		session.springEvent(event)
		session.setMarker(markSprung|event.id, done+1)
	}
}

// fleetsOf are how many fleets of those expeditions stand on the map and how
// many are down.
func (session *chapterSession) fleetsOf(expeditions []uint32) (standing, down int) {
	for _, cell := range session.fleetsOnMap() {
		switch {
		case !isEnemyAttach(cell.GetItemType()) || !slices.Contains(expeditions, cell.GetItemId()):
		case cell.GetItemFlag() == cellFlagDisabled:
			down++
		default:
			standing++
		}
	}
	return standing, down
}

// eventFleetsLeft is whether a fleet of the events stands or is still to
// come.
func (session *chapterSession) eventFleetsLeft() bool {
	for _, event := range session.template.events {
		for _, fleet := range event.fleets {
			if standing, _ := session.fleetsOf(fleet.expeditions); standing > 0 {
				return true
			}
		}
		if len(event.fleets) > 0 && event.spring.when == springBattles && !session.sprung(event) {
			return true
		}
	}
	return false
}

// isEnemyAttach is whether a cell of that type holds an enemy fleet, standing
// or down (ChapterConst.IsEnemyAttach).
func isEnemyAttach(kind uint32) bool {
	switch kind {
	case attachEnemy, attachBoss, attachElite, attachAmbush, attachChampion:
		return true
	}
	return false
}

// standOnEvent springs the event a fleet ends its move on. The client shows
// its gametip as the cell goes out ("Lighthouse controlled"...).
func (session *chapterSession) standOnEvent(group *protobuf.GROUPINCHAPTER_P13) {
	for _, event := range session.template.events {
		if event.spring.when != springStand || event.at != [2]uint32{group.GetPos().GetRow(), group.GetPos().GetColumn()} {
			continue
		}
		cell := session.eventCell(event)
		if cell == nil || cell.GetItemFlag() != cellFlagTriggerActive {
			continue
		}
		session.springEvent(event)
	}
}

// opPreClear is ChapterConst.OpPreClear: the fleet stands on a decoy.
const opPreClear = 30

// clearDecoy takes off the map the decoy a fleet stands on: an enemy whose
// expedition has no stage to fight (dungeon_id 0), the "phantoms" of Rondo at
// Rainbow's End [W JP: 幻像; W EN: "These will disappear into smoke when
// engaged"]. The client clears the cell itself and counts no battle [client:
// view/level/levelstageview.lua; model/vo/chapterleveldata.lua
// CleanCurrentEnemy].
func (session *chapterSession) clearDecoy(groupID uint32) *protobuf.SC_13104 {
	group := session.group(groupID)
	if group == nil {
		return opReply(errRefused)
	}
	cell := session.standingCell(group)
	if !isEnemyCell(cell) || !isDecoy(cell.GetItemId()) {
		return opReply(errRefused)
	}
	setCell(cell, attachNone, 0, cellFlagActive)
	return opReply(nil)
}

// isDecoy is whether an expedition has no battle.
func isDecoy(id uint32) bool {
	expedition, ok := expeditionTemplates[id]
	return ok && expedition.DungeonID == 0
}

// advance brings what the battles won so far bring to the map: the wave due,
// the fleets a fallen boss leaves (chapterbosses.go), the boss and the
// events. They are the cells that changed.
func (session *chapterSession) advance() []*protobuf.CHAPTERCELLINFO_P13 {
	cells := session.spawnWave()
	cells = append(cells, session.followingBoss()...)
	if boss := session.spawnBoss(); boss != nil {
		cells = append(cells, boss)
	}
	session.springAfterBattle()
	cells = append(cells, session.newCells...)
	session.newCells = nil
	return cloneCells(cells)
}

// cloneCells are the cells as they are now, each once.
func cloneCells(cells []*protobuf.CHAPTERCELLINFO_P13) []*protobuf.CHAPTERCELLINFO_P13 {
	var list []*protobuf.CHAPTERCELLINFO_P13
	for i, cell := range cells {
		if slices.Index(cells, cell) == i {
			list = append(list, proto.CloneOf(cell))
		}
	}
	return list
}

// portal is the portal on (row, column), nil if there is none.
func (session *chapterSession) portal(row, column uint32) *stageEvent {
	for _, event := range session.template.events {
		if event.kind == eventPortal && event.hasCell && event.at == [2]uint32{row, column} && session.eventCell(event) != nil {
			return event
		}
	}
	return nil
}

// jumpPortal takes a fleet that ended its move on a portal to the other side.
func (session *chapterSession) jumpPortal(group *protobuf.GROUPINCHAPTER_P13) {
	event := session.portal(group.GetPos().GetRow(), group.GetPos().GetColumn())
	if event == nil || event.jump == nil || session.occupied(event.jump[0], event.jump[1]) {
		return
	}
	group.Pos = cellPos(event.jump[0], event.jump[1])
}

// takeNewCells are the cells the events changed since the last call, for the
// client's map_update.
func (session *chapterSession) takeNewCells() []*protobuf.CHAPTERCELLINFO_P13 {
	list := cloneCells(session.newCells)
	session.newCells = nil
	return list
}

// statusNews are the statuses the sortie got and lost since the client was
// told (as it was loaded, or since the last call), as add_flag_list and
// del_flag_list carry them.
func (session *chapterSession) statusNews() (added, removed []uint32) {
	now := session.info.GetExtraFlagList()
	for _, status := range now {
		if !slices.Contains(session.toldStatus, status) {
			added = append(added, status)
		}
	}
	for _, status := range session.toldStatus {
		if !slices.Contains(now, status) {
			removed = append(removed, status)
		}
	}
	session.toldStatus = slices.Clone(now)
	return added, removed
}

// mendEvents gives its events to a sortie saved without them. The fleets of
// before stand on the events' cells: an event whose cells had one doesn't
// spring again.
func (session *chapterSession) mendEvents() {
	if _, ok := session.marker(markEvents); ok || len(session.template.events) == 0 {
		return
	}
	for _, event := range session.template.events {
		if slices.ContainsFunc(event.fleets, func(fleet eventFleet) bool {
			cell := session.cell(fleet.at[0], fleet.at[1])
			return cell != nil && isEnemyAttach(cell.GetItemType())
		}) {
			event.markOnly(session)
		}
	}
	session.openEvents()
	session.springAfterBattle()
	session.newCells = nil
	session.mended = true
}

// markOnly notes the event as sprung and gives its statuses, without its
// fleets.
func (event *stageEvent) markOnly(session *chapterSession) {
	session.setMarker(markSprung|event.id, 1)
	for _, change := range event.status {
		session.changeStatus(change)
	}
}
