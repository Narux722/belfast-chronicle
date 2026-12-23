package game

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// cardGame is Explorer on round 18 with the buffs, held since round 2.
func cardGame(buffs ...uint32) *neGame {
	ne := educateAt(2, 18)
	ne.Res[302], ne.Res[301] = 50, 0 // no bonus from the Mood
	for _, id := range buffs {
		buff := neBuff{ID: id, Round: 2}
		ne.starts(&buff)
		ne.Buffs = append(ne.Buffs, buff)
	}
	return ne
}

// cardSatisfied puts a game in the place where a benefit of a buff acts, from
// the client's own conditions, and is what the action under way is then.
func cardSatisfied(t *testing.T, ne *neGame, owner uint32, benefit neBenefitConfig) *neCtx {
	t.Helper()
	ctx := &neCtx{closing: benefit.Trigger == neTrigClose, acting: true}
	have := func(id uint32) *neBuff {
		if ne.buff(id) == nil {
			ne.Buffs = append(ne.Buffs, neBuff{ID: id, Round: 2})
		}
		return ne.buff(id)
	}
	step := int64(1)
	ids := neConditionIDs(benefit.Condition)
	for _, id := range ids {
		if neConditions[id].Type == 16 {
			var p []int64
			_ = json.Unmarshal(neConditions[id].Param, &p)
			step = p[0]
		}
	}
	for _, id := range ids {
		config := neConditions[id]
		var p []json.RawMessage
		_ = json.Unmarshal(config.Param, &p)
		n := func(i int) int64 { return neNumber(p[i]) }
		text := func(i int) (s string) { _ = json.Unmarshal(p[i], &s); return }
		list := func(i int) (l []uint32) { _ = json.Unmarshal(p[i], &l); return }
		near := func(op string, n int64) int64 { // a value for which "value op n" holds
			switch op {
			case ">":
				return n + 1
			case "<":
				return n - 1
			}
			return n
		}
		switch config.Type {
		case 1:
			value := near(text(2), n(3))
			if value < step {
				value = step
			}
			if uint32(n(0)) == neDropAttr {
				ne.Attrs[uint32(n(1))] = value
			} else {
				ne.Res[uint32(n(1))] = value
			}
		case 5:
			ne.WorkCounter[list(0)[0]] += uint32(near(text(1), n(2)))
		case 8, 15:
			ctx.plan = list(0)[0]
		case 12:
			ctx.slot = uint32(n(0))
		case 10, 22:
			var site [2]uint32
			_ = json.Unmarshal(p[0], &site)
			ctx.site = site
			ne.Visited = append(ne.Visited, site)
		case 17:
			delta := near(text(2), n(3))
			if delta < 0 {
				delta = min(delta, -step)
			} else {
				delta = max(delta, step)
			}
			kind, id := uint32(n(0)), uint32(n(1))
			ne.moved(kind, id, delta)
			if benefit.Trigger == neTrigChange {
				ctx.change = &ne.Changes[len(ne.Changes)-1]
			}
		case 20:
			held := near(text(2), n(3))
			if ctx.closing {
				held--
			}
			have(uint32(n(0))).Round = uint32(max(0, int64(ne.Round)-held))
		case 21:
			want := near(text(1), n(2))
			for _, id := range list(0) {
				if ne.owned(list(0)) < want {
					have(id)
				}
			}
		}
	}
	return ctx
}

// TestEngine_NewEducate_EveryCardActs goes through Explorer's 337 cards,
// readings and talents: every benefit of each one does something when its own
// condition holds. The rows that are nothing in the client's tables are listed.
func TestEngine_NewEducate_EveryCardActs(t *testing.T) {
	nothing := func(owner uint32, row uint32, benefit neBenefitConfig) string {
		if len(benefit.effects) == 0 {
			return "an empty row"
		}
		for _, id := range neConditionIDs(benefit.Condition) {
			var p []json.RawMessage
			if neConditions[id].Type == 20 && json.Unmarshal(neConditions[id].Param, &p) == nil && neNumber(p[3]) == 999 {
				return "a row turned off: 999 rounds"
			}
		}
		return ""
	}
	cards, rows, off := 0, 0, map[string]int{}
	for _, id := range sortedKeys(neBuffs) {
		config := neBuffs[id]
		if config.Character != 2 || config.Show != 1 || config.Type != neBuffTalent && config.Type != neBuffTarot && config.Type != neBuffEntry {
			continue
		}
		cards++
		acts := 0
		for _, row := range config.content {
			benefit := neBenefits[row]
			if why := nothing(id, row, benefit); why != "" {
				off[why]++
				continue
			}
			rows++
			for _, effect := range benefit.effects {
				did := false
				for range 5000 { // the chances, down to 1%
					ne := cardGame(id)
					ctx := cardSatisfied(t, ne, id, benefit)
					buff := ne.buff(id)
					if ne.times(benefit.Condition, ctx, buff) <= 0 {
						if slices.ContainsFunc(neConditionIDs(benefit.Condition), func(c uint32) bool { return neConditions[c].Type == 6 }) {
							continue
						}
						break
					}
					switch effect.kind {
					case neEffAddPct, neEffMultPct, neEffPlanCost, neEffGoodsCost, neEffEvents:
						did = len(effect.params) > 0
					default:
						for key := range ne.Attrs { // for the shares of what is owned
							ne.Attrs[key] = max(ne.Attrs[key], 1000)
						}
						for key := range ne.Res {
							ne.Res[key] = max(ne.Res[key], 100)
						}
						ctx.gains = map[[2]uint32]int64{}
						for _, kind := range []uint32{neDropAttr, neDropRes} {
							for key := uint32(301); key <= 306; key++ {
								ctx.gains[[2]uint32{kind, key}] = 100
							}
						}
						did = len(ne.effectDrops(id, effect, 1, ctx)) > 0
					}
					break
				}
				if did {
					acts++
				} else {
					t.Errorf("%d %s, row %d (moment %d): effect %d does nothing with its condition %s met", id, config.Name, row, benefit.Trigger, effect.kind, benefit.Condition)
				}
			}
			if known := []uint32{1, 2, 3, 4, 5, 6, 7, 13, 16, 17, 18, 19, 20}; !slices.Contains(known, benefit.Trigger) {
				t.Errorf("%d %s, row %d: nothing calls moment %d", id, config.Name, row, benefit.Trigger)
			}
		}
		if acts == 0 {
			t.Errorf("%d %s does nothing", id, config.Name)
		}
	}
	if cards != 337 || rows < 400 {
		t.Errorf("%d cards with %d rows read, the client's tables have 337", cards, rows)
	}
	t.Logf("%d cards, %d rows; left out %v", cards, rows, off)
}

// TestEngine_NewEducate_NumbersHaveTheirDrops: every number that an effect of
// either character names is a buff or has what it gives.
func TestEngine_NewEducate_NumbersHaveTheirDrops(t *testing.T) {
	for id, config := range neBuffs {
		if id < 100 { // the developers' own
			continue
		}
		for _, row := range config.content {
			for _, effect := range neBenefits[row].effects {
				var number uint32
				if effect.kind != neEffGainBuff || len(effect.params) == 0 || json.Unmarshal(effect.params[0], &number) != nil {
					continue
				}
				if _, ok := neBuffs[number]; ok {
					continue
				}
				_, gives := neGains[number]
				_, stack := neStacks[number]
				_, written := neBuffs[number/10]
				if !gives && !stack && (!written || number/10 == id) {
					t.Errorf("%d %s gives %d, which is nothing known", id, config.Name, number)
				}
			}
		}
	}
	for number, gives := range neGains {
		for _, drops := range gives {
			for _, drop := range drops {
				if _, ok := neBuffs[uint32(drop[1])]; drop[0] == neDropBuff && drop[1] != 0 && !ok {
					t.Errorf("%d gives the buff %d, not in the tables", number, drop[1])
				}
			}
		}
	}
	for number, stack := range neStacks {
		for _, buff := range stack {
			if _, ok := neBuffs[buff]; !ok {
				t.Errorf("%d stacks the buff %d, not in the tables", number, buff)
			}
		}
	}
}

// TestEngine_NewEducate_CardsByTheirText: what some cards do, one of each kind,
// against their description.
func TestEngine_NewEducate_CardsByTheirText(t *testing.T) {
	const funds, mood, ap = 301, 302, 303
	spend := func(ne *neGame, id uint32, n int64) {
		if err := ne.pay([]neDrop{{neDropRes, id, n}}); err != nil {
			t.Fatal(err)
		}
	}
	gain := func(ne *neGame, kind, id uint32, n int64) { ne.give([]neDrop{{kind, id, n}}, nil) }
	for _, one := range []struct {
		name string
		card uint32
		do   func(ne *neGame)
		want map[string]int64 // what is owned after, by type:id
	}{
		{"Temperance: gaining Mood gives 30% of it as Funds", 3810011,
			func(ne *neGame) { gain(ne, neDropRes, mood, 30) }, map[string]int64{"2:301": 10}},
		{"The Empress: every 50 Funds spent, +8 to all stats (its row has no round's total)", 3810321,
			func(ne *neGame) {
				ne.Res[funds] = 200
				spend(ne, funds, 45)
				spend(ne, funds, 45)
				spend(ne, funds, 100)
				ne.give(nil, nil)
			}, map[string]int64{"1:301": 16, "1:304": 16, "2:301": 10}},
		{"The Empress - I: every 100 Funds spent, in the round's total, +20 Funds at a chance", 3810331,
			func(ne *neGame) {
				for range 400 {
					ne.Res[funds], ne.RoundMoved = 120, nil
					spend(ne, funds, 60)
					ne.give(nil, nil)
					if ne.Res[funds] != 60 {
						t.Errorf("The Empress - I acts at 60 Funds spent")
					}
					spend(ne, funds, 60)
					ne.give(nil, nil)
					ne.Attrs[301] += ne.Res[funds] / 20 // times it did
				}
				if times := ne.Attrs[301]; times < 140 || times > 260 {
					t.Errorf("The Empress - I: %d times of 400, expected about half", times)
				}
			}, nil},
		{"Justice - I: Sensitivity equal to 6% of Knowledge", 3810451,
			func(ne *neGame) {
				ne.Attrs[302], ne.Attrs[304] = 1000, 10
				ne.give(nil, ne.triggered(neTrigTurn, nil)) // held 16 rounds: the "every 2" isn't this one's
				ne.buff(3810451).Round = ne.Round - 2
				ne.give(nil, ne.triggered(neTrigTurn, nil))
			}, map[string]int64{"1:302": 1000, "1:304": 70}},
		{"The Chariot - III: loses half the Knowledge, 150% of it as Fitness", 0,
			func(ne *neGame) {
				ne.Attrs[302] = 1000
				ne.give([]neDrop{{neDropBuff, 3810951, 1}}, nil)
			}, map[string]int64{"1:301": 750, "1:302": 500}},
		{"The Empress - III: spending AP, +40 Funds", 3810351,
			func(ne *neGame) { spend(ne, ap, 1); ne.give(nil, nil) }, map[string]int64{"2:301": 40}},
		{"The Devil - V: gaining Affection, -10 Fitness at a chance", 3810311,
			func(ne *neGame) {
				ne.Attrs[301] = 10000
				for range 400 {
					ne.Res[304] = 0
					gain(ne, neDropRes, 304, 10)
				}
			}, nil},
		{"The Sun: +2% of all stats for every Reading", 3810071,
			func(ne *neGame) {
				ne.Buffs = append(ne.Buffs, neBuff{ID: 3810021, Round: 2}, neBuff{ID: 3810351, Round: 2})
				ne.Attrs[301] = ne.bonus([]neDrop{{neDropAttr, 301, 100}}, nil)[0].Number
			}, map[string]int64{"1:301": 4}},
		{"Death - III: +13% for good every 13 AP spent, since it is held", 3811111,
			func(ne *neGame) {
				ne.Res[ap] = 100
				spend(ne, ap, 27)
				ne.Attrs[301] = ne.bonus([]neDrop{{neDropAttr, 301, 100}}, nil)[0].Number
			}, map[string]int64{"1:301": 26}},
		{"Tarot - The Star: +3% of all stats with AP spent in a random event", 3810131,
			func(ne *neGame) {
				for id := uint32(301); id <= 304; id++ {
					ne.Attrs[id] = 1000
				}
				ne.give(nil, ne.triggered(neTrigMap, ne.visited(neVisitEvent, 3200101)))
				ne.give(nil, ne.triggered(neTrigMap, ne.visited(neVisitNormal, 10)))
			}, map[string]int64{"1:301": 1030, "1:304": 1030}},
		{"The Hanged Man - III: 10 Funds at the turn's end for every 100 spent in it", 3810411,
			func(ne *neGame) {
				ne.Res[funds] = 250
				spend(ne, funds, 250)
				ne.give(nil, ne.triggered(neTrigSchedule, nil))
			}, map[string]int64{"2:301": 20}},
	} {
		ne := cardGame()
		if one.card != 0 {
			ne = cardGame(one.card)
		}
		one.do(ne)
		for key, want := range one.want {
			var kind, id uint32
			_, _ = fmt.Sscanf(key, "%d:%d", &kind, &id)
			if got := ne.own(kind, id); got != want {
				t.Errorf("%s: %s is %d, expected %d", one.name, key, got, want)
			}
		}
		if one.card == 3810311 {
			if lost := (10000 - ne.Attrs[301]) / 10; lost < 140 || lost > 260 {
				t.Errorf("%s: %d times of 400, expected about half", one.name, lost)
			}
		}
	}
}

// TestEngine_NewEducate_CardsInTime: the cards that count rounds, through the
// rounds: Wheel of Fortune gives a reading and takes 3% more every three, The
// World an extra round for each three with three of its readings, and The Moon
// and The Empress what lasts until the next turn or the end of this one.
func TestEngine_NewEducate_CardsInTime(t *testing.T) {
	next := func(ne *neGame) {
		ne.nextRound()
		ne.System = neSysMap
		ne.give(nil, ne.triggered(neTrigTurn, nil))
	}
	percent := func(ne *neGame, id uint32) int64 {
		for _, drop := range ne.bonus([]neDrop{{neDropAttr, id, 1000}}, nil) {
			return drop.Number / 10
		}
		return 0
	}
	readings := func(ne *neGame) (n int) {
		for _, buff := range ne.Buffs {
			if config := neBuffs[buff.ID]; config.Type == neBuffEntry && config.visible {
				n++
			}
		}
		return n
	}

	wheel := cardGame()
	wheel.give([]neDrop{{neDropBuff, 3810541, 1}}, nil)
	stacked := func() (n int) {
		for id := uint32(3815001); id <= 3815020; id++ {
			if wheel.buff(id) != nil {
				n++
			}
		}
		return n
	}
	for round := 1; round <= 9; round++ {
		before := readings(wheel)
		next(wheel)
		if want := round / 3; stacked() != want {
			t.Errorf("Wheel of Fortune, %d rounds on: %d times its -3%%, expected %d", round, stacked(), want)
		}
		// on the other rounds, one of the readings given may give more
		if round%3 == 0 && readings(wheel) <= before {
			t.Errorf("Wheel of Fortune, %d rounds on: no reading given", round)
		}
	}

	world := cardGame()
	world.give([]neDrop{{neDropBuff, 3810481, 1}, {neDropBuff, 3810521, 1}, {neDropBuff, 3810531, 1}, {neDropBuff, 3820521, 1}}, nil)
	extra := []uint32{}
	for round := uint32(1); round <= 6; round++ {
		before := world.TempRounds
		world.give(nil, world.triggered(neTrigClose, &neCtx{closing: true}))
		if world.TempRounds > before {
			extra = append(extra, round)
		}
		world.TempRounds = 0
		next(world)
	}
	if !slices.Equal(extra, []uint32{3, 6}) {
		t.Errorf("The World gives extra rounds at the end of %v, expected 3 and 6", extra)
	}

	moon := cardGame(3810911) // The Moon - V: Outgoing gained, +50% Dexterity and Fitness next turn
	moon.give([]neDrop{{neDropAttr, 305, 5}}, nil)
	now := percent(moon, 301)
	moon.System = neSysPlan
	moon.give(nil, moon.triggered(neTrigSchedule, nil))
	next(moon)
	then := percent(moon, 301)
	next(moon)
	if now != 0 || then != 50 || percent(moon, 301) != 0 {
		t.Errorf("The Moon - V: %d%% now, %d%% next turn and %d%% after it, expected 0, 50 and 0", now, then, percent(moon, 301))
	}

	empress := cardGame(3810371) // The Empress - V: +5% for each 100 Funds spent, until the turn's end
	empress.Res[301] = 1000
	for _, step := range []struct{ spend, want int64 }{{60, 0}, {60, 5}, {190, 15}} {
		if err := empress.pay([]neDrop{{neDropRes, 301, step.spend}}); err != nil {
			t.Fatal(err)
		}
		empress.give(nil, nil)
		if got := percent(empress, 301); got != step.want {
			t.Errorf("The Empress - V after spending %d more: %d%%, expected %d%%", step.spend, got, step.want)
		}
	}
	next(empress)
	if got := percent(empress, 301); got != 0 {
		t.Errorf("The Empress - V on the next turn: %d%%", got)
	}
}

// TestEngine_NewEducate_TurnStartGains: what is gained as a turn starts, asked
// through the handler, acts in that turn and is gone in the next: Tarot - The
// Hierophant's +150% of a stat, and the penalty of an ace drawn the turn before.
func TestEngine_NewEducate_TurnStartGains(t *testing.T) {
	for _, one := range []struct {
		char, holds uint32
		gives       []uint32
		again       bool // it gives one every turn
	}{
		{2, 3810661, []uint32{3810662, 3810663, 3810664, 3810665}, true},
		{1, 41467, []uint32{41471}, false},
	} {
		ne := educateAt(one.char, 6)
		ne.Buffs = append(ne.Buffs, neBuff{ID: one.holds, Round: 6})
		ne.System = neSysPhase
		table := newEducateTable(t, ne)
		for turn := uint32(7); turn <= 8; turn++ {
			table.must(table.game.handleNewEducateChangePhase(table.client, &protobuf.CS_29025{Id: proto.Uint32(one.char)}))
			after := table.load()
			held := 0
			for _, buff := range after.Buffs {
				if slices.Contains(one.gives, buff.ID) {
					held++
					if buff.Pending || buff.Round != turn {
						t.Errorf("turn %d: %d since %d, pending %v", turn, buff.ID, buff.Round, buff.Pending)
					}
				}
			}
			want := 1
			if turn == 8 && !one.again {
				want = 0
			}
			if after.Round != turn || held != want {
				t.Errorf("turn %d (%d): %d of %v held, expected %d", turn, after.Round, held, one.gives, want)
			}
		}
	}
}

// TestEngine_NewEducate_RedrawWithNoneLeft: redrawing a choice once the
// readings of its card are all shown gives the client's "pool exhausted" token
// in that place, once, and picking it is worth its 200 Funds.
func TestEngine_NewEducate_RedrawWithNoneLeft(t *testing.T) {
	const sun = 3830009
	ne := cardGame()
	left := ne.choicePool(&nePriority{Pool: sun})
	for _, id := range left[3:] {
		ne.Buffs = append(ne.Buffs, neBuff{ID: id, Round: 2})
	}
	ne.Buffs = append(ne.Buffs, neBuff{ID: 3810071, Round: 2})
	ne.Priority = []nePriority{{System: neSysPickChoice, Pool: sun, Selects: left[:3], Rerolls: make([]uint32, 3)}}
	ne.Res[306], ne.Res[301] = 2, 0
	table := newEducateTable(t, ne)
	table.must(table.game.handleNewEducateRefreshChoice(table.client, &protobuf.CS_29105{Id: proto.Uint32(2), Index: proto.Uint32(1)}))
	after := table.load()
	if got := after.Priority[0].Selects; !slices.Contains(neExhausted, got[0]) || !slices.Equal(got[1:], left[1:3]) || after.Res[306] != 1 {
		t.Fatalf("the choices are %v with %d redraws left, expected a token and %v", got, after.Res[306], left[1:3])
	}
	table.must(table.game.handleNewEducateMakeChoice(table.client, &protobuf.CS_29103{Id: proto.Uint32(2), Index: proto.Uint32(1)}))
	if after = table.load(); after.Res[301] < 200 || len(after.Priority) != 0 {
		t.Errorf("the token gave %d Funds", after.Res[301])
	}
}

// TestEngine_NewEducate_RandomReadings: Tarot Reading I gives two readings to
// pick, and The Magician - I becomes one at once.
func TestEngine_NewEducate_RandomReadings(t *testing.T) {
	ne := cardGame()
	ne.give([]neDrop{{neDropBuff, 3830001, 1}}, nil)
	if len(ne.Priority) != 2 || len(ne.draw(&ne.Priority[0], neChoices)) != 3 {
		t.Errorf("Tarot Reading I: %d choices", len(ne.Priority))
	}
	ne = cardGame()
	ne.give([]neDrop{{neDropBuff, 3830009, 1}}, nil)
	if len(ne.Priority) != 1 {
		t.Fatalf("Tarot Reading - The Sun: %d choices", len(ne.Priority))
	}
	for _, id := range ne.draw(&ne.Priority[0], neChoices) {
		if neBuffs[id].TarotTag != neBuffs[3810071].TarotTag { // the card itself
			t.Errorf("Tarot Reading - The Sun offers %d %s", id, neBuffs[id].Name)
		}
	}
	ne = cardGame()
	reply := ne.give([]neDrop{{neDropBuff, 3810631, 1}}, nil)
	drops := reply.GetBenefitDrop()
	if len(drops) == 0 || drops[0].GetType() != neDropBuff || neBuffs[drops[0].GetId()].Type != neBuffEntry { // it may give more in turn
		t.Errorf("The Magician - I gives no reading: %v", reply)
	}
}
