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
	// what the effects of a buff give that are only a number: neEffGainBuff
	// with one that child2_benefit_list lacks
	Gains map[uint32]neGives `json:"gains"`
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
}

// neGives are the drops {type, id, number} something gives: one of several
// lists of them, at random, each as likely.
type neGives [][][3]int64

// pick draws one of the lists.
func (gives neGives) pick() []neDrop {
	if len(gives) == 0 {
		return nil
	}
	var drops []neDrop
	for _, drop := range gives[rand.IntN(len(gives))] {
		drops = append(drops, neDrop{uint32(drop[0]), uint32(drop[1]), drop[2]})
	}
	return drops
}

var (
	neOutcomes   map[uint32]neGives // drop node -> what it gives
	neGains      map[uint32]neGives // number an effect names -> what it gives
	neGainRows   map[uint32]bool    // the hidden buffs among the outcomes: their amounts are gains, with their bonuses
	neSchedule   map[uint32]neTurn  // event -> its round, 0 for never
	neEventPlace map[uint32]string  // event -> its position on the map
	neTalks      map[uint32]neDrop  // drop node of a talk with a shipgirl -> its personality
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
			if onMap[event] && row.Outcome > 0 && int(row.Outcome) <= len(nodes[event]) {
				neOutcomes[nodes[event][row.Outcome-1]] = row.Gives
			}
		}
	}
	maps.Copy(neGains, config.Gains)
	for _, gives := range neOutcomes {
		for _, drops := range gives {
			for _, drop := range drops {
				if buff := uint32(drop[1]); drop[0] == neDropBuff && neBuffs[buff].Show == 0 {
					neGainRows[buff] = true
				}
			}
		}
	}
	scenes := map[uint32]bool{}
	for _, row := range config.Schedule {
		neSchedule[row.Event] = row.neTurn
		for _, scene := range gamedata.IDs(neEvents[row.Event].Performance) {
			scenes[scene] = true
		}
	}
	// the copies other phases have of a scheduled event's scene: no ending
	// takes what they give
	for event := range onMap {
		if _, ok := neSchedule[event]; !ok && slices.ContainsFunc(gamedata.IDs(neEvents[event].Performance), func(scene uint32) bool { return scenes[scene] }) {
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

// neEventPhase is the phase of the game an event is for, 0 for any. Oceana's
// are numbered by it: 41xx to 44xx are the same scenes with prizes and
// requirements for each of the four stretches of rounds between assessments
// (its Fitness Room asks for 50, 240, 600 and 1600).
func neEventPhase(event uint32) uint32 {
	if event/1000 == 4 {
		return event / 100 % 10
	}
	return 0
}

// phase is which of the game's assessments comes next, from 1.
func (state *neState) phase() uint32 {
	phase := uint32(1)
	for round, id := range neRoundIDs(state.ID, state.Difficulty) {
		if round < state.Round && neRounds[id].Target != 0 {
			phase++
		}
	}
	return phase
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
			if turn.Round == state.Round && (turn.After == 0 || state.EventCount[turn.After] > 0) {
				events = append(events, id)
			}
			continue
		}
		if own := neEventPhase(id); own == 0 || own == phase {
			weights[id] = max(event.Weight, 1)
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
	for range neMapEvents {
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
// 艦船交流 (medium)]: it is the second drop node of every scene.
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
			for i, node := range neDropNodes(neShips[level].Node) {
				if i != 1 {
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
// her rounds last.
func (state *neState) roundShips() []uint32 {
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
