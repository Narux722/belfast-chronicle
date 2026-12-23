package game

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// educateAt is a game of a character on its map, on a round.
func educateAt(char, round uint32) *neGame {
	ne := &neGame{neState: newNeGame(char, 0), perm: &nePermanent{Games: 1}}
	ne.Round = round
	ne.startRound()
	ne.System = neSysMap
	return ne
}

// educateTable is a commander with a game under way, asked through the
// handlers.
type educateTable struct {
	t      *testing.T
	game   *Game
	client *connection.Client
	owner  db.Commander
	char   uint32
}

func newEducateTable(t *testing.T, ne *neGame) *educateTable {
	t.Helper()
	game := newGame(t)
	owner := newTestCommander(t, game.DB, time.Now())
	table := &educateTable{t: t, game: game, client: fakeClient(owner.ID), owner: owner, char: ne.ID}
	table.save(ne)
	return table
}

func (e *educateTable) save(ne *neGame) {
	e.t.Helper()
	if err := saveNeGame(context.Background(), e.game.DB.Queries, e.owner.ID, ne); err != nil {
		e.t.Fatal(err)
	}
}

func (e *educateTable) load() *neGame {
	e.t.Helper()
	ne, err := loadNeGame(context.Background(), e.game.DB.Queries, e.owner.ID, e.char)
	if err != nil || ne == nil {
		e.t.Fatalf("game of character %d: %v", e.char, err)
	}
	return ne
}

func (e *educateTable) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

// finish plays the chain under way to its end, with the same option of each
// choice, from 0.
func (e *educateTable) finish(option int) *neGame {
	e.t.Helper()
	for range 60 {
		ne := e.load()
		if ne.Node == 0 {
			return ne
		}
		branch := uint32(0)
		if node := neNodes[ne.Node]; node.NextType == neNextOption {
			options := neNextNodes(node)
			branch = options[min(option, len(options)-1)]
		}
		e.must(e.game.handleNewEducateTriggerNode(e.client, &protobuf.CS_29030{Id: proto.Uint32(e.char), Branch: proto.Uint32(branch)}))
	}
	e.t.Fatalf("the chain doesn't end, at node %d", e.load().Node)
	return nil
}

// round moves the game to a round's map and asks for it.
func (e *educateTable) round(round uint32) *neGame {
	e.t.Helper()
	ne := e.load()
	ne.Round, ne.System, ne.Site, ne.SiteShips = round, neSysMap, nil, nil
	ne.startRound()
	e.save(ne)
	e.must(e.game.handleNewEducateGetMap(e.client, &protobuf.CS_29060{Id: proto.Uint32(e.char)}))
	return e.load()
}

// buffs are the ones in what something gives.
func (gives neGives) buffs() []uint32 {
	var buffs []uint32
	for _, drops := range gives {
		for _, drop := range drops {
			if drop[0] == neDropBuff {
				buffs = append(buffs, uint32(drop[1]))
			}
		}
	}
	return buffs
}

// oceanaEvents are her random events with scenes of their own (the others
// play one of these), each with its drop nodes in order.
func oceanaEvents() map[uint32][]uint32 {
	events := map[uint32][]uint32{}
	for _, event := range neCharEvents[1] {
		events[event] = nil
	}
	for id, node := range neNodes {
		if own, ok := events[id/1000]; ok && node.Type == neNodeDrop {
			events[id/1000] = append(own, id)
		}
	}
	maps.DeleteFunc(events, func(_ uint32, nodes []uint32) bool { return len(nodes) == 0 })
	for _, nodes := range events {
		slices.Sort(nodes)
	}
	return events
}

// The endings and the rows nothing is known to match, by the event's last two
// digits, the same in the four phases: what is missing is listed, not guessed.
var (
	educateEmptyOutcomes = map[[2]uint32]string{
		{13, 5}:  "all of the drinks: its row says it should not be there, and no other row takes its number",
		{38, 10}: "a prayer for freedom: the numbering has nine rows for the ten prayers",
		{38, 11}: "no offering made: 'maybe another time'",
	}
	educateLooseRows = map[uint32]string{
		11: "should not be there", 31: "should not be there", 41: "should not be there", 51: "should not be there",
		115: "should not be there", 135: "should not be there",
		234: "fitness room: a fourth amount for three endings", 244: "library: a fourth amount for three endings",
		254: "real practice: a fourth amount for three endings", 264: "gymnasium: a fourth amount for three endings",
		463: "dodge the ace: 5 Fitness, no ending left", 464: "dodge the ace: 5 Knowledge, no ending left",
		465: "dodge the ace: 5 Dexterity, no ending left", 466: "dodge the ace: 5 Sensitivity, no ending left",
	}
)

// TestEngine_NewEducate_EveryOutcomeHasItsRow: every ending of Oceana's random
// events gives one of the client's rows, and every row of theirs is given by
// one, except the listed ones.
func TestEngine_NewEducate_EveryOutcomeHasItsRow(t *testing.T) {
	given := map[uint32]bool{}
	outcomes := 0
	for event, nodes := range oceanaEvents() {
		for i, node := range nodes {
			buffs := neOutcomes[node].buffs()
			reason, empty := educateEmptyOutcomes[[2]uint32{event % 100, uint32(i) + 1}]
			switch {
			case empty && len(buffs) > 0:
				t.Errorf("event %d, ending %d gives %v, listed as unknown: %s", event, i+1, buffs, reason)
			case !empty && len(buffs) == 0:
				t.Errorf("event %d, ending %d (node %d) gives nothing", event, i+1, node)
			}
			outcomes++
			for _, buff := range buffs {
				given[buff] = true
				if config := neBuffs[buff]; config.Character != 1 || len(config.content) == 0 {
					t.Errorf("event %d, ending %d gives %d, no buff of hers", event, i+1, buff)
				}
			}
		}
	}
	for _, gives := range neGains {
		for _, buff := range gives.buffs() {
			given[buff] = true
		}
	}
	if outcomes != 484 {
		t.Errorf("%d endings, the client's tables have 484", outcomes)
	}
	loose := 0
	for buff, config := range neBuffs {
		if config.Character != 1 || buff < 41000 || buff > 44999 {
			continue
		}
		reason, known := educateLooseRows[buff%1000]
		if given[buff] == known {
			t.Errorf("row %d (%s): given %v, listed %v (%s)", buff, config.Name, given[buff], known, reason)
		}
		if known {
			loose++
		}
	}
	if loose != 4*len(educateLooseRows) {
		t.Errorf("%d loose rows, expected %d", loose, 4*len(educateLooseRows))
	}
}

// TestEngine_NewEducate_WikiStatuses: the fifteen statuses whose event and
// choice the Japanese wiki gives (Project Identity: Oceana, "statuses") come
// from that very ending, and do what it says.
func TestEngine_NewEducate_WikiStatuses(t *testing.T) {
	for _, status := range []struct {
		node, buff uint32
		during     int64
		where      string
	}{
		{4123004, 41231, 3, "fitness room, hard training"},
		{4124004, 41241, 3, "library, the specialist's thesis"},
		{4116004, 41161, 3, "study plan, start one"},
		{4117004, 41171, -1, "study plan 2, go on with it"},
		{4128004, 41281, 5, "going out 2, encourage her to try"},
		{4129007, 41292, -1, "going out 3, help her carry it"},
		{4105004, 40015, 3, "the envelope, open it"},
		{4130004, 41301, 1, "distant views, look through the telescope"},
		{4131004, 41311, 1, "distant views 2, go with her"},
		{4136019, 41365, -1, "garden maze, left the third time"},
		{4137004, 41371, 2, "vending machine, insert coins"},
		{4121004, 41211, 2, "the other vending machine, insert coins"},
		{4135004, 41351, -1, "the weird can, the third one"},
		{4141007, 41411, -1, "the end of the motorcycle series"},
		{4144007, 41441, -1, "the end of the psychology series"},
	} {
		if !slices.Contains(neOutcomes[status.node].buffs(), status.buff) {
			t.Errorf("%s: gives %v, the wiki says %d", status.where, neOutcomes[status.node], status.buff)
		}
		if got := neBuffs[status.buff]; got.During != status.during || !got.visible {
			t.Errorf("%s: %d lasts %d (visible %v), the wiki says %d", status.where, status.buff, got.During, got.visible, status.during)
		}
	}
}

// educateGain is what obtaining a buff gives at once, as text.
func educateGain(buff uint32) string {
	ne := educateAt(neBuffs[buff].Character, 1)
	raw, _ := json.Marshal(ne.obtained(buff))
	return string(raw)
}

// TestEngine_NewEducate_SeriesRounds: the two series are on the rounds the
// wiki says, which are the ones their own amounts are for: each event of the
// phase it is in has a copy with the same prizes.
func TestEngine_NewEducate_SeriesRounds(t *testing.T) {
	events := oceanaEvents()
	for event := uint32(4139); event <= 4144; event++ {
		turn := neSchedule[event]
		copied := event + 100*(educateAt(1, turn.Round).phase()-1)
		for i := range events[event] {
			own, same := neOutcomes[events[event][i]].buffs()[0], neOutcomes[events[copied][i]].buffs()[0]
			if a, b := educateGain(own), educateGain(same); a != b {
				t.Errorf("event %d on round %d, ending %d gives %s, its copy %d %s", event, turn.Round, i+1, a, copied, b)
			}
		}
	}
}

// TestEngine_NewEducate_SeriesReachTheirEndings plays each series of three
// events through the handlers, and asks for the endings with the attribute
// each one wants. Without its first event the series doesn't go on.
func TestEngine_NewEducate_SeriesReachTheirEndings(t *testing.T) {
	for _, series := range []struct{ round, event, attr, ending uint32 }{
		{10, 4139, 101, 9},
		{16, 4142, 102, 6},
	} {
		table := newEducateTable(t, educateAt(1, series.round))
		if ne := table.round(series.round + 1); slices.Contains(ne.Site.Events, series.event+1) {
			t.Errorf("event %d is on the map without the one before", series.event+1)
		}
		for i := range uint32(3) {
			ne := table.round(series.round + i)
			if !slices.Contains(ne.Site.Events, series.event+i) {
				t.Fatalf("round %d: event %d isn't on the map, %v are", series.round+i, series.event+i, ne.Site.Events)
			}
			table.must(table.game.handleNewEducateMapEvent(table.client, &protobuf.CS_29064{Id: proto.Uint32(1), Event: proto.Uint32(series.event + i)}))
			table.finish(0)
		}
		last := table.load()
		last.Round, last.Attrs[series.attr] = last.gameRounds(), 6001
		table.save(last)
		table.must(table.game.handleNewEducateGetEndings(table.client, &protobuf.CS_29003{Id: proto.Uint32(1)}))
		if ne := table.load(); !slices.Contains(ne.End.Ends, series.ending) {
			t.Errorf("after the three events the endings are %v, without %d", ne.End.Ends, series.ending)
		}
	}
}

// TestEngine_NewEducate_EndingsHaveTheirSource: every status or event an
// ending asks for can be had: some ending of an event gives the status, or
// the event can be on the map.
func TestEngine_NewEducate_EndingsHaveTheirSource(t *testing.T) {
	known := map[uint32]string{3521: "the anchor of the ending a game gets when it reaches no other"}
	given := map[uint32]bool{}
	for _, gives := range neOutcomes {
		for _, buff := range gives.buffs() {
			given[buff] = true
		}
	}
	asked := 0
	for id, ending := range neEndings {
		var parts []json.RawMessage
		var op string
		var conditions []uint32
		if json.Unmarshal(ending.Condition, &parts) != nil || len(parts) != 2 || json.Unmarshal(parts[0], &op) != nil || json.Unmarshal(parts[1], &conditions) != nil {
			t.Fatalf("ending %d: condition %s", id, ending.Condition)
		}
		possible, missing := 0, []uint32{}
		for _, condition := range conditions {
			config := neConditions[condition]
			var params []json.RawMessage
			_ = json.Unmarshal(config.Param, &params)
			source := true
			switch {
			case config.Type == 1 && neNumber(params[0]) == neDropBuff:
				buff := uint32(neNumber(params[1]))
				source = given[buff] || known[buff] != ""
				asked++
			case config.Type == 3:
				event := uint32(neNumber(params[0]))
				turn, scheduled := neSchedule[event]
				source = slices.Contains(neCharEvents[ending.Character], event) && (!scheduled || turn.Round > 0)
				asked++
			}
			if source {
				possible++
			} else {
				missing = append(missing, condition)
			}
		}
		if op == "||" && possible == 0 || op != "||" && len(missing) > 0 {
			t.Errorf("ending %d (%s): nothing gives what its conditions %v ask", id, op, missing)
		}
	}
	if asked < 15 {
		t.Errorf("only %d statuses and events asked by the endings: the conditions aren't read", asked)
	}
}

// TestEngine_NewEducate_EventsOfThePhase: a round's map has events of its
// phase only, none twice in a place, and never the copies of a series.
func TestEngine_NewEducate_EventsOfThePhase(t *testing.T) {
	for round := uint32(3); round <= 20; round++ {
		ne := educateAt(1, round)
		if want := (round-1)/5 + 1; ne.phase() != want {
			t.Fatalf("round %d is in phase %d, expected %d", round, ne.phase(), want)
		}
		for range 40 {
			places := map[string]uint32{}
			events := ne.roundEvents()
			series := 0
			for _, event := range events {
				if _, ok := neSchedule[event]; ok {
					series++
				}
			}
			if len(events)-series != 4 {
				t.Fatalf("round %d: events %v, %d of a series: expected four more", round, events, series)
			}
			for _, event := range events {
				turn, scheduled := neSchedule[event]
				if scheduled && turn.Round != round || !scheduled && neEventPhase(event) != ne.phase() {
					t.Errorf("round %d: event %d", round, event)
				}
				if other := places[neEventPlace[event]]; other != 0 {
					t.Errorf("round %d: events %d and %d in one place", round, other, event)
				}
				places[neEventPlace[event]] = event
			}
		}
	}
}

// TestEngine_NewEducate_AcePenalty: the penalty of an ace takes half of one
// attribute's gains, from the next round.
func TestEngine_NewEducate_AcePenalty(t *testing.T) {
	for _, phase := range []uint32{41, 42, 43, 44} {
		for i := range uint32(4) {
			ne := educateAt(1, 5)
			ne.give([]neDrop{{neDropBuff, phase*1000 + 467 + i, 1}}, nil)
			ne.nextRound()
			ne.give(nil, ne.triggered(neTrigTurn, nil))
			extra := ne.bonus([]neDrop{{neDropAttr, 101 + i, 100}}, &neCtx{})
			if len(extra) != 1 || extra[0].Number != -50 {
				t.Errorf("penalty %d: 100 of attribute %d becomes %v", phase*1000+467+i, 101+i, extra)
			}
		}
	}
}

// TestEngine_NewEducate_PrizesHaveTheirBonus: what an event gives counts the
// bonus of the Mood, as any gain: 40% from 60 on, nothing from 40, and less
// under it.
func TestEngine_NewEducate_PrizesHaveTheirBonus(t *testing.T) {
	const node = 4139007 // 30 Knowledge
	for mood, want := range map[int64]int64{60: 42, 40: 30, 20: 24, 10: 18} {
		ne := educateAt(1, 10)
		ne.Res[ne.resOfType(neResMood)] = mood
		ne.Node = node
		table := newEducateTable(t, ne)
		table.must(table.game.handleNewEducateTriggerNode(table.client, &protobuf.CS_29030{Id: proto.Uint32(1), Branch: proto.Uint32(0)}))
		if got := table.load().Attrs[102] - ne.Attrs[102]; got != want {
			t.Errorf("with %d Mood: %d Knowledge, expected %d", mood, got, want)
		}
	}
}

// TestEngine_NewEducate_MoodBlessings: the blessings of Anchorage and Noshiro
// give 20 Mood when a round starts under 70, and 25 of every attribute from 70.
func TestEngine_NewEducate_MoodBlessings(t *testing.T) {
	for char, blessing := range map[uint32]uint32{1: 3009, 2: 3240018} {
		for _, mood := range []int64{69, 70} {
			ne := educateAt(char, 12)
			id := ne.resOfType(neResMood)
			ne.Res[id], ne.Buffs = mood, []neBuff{{ID: blessing, Round: 11}}
			sum := ne.attrSum()
			ne.give(nil, ne.triggered(neTrigTurn, nil))
			wantMood, wantSum := mood, sum+100
			if mood < 70 {
				wantMood, wantSum = mood+20, sum
			}
			if ne.Res[id] != wantMood || ne.attrSum() != wantSum {
				t.Errorf("character %d with %d Mood: %d Mood and %d in all, expected %d and %d", char, mood, ne.Res[id], ne.attrSum(), wantMood, wantSum)
			}
		}
	}
}

// TestEngine_NewEducate_ActivityStatuses: the statuses about an activity do
// what they say once each, on the slot it is in: a blessing halves its Mood, as
// the game shows it, Internal Combustion gives 2 Mood with a Fitness one, and
// the talents of the first slot leave the others alone.
func TestEngine_NewEducate_ActivityStatuses(t *testing.T) {
	const fitness, knowledge = 1101, 1103
	mood := func(ne *neGame, costs []neDrop) int64 {
		for _, cost := range costs {
			if cost.Type == neDropRes && cost.ID == ne.resOfType(neResMood) {
				return cost.Number
			}
		}
		return 0
	}
	ne := educateAt(1, 12)
	full := map[uint32]int64{}
	for id, plan := range nePlans {
		if len(neDropsOf(plan.Cost)) > 0 {
			full[id] = mood(ne, ne.planCost(id))
		}
	}
	halved := 0
	ne.Buffs = append(ne.Buffs, neBuff{ID: 3003, Round: 11}) // Unicorn's: Knowledge activities
	for id, cost := range full {
		got := mood(ne, ne.planCost(id))
		if got != cost && got != cost/2 {
			t.Errorf("plan %d costs %d Mood with the blessing, %d without it", id, got, cost)
		}
		if got != cost {
			halved++
		}
	}
	if halved == 0 {
		t.Error("the blessing halves no plan's Mood")
	}

	ne.Buffs = []neBuff{{ID: 41411, Round: 11}}
	for slot := uint32(1); slot <= 5; slot++ {
		for plan, want := range map[uint32]int64{fitness: 2, knowledge: 0} {
			var got int64
			for _, drop := range ne.triggered(neTrigPlan, &neCtx{plan: plan, slot: slot}) {
				if drop.Type == neDropRes && drop.ID == ne.resOfType(neResMood) {
					got += drop.Number
				}
			}
			if got != want {
				t.Errorf("plan %d on slot %d: %d Mood, expected %d", plan, slot, got, want)
			}
		}
	}

	ne.Buffs = []neBuff{{ID: 2089, Round: 11}} // +50% of the stats of the first slot
	for slot, want := range map[uint32]int64{0: 0, 1: 50, 2: 0, 5: 0} {
		var got int64
		for _, drop := range ne.bonus([]neDrop{{neDropAttr, 101, 100}}, &neCtx{plan: fitness, slot: slot}) {
			got += drop.Number
		}
		if got != want {
			t.Errorf("slot %d: %+d of 100 Fitness, expected %+d", slot, got, want)
		}
	}
}

// TestEngine_NewEducate_ShipgirlVisits: the three visits to each of the twelve
// shipgirls give 30, 50 and her blessing, and move the personality to her side.
func TestEngine_NewEducate_ShipgirlVisits(t *testing.T) {
	names := map[uint32]string{}
	var sites map[uint32]struct {
		Type  uint32 `json:"type"`
		Param uint32 `json:"param"`
		Name  string `json:"name"`
	}
	if err := gamedata.Load("child2_site_display", &sites)(); err != nil {
		t.Fatal(err)
	}
	for _, site := range sites {
		if site.Type == neSiteShip {
			names[site.Param] = site.Name
		}
	}
	// what each one raises, in the client's order [wikis EN and JP]
	raises := map[uint32][]neDrop{
		1: {{neDropAttr, 102, 30}, {neDropRes, 1, 120}, {neDropRes, 2, 6}, {neDropAttr, 103, 30}, {neDropAttr, 104, 30}, {neDropAttr, 101, 30}},
		2: {{neDropAttr, 303, 30}, {neDropAttr, 304, 30}, {neDropAttr, 301, 30}, {neDropAttr, 302, 30}, {neDropRes, 301, 120}, {neDropRes, 302, 6}},
	}
	for char, first := range raises {
		if len(neCharShips[char]) != len(first) {
			t.Fatalf("character %d has %d shipgirls", char, len(neCharShips[char]))
		}
		for i, group := range neCharShips[char] {
			for option := range 2 { // talk to her, or leave her be
				ne := educateAt(char, 12)
				ne.Res[ne.resOfType(neResMood)] = 40 // no bonus from it, up to 59
				ne.SiteShips = []uint32{neShipGroups[group][0]}
				table := newEducateTable(t, ne)
				side := int64(neMindPersonality)
				if neShipBg[group] == "blue" {
					side = -side
				}
				if option == 1 {
					side = 0
				}
				for visit, id := range neShipGroups[group][:3] {
					before := table.load()
					before.Site = &neSiteCache{Buys: map[uint32]uint32{}} // the next round's map
					before.startRound()
					table.save(before)
					table.must(table.game.handleNewEducateMapShip(table.client, &protobuf.CS_29068{Id: proto.Uint32(char), Character: proto.Uint32(id)}))
					after := table.finish(option)
					if got := after.Attrs[after.personalityID()] - before.Attrs[before.personalityID()]; got != side {
						t.Errorf("shipgirl %d, option %d: personality %+d, expected %+d", id, option, got, side)
					}
					blessing := neShipBuffs[char] + 3*uint32(i) + 2
					if visit < 2 {
						want := first[i].Number
						if visit == 1 {
							want = want * 5 / 3
						}
						if got := after.own(first[i].Type, first[i].ID) - before.own(first[i].Type, first[i].ID); got != want {
							t.Errorf("shipgirl %d, option %d: %+d of %v, expected %+d", id, option, got, first[i], want)
						}
						if after.buff(blessing) != nil {
							t.Errorf("shipgirl %d: her blessing after %d visits", id, visit+1)
						}
						continue
					}
					buff := neBuffs[blessing]
					if after.buff(blessing) == nil || buff.During != -1 || buff.Show != 1 {
						t.Errorf("shipgirl %d: no lasting blessing (%d) after her last visit", id, blessing)
					}
					if name := names[id]; !strings.HasPrefix(name, "{") && !strings.HasPrefix(buff.Name, name+"'s ") {
						t.Errorf("shipgirl %d is %s, her blessing %q", id, name, buff.Name)
					}
				}
			}
		}
	}
}

// TestOracle_NewEducate_TalkingToThem: the drop nodes that give personality are
// the ones of the client's "go and talk to her", and only those.
func TestOracle_NewEducate_TalkingToThem(t *testing.T) {
	words := tableClient(t, "child2_word")
	var nodes map[uint32]struct {
		Text uint32 `json:"text"`
	}
	if err := gamedata.Load("child2_node", &nodes)(); err != nil {
		t.Fatal(err)
	}
	talks := 0
	for _, groups := range neCharShips {
		for _, group := range groups {
			for _, level := range neShipGroups[group][:3] {
				for _, option := range neNextNodes(neNodes[neShips[level].Node]) {
					word, _ := words[strconv.FormatUint(uint64(nodes[option].Text), 10)].(map[string]any)
					text, _ := word["word"].(string)
					if text == "" {
						t.Fatalf("option %d of shipgirl %d has no text", option, level)
					}
					for _, node := range neDropNodes(option) {
						_, talk := neTalks[node]
						if want := strings.Contains(text, "talk to her"); talk != want {
							t.Errorf("shipgirl %d, %q: personality %v", level, text, talk)
						} else if talk {
							talks++
						}
					}
				}
			}
		}
	}
	if talks < 36 {
		t.Errorf("only %d talks read", talks)
	}
}

// TestEngine_NewEducate_ShipgirlsStay: a shipgirl of each side is on the map
// for five rounds, long enough for her three visits, and no longer once they
// are done.
func TestEngine_NewEducate_ShipgirlsStay(t *testing.T) {
	for _, char := range []uint32{1, 2} {
		for round := uint32(1); round <= 5; round++ {
			if ne := educateAt(char, round); len(ne.roundShips()) != 0 {
				t.Errorf("character %d, round %d: %v on the map, they come from round 6 on", char, round, ne.roundShips())
			}
		}
		ne := educateAt(char, 6)
		var stay []uint32
		for ; ne.Round <= ne.gameRounds(); ne.Round++ {
			ne.rollMap()
			if ne.Round%5 == 1 {
				stay = ne.SiteShips
				if len(stay) != 2 || neShipBg[neShips[stay[0]].Group] == neShipBg[neShips[stay[1]].Group] {
					t.Fatalf("character %d, round %d: %v on the map, expected one of each side", char, ne.Round, stay)
				}
			}
			if !slices.Equal(ne.SiteShips, stay) {
				t.Errorf("character %d, round %d: %v on the map, %v came", char, ne.Round, ne.SiteShips, stay)
			}
			if ne.Round%5 == 4 { // her last visit
				group := neShips[stay[0]].Group
				ne.ShipLevels[group] = neShipGroups[group][3]
				stay = stay[1:]
			}
		}
	}
}

// TestEngine_NewEducate_GameUnderWay: a game whose shipgirls were visited
// before their visits gave what they do gets the blessing of those already
// visited three times, once, when the client asks for the game; the ones on
// their first or second level are paid for the visits left only.
func TestEngine_NewEducate_GameUnderWay(t *testing.T) {
	ne := educateAt(1, 14)
	unicorn, anchorage, roon := neShipGroups[1], neShipGroups[3], neShipGroups[6]
	ne.ShipLevels = map[uint32]uint32{1: unicorn[3], 3: anchorage[1], 6: roon[2]}
	table := newEducateTable(t, ne)
	ask := func() *neGame {
		table.must(table.game.handleNewEducate(table.client, &protobuf.CS_29001{Id: proto.Uint32(1)}))
		return table.load()
	}
	attrs, res := maps.Clone(ne.Attrs), maps.Clone(ne.Res)

	// left in the middle of a scene: that one may be the one that gives it
	ne.Node = 4123001
	table.save(ne)
	if got := ask(); len(got.Buffs) != len(ne.Buffs) {
		t.Errorf("a blessing in the middle of a scene: %v", got.Buffs)
	}
	ne.Node = 0
	table.save(ne)
	for range 2 {
		got := ask()
		count := 0
		for _, buff := range got.Buffs {
			if buff.ID >= 3001 && buff.ID <= 3018 {
				count++
			}
		}
		if count != 1 || got.buff(3003) == nil {
			t.Errorf("%d blessings, Unicorn's %v: %v", count, got.buff(3003) != nil, got.Buffs)
		}
		if !maps.Equal(got.Attrs, attrs) || !maps.Equal(got.Res, res) {
			t.Errorf("the visits of before were paid again: %v %v", got.Attrs, got.Res)
		}
	}
	var told *protobuf.SC_29002
	for _, sent := range sentPackets(t, table.client) {
		if msg, ok := sent.Msg.(*protobuf.SC_29002); ok {
			told = msg
		}
	}
	if !slices.ContainsFunc(told.GetTb().GetBenefit().GetActives(), func(buff *protobuf.TBBF) bool { return buff.GetId() == 3003 }) {
		t.Error("the blessing isn't in the answer")
	}

	// Roon's third visit, the only one left, gives hers
	got := table.load()
	got.SiteShips, got.Site = []uint32{roon[2]}, &neSiteCache{Buys: map[uint32]uint32{}}
	table.save(got)
	table.must(table.game.handleNewEducateMapShip(table.client, &protobuf.CS_29068{Id: proto.Uint32(1), Character: proto.Uint32(roon[2])}))
	if after := table.finish(0); after.buff(3018) == nil || after.Attrs[101] != attrs[101] {
		t.Errorf("Roon's third visit: blessing %v, Fitness %d (had %d)", after.buff(3018) != nil, after.Attrs[101], attrs[101])
	}
}
