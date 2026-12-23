package game

import (
	"maps"
	"math/rand/v2"
	"slices"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// What Project Identity's random events and shipgirls give. Every ending of
// an event's scenes is a child2_node drop node, whose prize no table names,
// but the client's own child2_benefit_list is numbered by them: the n-th drop
// node of event E gives the buff E*10+n. Most are hidden ones ("not shown to
// the player") that only give attributes, resources or personality when
// obtained (neTrigObtain); the others are the statuses the game lists. What
// that numbering leaves out is in new_educate_outcomes.json.

const neOutcomesFile = "new_educate_outcomes.json"

// neOutcomesConfig is new_educate_outcomes.json.
type neOutcomesConfig struct {
	// the outcomes (counted from 1) and what each gives
	Outcomes []struct {
		Events  []uint32 `json:"events"`
		Outcome uint32   `json:"outcome"`
		Gives   neGives  `json:"gives"`
	} `json:"outcomes"`
	// what the endings of Explorer's events give in the first phase, in order;
	// the later phases' grow from it
	Growing []struct {
		Event uint32    `json:"event"`
		Gives []neGives `json:"gives"`
	} `json:"growing"`
	// what an assessment gives by its rank, from the lowest
	Assessments []struct {
		Targets []uint32  `json:"targets"`
		Ranks   []neGives `json:"ranks"`
	} `json:"assessments"`
	// what the effects of a buff give that are only a number: neEffGainBuff
	// with one that child2_benefit_list lacks
	Gains map[uint32]neGives `json:"gains"`
	// and the ones that give the next of these buffs, which stack
	Stacks map[uint32][]uint32 `json:"stacks"`
	// the buffs that turn into another when they end
	Ends map[uint32]uint32 `json:"ends"`
	// the events shown on a set round, some only after another one
	Schedule []struct {
		Event uint32 `json:"event"`
		neTurn
	} `json:"schedule"`
}

// neTurn is when a scheduled event is on the map.
type neTurn struct {
	Round uint32 `json:"round"`
	After uint32 `json:"after"` // the event to have played before, 0 none
	First bool   `json:"first"` // and to its first ending
}

// neGives are the drops {type, id, number} something gives: one of several
// lists of them, at random, each as likely. With a fourth number, the amount is
// drawn between the third and it.
type neGives [][][4]int64

// pick draws one of the lists.
func (gives neGives) pick() []neDrop {
	if len(gives) == 0 {
		return nil
	}
	var drops []neDrop
	for _, drop := range gives[rand.IntN(len(gives))] {
		number := drop[2]
		if drop[3] != 0 && drop[3] > number {
			number += rand.Int64N(drop[3] - number + 1)
		}
		drops = append(drops, neDrop{uint32(drop[0]), uint32(drop[1]), number})
	}
	return drops
}

var (
	neOutcomes   map[uint32]neGives  // drop node -> what it gives
	neGains      map[uint32]neGives  // number an effect names -> what it gives
	neStacks     map[uint32][]uint32 // number an effect names -> the buffs it gives one after another
	neEnds       map[uint32]uint32   // buff -> the one it turns into when it ends
	neWatchers   map[uint32]bool     // characters with benefits that act on a change
	neSinceHeld  map[uint32]bool     // buffs that measure since they are held
	neGainRows   map[uint32]bool     // the hidden buffs among the outcomes: their amounts are gains, with their bonuses
	neSchedule   map[uint32]neTurn   // event -> its round, 0 for never
	neFirstEnds  map[uint32]uint32   // drop node of a scheduled event's first ending -> the event
	neEventPlace map[uint32]string   // event -> its position on the map
	neTalks      map[uint32]neDrop   // drop node of a talk with a shipgirl -> its personality
)

// loadNewEducateOutcomes reads what the events give, once their tables are
// loaded. A region whose data has no new_educate_outcomes.json keeps to the
// numbering.
func loadNewEducateOutcomes() {
	neOutcomes, neGains, neSchedule = map[uint32]neGives{}, map[uint32]neGives{}, map[uint32]neTurn{}
	nodes := map[uint32][]uint32{} // event -> its own drop nodes: some events play another one's scenes
	for id, node := range neNodes {
		if node.Type == neNodeDrop {
			nodes[id/1000] = append(nodes[id/1000], id)
		}
	}
	neEventPlace, neTalks, neGainRows = map[uint32]string{}, map[uint32]neDrop{}, map[uint32]bool{}
	neFirstEnds, neStacks, neEnds = map[uint32]uint32{}, map[uint32][]uint32{}, map[uint32]uint32{}
	loadNewEducateCards()
	for char := range neChars {
		maps.Copy(neTalks, shipTalks(char))
	}
	for _, site := range neSites {
		if site.Type == neSiteEvent {
			neEventPlace[site.Param] = string(site.Position)
		}
	}
	onMap := map[uint32]bool{}
	for _, events := range neCharEvents {
		for _, event := range events {
			onMap[event] = true
			slices.Sort(nodes[event])
			for i, node := range nodes[event] {
				buff := event*10 + uint32(i) + 1
				if i < 9 && len(neBuffs[buff].content) > 0 { // an empty one says "should not be here"
					neOutcomes[node] = neGives{{{neDropBuff, int64(buff), 1}}}
				}
			}
		}
	}
	var config neOutcomesConfig
	raw, err := gamedata.ServerFile(neOutcomesFile)
	if err == nil && raw != nil {
		err = gamedata.DecodeStrict(raw, &config)
	}
	if err != nil {
		logger.WithFields("NewEducate").Warn(neOutcomesFile + ": " + err.Error())
		return
	}
	for _, row := range config.Outcomes {
		for _, event := range row.Events {
			if ends := neDropNodes(neEvents[event].Node); onMap[event] && row.Outcome > 0 && int(row.Outcome) <= len(ends) {
				neOutcomes[ends[row.Outcome-1]] = row.Gives
			}
		}
	}
	for _, row := range config.Growing {
		gives := row.Gives
		for event := row.Event; onMap[event]; event += 10000 { // the same scenes, a phase later
			for i, node := range neDropNodes(neEvents[event].Node) {
				// Attractions plays the first phase's scenes in the later ones too
				if _, shared := neOutcomes[node]; !shared && i < len(gives) && len(gives[i]) > 0 {
					neOutcomes[node] = gives[i]
				}
			}
			later := make([]neGives, len(gives))
			for i := range gives {
				later[i] = gives[i].grown()
			}
			gives = later
		}
	}
	for _, row := range config.Assessments {
		for _, target := range row.Targets {
			for rank, node := range neTargets[target].Nodes {
				for _, drop := range neDropNodes(node) {
					if rank < len(row.Ranks) && len(row.Ranks[rank]) > 0 {
						neOutcomes[drop] = row.Ranks[rank]
					}
				}
			}
		}
	}
	maps.Copy(neGains, config.Gains)
	maps.Copy(neStacks, config.Stacks)
	maps.Copy(neEnds, config.Ends)
	for _, gives := range neOutcomes {
		for _, drops := range gives {
			for _, drop := range drops {
				if buff := uint32(drop[1]); drop[0] == neDropBuff && neBuffs[buff].Show == 0 {
					neGainRows[buff] = true
				}
			}
		}
	}
	series := map[uint32]bool{}
	for _, row := range config.Schedule {
		neSchedule[row.Event] = row.neTurn
		if ends := neDropNodes(neEvents[row.Event].Node); len(ends) > 0 {
			neFirstEnds[ends[0]] = row.Event
		}
		series[neEventScene(row.Event)] = true
	}
	// the copies other phases have of a scheduled event are never on the map
	for event := range onMap {
		if _, ok := neSchedule[event]; !ok && series[neEventScene(event)] {
			neSchedule[event] = neTurn{}
		}
	}
}

// neOutcome is what a chain's drop node gives by itself, on top of what
// started the chain.
func neOutcome(node uint32) []neDrop {
	if talk, ok := neTalks[node]; ok {
		return []neDrop{talk}
	}
	return neOutcomes[node].pick()
}

// seriesGoesOn tells whether the event before a scheduled one was played, and
// to the ending the series goes on from.
func (state *neState) seriesGoesOn(turn neTurn) bool {
	if turn.First {
		return slices.Contains(state.Series, turn.After)
	}
	return turn.After == 0 || state.EventCount[turn.After] > 0
}

// neEventScene is an event without its phase, the same in all of them.
func neEventScene(event uint32) uint32 {
	if event/1000 == 4 {
		return event % 100
	}
	return event % 10000
}

// nePhases are the rounds where each character's events change phase: Oceana's
// after each assessment, Explorer's on rounds 10 and 15 [wiki JP: TB育成
// (スカベンジャー) § イベント (medium)].
var nePhases = map[uint32][]uint32{1: {6, 11, 16}, 2: {10, 15}}

// neEventPhase is the phase of the game an event is for, 0 for none: both
// characters' are numbered by it. 41xx to 44xx are Oceana's same scenes with
// prizes and requirements for each phase (her Fitness Room asks for 50, 240,
// 600 and 1600), and 320xxxx to 322xxxx Explorer's, with costs that grow. What
// is left out are drop tests.
func neEventPhase(event uint32) uint32 {
	switch {
	case event/1000 == 4:
		return event / 100 % 10
	case event/100000 == 32:
		return event/10000%10 + 1
	}
	return 0
}

// phase is the phase of the game the round is in, from 1.
func (state *neState) phase() uint32 {
	phase := uint32(1)
	for _, round := range nePhases[state.ID] {
		if state.Round >= round {
			phase++
		}
	}
	return phase
}

// grown is what something gives in the next phase: a quarter more of each
// attribute and resource gained and half as much again of each one lost, rounded
// up each time (5, 7 and 9 Mood; 20, 25 and 32 of an attribute; 10 lost, then
// 15). Measured in a recording of the official game, where no other scale
// explains the totals of the three phases; the costs of the same choices, in the
// client's tables, grow as the losses do (30 Funds, 45 and 68).
func (gives neGives) grown() neGives {
	var grown neGives
	for _, drops := range gives {
		list := make([][4]int64, 0, len(drops))
		for _, drop := range drops {
			if drop[0] == neDropAttr || drop[0] == neDropRes {
				for i, number := range drop[2:] {
					if number < 0 {
						drop[2+i] = -(-number*3 + 1) / 2
					} else {
						drop[2+i] = (number*5 + 3) / 4
					}
				}
			}
			list = append(list, drop)
		}
		grown = append(grown, list)
	}
	return grown
}

// roundEvents are the random events of the round's map: the one scheduled for
// it, and some drawn by child2_site_event_group weight among the phase's whose
// condition holds, one per place.
func (state *neState) roundEvents() []uint32 {
	var events []uint32
	weights := map[uint32]int64{}
	phase := state.phase()
	for _, id := range neCharEvents[state.ID] {
		event := neEvents[id]
		if !state.match(event.Condition, nil) {
			continue
		}
		if turn, ok := neSchedule[id]; ok {
			if turn.Round == state.Round && state.seriesGoesOn(turn) {
				events = append(events, id)
			}
			continue
		}
		if neEventPhase(id) == phase {
			weights[id] = max(event.Weight, 1)
		}
	}
	for id, weight := range state.addedEvents() {
		if _, scheduled := neSchedule[id]; !scheduled && slices.Contains(neCharEvents[state.ID], id) {
			weights[id] += weight
		}
	}
	free := func(taken uint32) {
		for id := range weights {
			if id == taken || neEventPlace[id] != "" && neEventPlace[id] == neEventPlace[taken] {
				delete(weights, id)
			}
		}
	}
	for _, id := range events {
		free(id)
	}
	for range neMapEvents[state.ID] { // motor
		for _, id := range nePick(weights, 1) {
			events = append(events, id)
			free(id)
		}
	}
	slices.Sort(events)
	return events
}

// neShipBuffs is where each character's shipgirl buffs start in
// child2_benefit_list: three each, in the shipgirls' order, one a visit.
var neShipBuffs = map[uint32]uint32{1: 3001, 2: 3240001}

// shipVisit is what a visit to a shipgirl of a character's map gives, talking to
// her or not: the first two, 30 and 50 of what she raises, and the third her
// blessing, for good. The first two are given as the amounts they are: the
// client would list Explorer's as statuses, though their own text says they
// aren't shown. child2_site_character's drop_display is the same placeholder
// for all of them.
func (ne *neGame) shipVisit(id uint32) []neDrop {
	group := neShips[id].Group
	first := neShipBuffs[ne.ID]
	order, visit := slices.Index(neCharShips[ne.ID], group), slices.Index(neShipGroups[group], id)
	if first == 0 || order < 0 || visit < 0 || visit > 2 {
		return nil
	}
	buff := first + 3*uint32(order) + uint32(visit)
	if _, ok := neBuffs[buff]; !ok {
		return nil
	}
	if visit == 2 {
		return []neDrop{{neDropBuff, buff, 1}}
	}
	return ne.obtained(buff)
}

// shipTalks is what talking to a shipgirl gives on top: 5 of the personality of
// her side [wiki EN: Project Identity: Oceana § Shipgirls; wiki CN: the
// Explorer page (medium)], by the drop node that ends the talk. The other
// choice, to leave her be, gives only her part of the visit [wiki JP: TB育成,
// 艦船交流 (medium)]. The options come in pairs, one of each, two pairs on a first
// visit (by what the game has done before).
func shipTalks(char uint32) map[uint32]neDrop {
	var personality uint32
	for id, attr := range neAttrs {
		if attr.Character == char && attr.Type == neAttrPersonality {
			personality = id
		}
	}
	talks := map[uint32]neDrop{}
	for _, group := range neCharShips[char] {
		delta := int64(neMindPersonality)
		if neShipBg[group] == "blue" { // mild or shy, the low side of the scale
			delta = -delta
		}
		for _, level := range neShipGroups[group] {
			for i, option := range neNextNodes(neNodes[neShips[level].Node]) {
				if i%2 != 0 { // the options come in pairs, to talk to her and not to
					continue
				}
				for _, node := range neDropNodes(option) {
					talks[node] = neDrop{neDropAttr, personality, delta}
				}
			}
		}
	}
	return talks
}

// neDropNodes are the drop nodes a chain can reach, in order.
func neDropNodes(first uint32) []uint32 {
	var drops []uint32
	seen := map[uint32]bool{0: true}
	for queue := []uint32{first}; len(queue) > 0; queue = queue[1:] {
		id := queue[0]
		node, ok := neNodes[id]
		if seen[id] || !ok {
			continue
		}
		seen[id] = true
		if node.Type == neNodeDrop {
			drops = append(drops, id)
		}
		queue = append(queue, neNextNodes(node)...)
	}
	slices.Sort(drops)
	return drops
}

// neShipStay is how many rounds a shipgirl stays on the map [wiki JP: TB育成,
// 艦船交流: "up to 5 turns", one of each personality at random (medium)].
const neShipStay = 5

// roundShips are the shipgirls of the round's map: one of each side (site
// display bg), drawn among those not yet at their last level, who stays while
// her rounds last. They come from round 6 on to both characters, as in a
// recording of the official game and in the wiki JP: the round child2_data's
// unlock has for them (char_event, 10 for Oceana) is only the tutorial's.
func (state *neState) roundShips() []uint32 {
	if state.Round <= neShipStay {
		return nil
	}
	stay := (state.Round-1)/neShipStay + 1
	bySide := map[string][]uint32{}
	for _, group := range neCharShips[state.ID] {
		if neShips[state.shipLevel(group)].Node != 0 { // not at her last level
			bySide[neShipBg[group]] = append(bySide[neShipBg[group]], group)
		}
	}
	if state.ShipsStay != stay {
		state.ShipsStay, state.Ships = stay, nil
		for _, side := range []string{"blue", "red"} {
			if groups := bySide[side]; len(groups) > 0 {
				state.Ships = append(state.Ships, groups[rand.IntN(len(groups))])
			}
		}
	}
	var ships []uint32
	for _, group := range state.Ships {
		if slices.Contains(bySide[neShipBg[group]], group) {
			ships = append(ships, state.shipLevel(group))
		}
	}
	return ships
}

// shipLevel is a shipgirl's current level (child2_site_character id).
func (state *neState) shipLevel(group uint32) uint32 {
	if level := state.ShipLevels[group]; level != 0 {
		return level
	}
	return neShipGroups[group][0]
}

// owedBlessings are the blessings of the shipgirls already visited three times
// that the game doesn't have: their visits gave a placeholder, or their last
// scene was left before its end, and they aren't on the map again.
func (ne *neGame) owedBlessings() []neDrop {
	if ne.Node != 0 {
		return nil // the scene under way may be the one that gives it
	}
	var owed []neDrop
	for _, group := range neCharShips[ne.ID] {
		levels := neShipGroups[group]
		if len(levels) < 2 || ne.ShipLevels[group] != levels[len(levels)-1] {
			continue
		}
		for _, drop := range ne.shipVisit(levels[len(levels)-2]) { // the last one with a scene
			if ne.buff(drop.ID) == nil {
				owed = append(owed, drop)
			}
		}
	}
	return owed
}
