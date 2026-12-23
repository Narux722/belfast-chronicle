package game

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"slices"
)

// What Explorer's cards, readings and talents need besides neweducaterules.go.
// child2_condition says when a benefit acts and how many times over, and for
// her it measures what changes: how much of something came in or went out, on
// this change, this round or since the card is held, visits to the map, and
// rounds held. Read from the tables, row by row against the text of its card
// (child2_benefit_list desc).

// neMoved is how much came in and how much went out of something.
type neMoved [2]int64

// neChange is an attribute or a resource that moved, with what had moved the
// same way before it, in its round and in the whole game.
type neChange struct {
	Type  uint32 `json:"type"`
	ID    uint32 `json:"id"`
	Delta int64  `json:"delta"`
	Round int64  `json:"round"`
	Game  int64  `json:"game"`
}

// neMovedKey is where an attribute's or a resource's changes are kept.
func neMovedKey(kind, id uint32) uint32 { return kind*10000 + id }

// moved keeps a change, for the characters with benefits that act on them.
func (state *neState) moved(kind, id uint32, delta int64) {
	if delta == 0 || !neWatchers[state.ID] {
		return
	}
	way, size := 0, delta
	if delta < 0 {
		way, size = 1, -delta
	}
	if state.RoundMoved == nil {
		state.RoundMoved = map[uint32]neMoved{}
	}
	if state.GameMoved == nil {
		state.GameMoved = map[uint32]neMoved{}
	}
	key := neMovedKey(kind, id)
	round, game := state.RoundMoved[key], state.GameMoved[key]
	state.Changes = append(state.Changes, neChange{kind, id, delta, round[way], game[way]})
	round[way] += size
	game[way] += size
	state.RoundMoved[key], state.GameMoved[key] = round, game
}

// visited keeps a visit to the map: child2_condition's {site kind, id}.
func (state *neState) visited(kind, id uint32) *neCtx {
	site := [2]uint32{kind, id}
	if neWatchers[state.ID] {
		state.Visited = append(state.Visited, site)
	}
	return &neCtx{site: site}
}

// the kinds of site of conditions 10 and 22
const (
	neVisitNormal = 1
	neVisitShip   = 2
	neVisitEvent  = 3
)

// The scopes conditions 18 and 19 give to the change that 17 measures.
const (
	neScopeOnce  = iota // the change itself; for a benefit that acts at another moment, the round
	neScopeRound        // the round so far
	neScopeGame         // the game since the buff is held
)

// neMeasure is what a condition measures, now and before the change being
// settled (0 when none is).
type neMeasure struct{ now, before int64 }

// measure evaluates condition 17, {type, id, op, n}: how much of something
// came in (n above 0, or ">") or went out. On a change, a scope's total has to
// reach n with it; a step (condition 16) only asks for the direction.
func (state *neState) measure(kind, id uint32, op string, n int64, scope int, step bool, ctx *neCtx, buff *neBuff) (neMeasure, bool) {
	way, sign := 0, int64(1)
	if n < 0 || n == 0 && (op == "<" || op == "<=") {
		way, sign = 1, -1
	}
	if ctx != nil && ctx.change != nil {
		change := ctx.change
		if change.Type != kind || change.ID != id || change.Delta*sign < 0 {
			return neMeasure{}, false
		}
		size := change.Delta * sign
		if scope == neScopeOnce {
			return neMeasure{now: size}, neCompare(change.Delta, op, n)
		}
		before := change.Round
		if scope == neScopeGame {
			before = change.Game - buff.From[neMovedKey(kind, id)][way]
		}
		m := neMeasure{now: before + size, before: before}
		if step {
			return m, true
		}
		return m, neCompare(m.now*sign, op, n) && !neCompare(before*sign, op, n)
	}
	moved := state.RoundMoved
	if scope == neScopeGame {
		moved = state.GameMoved
	}
	m := neMeasure{now: moved[neMovedKey(kind, id)][way]}
	if scope == neScopeGame {
		m.now -= buff.From[neMovedKey(kind, id)][way]
	}
	return m, neCompare(m.now*sign, op, n)
}

// times is how many times over a benefit of a buff acts now, 0 when its
// condition doesn't hold. A condition field is an id, [] (always) or
// {"&&" | "||", [ids or nested fields]}; "${num}" among them has the benefit
// act once for each step (condition 16) of what the others measure.
func (state *neState) times(raw json.RawMessage, ctx *neCtx, buff *neBuff) int64 {
	var parts []json.RawMessage
	var op string
	var items []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil || len(parts) < 2 || json.Unmarshal(parts[0], &op) != nil || op != "&&" || json.Unmarshal(parts[1], &items) != nil {
		if state.match(raw, ctx) {
			return 1
		}
		return 0
	}
	hasStep := slices.ContainsFunc(items, func(item json.RawMessage) bool {
		var id uint32
		return json.Unmarshal(item, &id) == nil && neConditions[id].Type == 16
	})
	var measured neMeasure
	var step int64
	scope, scaled := neScopeOnce, false
	for _, item := range items {
		var text string
		if json.Unmarshal(item, &text) == nil {
			scaled = scaled || text == "${num}"
			continue
		}
		var id uint32
		if json.Unmarshal(item, &id) != nil {
			if !state.match(item, ctx) {
				return 0
			}
			continue
		}
		config := neConditions[id]
		var p []json.RawMessage
		_ = json.Unmarshal(config.Param, &p)
		switch config.Type {
		case 18:
			scope = neScopeRound
			continue
		case 19:
			scope = neScopeGame
			continue
		case 16:
			if len(p) > 0 {
				step = neNumber(p[0])
			}
			continue
		case 17:
			if len(p) < 4 {
				return 0
			}
			var compare string
			_ = json.Unmarshal(p[2], &compare)
			m, ok := state.measure(uint32(neNumber(p[0])), uint32(neNumber(p[1])), compare, neNumber(p[3]), scope, hasStep, ctx, buff)
			if !ok {
				return 0
			}
			measured = m
			continue
		case 1: // what is owned
			if len(p) >= 2 {
				measured = neMeasure{now: state.own(uint32(neNumber(p[0])), uint32(neNumber(p[1])))}
			}
		case 5: // visits to a site, since the buff is held
			if scope == neScopeGame && len(p) > 0 {
				var sites []uint32
				_ = json.Unmarshal(p[0], &sites)
				measured = neMeasure{}
				for _, site := range sites {
					measured.now += int64(state.WorkCounter[site]) - int64(buff.FromWorks[site])
				}
				if measured.now <= 0 {
					return 0
				}
				continue
			}
		case 21: // the buffs of a list
			if len(p) > 0 {
				var list []uint32
				_ = json.Unmarshal(p[0], &list)
				measured = neMeasure{now: state.owned(list)}
			}
		}
		if !state.condition(id, ctx) {
			return 0
		}
	}
	switch {
	case scaled && step > 0:
		return measured.now/step - measured.before/step
	case scaled:
		return measured.now - measured.before
	case step > 0 && (measured.now < step || measured.before >= step):
		return 0
	}
	return 1
}

// owned counts the buffs of a list the game has.
func (state *neState) owned(list []uint32) int64 {
	var count int64
	for _, buff := range list {
		if state.buff(buff) != nil {
			count++
		}
	}
	return count
}

// held evaluates condition 20, {buff, 1 | 2, op, n}: the rounds a buff has been
// held (1), or since it last acted on this condition (2). A round counts once
// over.
func (state *neState) held(id uint32, since int64, op string, n int64, ctx *neCtx) bool {
	buff := state.buff(id)
	if buff == nil {
		return false
	}
	from := buff.Round
	if since == 2 && buff.Fired > from {
		from = buff.Fired
	}
	rounds := int64(state.Round) - int64(from)
	if ctx != nil && ctx.closing {
		rounds++
	}
	return neCompare(rounds, op, n)
}

// fired marks the buffs that act every n rounds (condition 20) as having done
// it.
func (state *neState) fired(raw json.RawMessage, ctx *neCtx) {
	for _, id := range neConditionIDs(raw) {
		config := neConditions[id]
		var p []json.RawMessage
		if config.Type != 20 || json.Unmarshal(config.Param, &p) != nil || len(p) < 2 || neNumber(p[1]) != 2 {
			continue
		}
		if buff := state.buff(uint32(neNumber(p[0]))); buff != nil {
			buff.Fired = state.Round
			if ctx != nil && ctx.closing {
				buff.Fired++
			}
		}
	}
}

// gainsOf is what an effect that only names a number gives (neEffGainBuff with
// one child2_benefit_list lacks): what new_educate_outcomes.json says, the next
// of a row of buffs that stack, or the buff the number is written after (its
// id, then a digit).
func (state *neState) gainsOf(number, giver uint32) []neDrop {
	if stack, ok := neStacks[number]; ok {
		for _, buff := range stack {
			if state.buff(buff) == nil {
				return []neDrop{{neDropBuff, buff, 1}}
			}
		}
		return nil
	}
	if gives, ok := neGains[number]; ok {
		return state.resolved(gives.pick())
	}
	if _, ok := neBuffs[number/10]; ok && number/10 != giver {
		return []neDrop{{neDropBuff, number / 10, 1}}
	}
	return nil
}

// neAnyReading is the choice of a reading among all of them (choicePool).
const neAnyReading = 3830040

// resolved turns the buff 0 of a drop into a reading at random.
func (state *neState) resolved(drops []neDrop) []neDrop {
	var list []neDrop
	for _, drop := range drops {
		if drop.Type == neDropBuff && drop.ID == 0 {
			pool := state.choicePool(&nePriority{Pool: neAnyReading})
			if len(pool) == 0 {
				continue
			}
			drop.ID = pool[rand.IntN(len(pool))]
		}
		list = append(list, drop)
	}
	return list
}

// reactions are what the buffs give for what has changed since the last time
// (neTrigChange), already applied. What they give doesn't set them off again.
func (game *neGame) reactions() []neDrop {
	changes := game.Changes
	var drops []neDrop
	for i := range changes {
		drops = append(drops, game.triggered(neTrigChange, &neCtx{change: &changes[i]})...)
	}
	drops = game.settled(drops)
	game.Changes = nil
	return drops
}

// settled applies drops and what the buffs among them give when obtained, and
// is all of it.
func (game *neGame) settled(drops []neDrop) []neDrop {
	all := slices.Clone(drops)
	for i := 0; i < len(all) && i < 200; i++ {
		if game.apply(all[i]) {
			all = append(all, game.obtained(all[i].ID)...)
		}
	}
	return all
}

// endings are what the buffs that ended as the round started turn into: the
// "alternating" ones of Oceana's shop, more of a stat one turn and less the
// next, for good.
func (state *neState) endings() []neDrop {
	var drops []neDrop
	for _, id := range state.ended {
		if next, ok := neEnds[id]; ok {
			drops = append(drops, neDrop{neDropBuff, next, 1})
		}
	}
	state.ended = nil
	return drops
}

// starts notes where a buff that measures since it is held begins.
func (state *neState) starts(buff *neBuff) {
	if neSinceHeld[buff.ID] {
		buff.Since, buff.From, buff.FromWorks = true, maps.Clone(state.GameMoved), maps.Clone(state.WorkCounter)
	}
}

// addedEvents are the random events the buffs add to the map, by weight
// (neEffEvents, "new random events may occur").
func (state *neState) addedEvents() map[uint32]int64 {
	added := map[uint32]int64{}
	state.benefits(nil, func(_ uint32, effect neEffect, _ int64) {
		if effect.kind != neEffEvents || len(effect.params) == 0 {
			return
		}
		for _, pair := range nePairs(effect.params[0]) {
			added[uint32(pair[0])] += pair[1]
		}
	}, neTrigPassive)
	return added
}

// loadNewEducateCards marks what the cards need kept: the characters with
// benefits that act on a change, and the buffs that measure since they are
// held.
func loadNewEducateCards() {
	neWatchers, neSinceHeld = map[uint32]bool{}, map[uint32]bool{}
	for id, buff := range neBuffs {
		for _, row := range buff.content {
			benefit := neBenefits[row]
			neWatchers[buff.Character] = neWatchers[buff.Character] || benefit.Trigger == neTrigChange
			for _, condition := range neConditionIDs(benefit.Condition) {
				neSinceHeld[id] = neSinceHeld[id] || neConditions[condition].Type == 19
			}
		}
	}
}
