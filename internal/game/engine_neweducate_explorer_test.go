package game

import (
	"encoding/json"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// educateOutcomesFile reads the shipped new_educate_outcomes.json.
func educateOutcomesFile(t *testing.T) neOutcomesConfig {
	t.Helper()
	var config neOutcomesConfig
	raw, err := gamedata.ServerFile(neOutcomesFile)
	if err != nil || raw == nil {
		t.Fatalf("%s: %v", neOutcomesFile, err)
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		t.Fatal(err)
	}
	return config
}

// TestEngine_NewEducate_ExplorerOutcomes: each of Explorer's 95 events has its
// row, with as many endings as the client's scenes have in every phase, and
// each phase gives what the one before does, grown.
func TestEngine_NewEducate_ExplorerOutcomes(t *testing.T) {
	config := educateOutcomesFile(t)
	rows := map[uint32][]neGives{}
	for _, row := range config.Growing {
		rows[row.Event] = row.Gives
	}
	series := map[uint32]bool{}
	for _, row := range config.Outcomes {
		for _, event := range row.Events {
			series[event] = true
		}
	}
	events, endings, blank := 0, 0, 0
	var shared []uint32
	for _, event := range neCharEvents[2] {
		if event/10000 != 320 {
			continue
		}
		events++
		if series[event] {
			endings += len(neDropNodes(neEvents[event].Node))
			continue
		}
		gives := rows[event]
		for phase := range uint32(3) {
			nodes := neDropNodes(neEvents[event+phase*10000].Node)
			if len(nodes) != len(gives) {
				t.Errorf("event %d: %d endings, its row has %d", event+phase*10000, len(nodes), len(gives))
				break
			}
			for i, node := range nodes {
				if phase > 0 && slices.Contains(neDropNodes(neEvents[event].Node), node) {
					shared = append(shared, node)
					continue // the first phase's, with its prize
				}
				got, _ := json.Marshal(neOutcomes[node])
				want, _ := json.Marshal(gives[i])
				if len(gives[i]) == 0 {
					want = []byte("null")
				}
				if string(got) != string(want) {
					t.Errorf("event %d, ending %d gives %s, expected %s", event+phase*10000, i+1, got, want)
				}
			}
			if phase == 0 {
				endings += len(nodes)
			}
			later := make([]neGives, len(gives))
			for i := range gives {
				if phase == 0 && len(gives[i]) == 0 {
					blank++
				}
				later[i] = gives[i].grown()
			}
			gives = later
		}
	}
	if len(shared) != 4 {
		t.Errorf("the later phases share the nodes %v with the first, expected the two of Attractions, twice", shared)
	}
	if events != 95 || endings != 288 || blank != 0 {
		t.Errorf("%d events with %d endings, %d of them blank; there are 95 and 288, and they all give something", events, endings, blank)
	}
}

// TestEngine_NewEducate_RangeOfAGain: an amount with a fourth number is drawn
// between the two, for a loss too, and grows with both.
func TestEngine_NewEducate_RangeOfAGain(t *testing.T) {
	gives := neGives{{{neDropAttr, 301, 10, 20}, {neDropAttr, 302, -60, -30}, {neDropAttr, 303, 20}, {neDropAttr, 304, -10}}}
	later := gives.grown()
	if want := [][4]int64{{neDropAttr, 301, 13, 25}, {neDropAttr, 302, -90, -45}, {neDropAttr, 303, 25}, {neDropAttr, 304, -15}}; !slices.Equal(later[0], want) {
		t.Errorf("a phase later %v, expected %v", later[0], want)
	}
	seen := map[int64]bool{}
	for range 2000 {
		drops := gives.pick()
		up, down := drops[0].Number, drops[1].Number
		if up < 10 || up > 20 || down < -60 || down > -30 || drops[2].Number != 20 || drops[3].Number != -10 {
			t.Fatalf("drawn %v", drops)
		}
		seen[up], seen[down] = true, true
	}
	if len(seen) != 11+31 {
		t.Errorf("%d amounts drawn, expected 42", len(seen))
	}
}

// TestEngine_NewEducate_Growth: what the events give in the three phases, as a
// recording of the official game shows it; what they take grows as the client's
// costs of the same choices do.
func TestEngine_NewEducate_Growth(t *testing.T) {
	for _, want := range [][3]int64{{5, 7, 9}, {10, 13, 17}, {15, 19, 24}, {20, 25, 32}, {30, 38, 48}, {1, 2, 3}, {-10, -15, -23}} {
		gives := neGives{{{neDropAttr, 301, want[0]}}}
		second := gives.grown()
		if third := second.grown(); second[0][0][2] != want[1] || third[0][0][2] != want[2] {
			t.Errorf("%d grows to %d and %d, expected %v", want[0], second[0][0][2], third[0][0][2], want[1:])
		}
	}
	costs, other := 0, []uint32{}
	for id, node := range neNodes {
		if id/10000 != 320 {
			continue
		}
		cost := neDropsOf(node.OptionCost)
		if len(cost) == 0 {
			continue
		}
		grown := neGives{{{int64(cost[0].Type), int64(cost[0].ID), -cost[0].Number}}}
		for phase := uint32(1); phase <= 2; phase++ {
			costs++
			grown = grown.grown()
			later := neDropsOf(neNodes[id+phase*10000].OptionCost)
			if len(later) != 1 || later[0].Number != -grown[0][0][2] {
				other = append(other, id+phase*10000)
			}
		}
	}
	// one cost of the client's goes 10, 15 and 25
	if costs < 60 || len(other) > 1 {
		t.Errorf("%d of %d costs don't grow so: %v", len(other), costs, other)
	}
}

// TestEngine_NewEducate_ExplorerMap: her map has events of the round's phase
// only, never a drop test, and none in endless mode.
func TestEngine_NewEducate_ExplorerMap(t *testing.T) {
	for round := uint32(3); round <= 20; round++ {
		want := uint32(1)
		if round >= 10 {
			want++
		}
		if round >= 15 {
			want++
		}
		for range 60 {
			for _, event := range educateAt(2, round).roundEvents() {
				if neEventPhase(event) != want {
					t.Errorf("round %d (phase %d): event %d", round, want, event)
				}
				// the six of the two series, only on their own round
				if scene := neEventScene(event); scene >= 8901 && scene <= 9401 && neSchedule[event].Round != round {
					t.Errorf("round %d: event %d of a series", round, event)
				}
			}
		}
	}
	ne := educateAt(2, 25)
	if ne.rollMap(); !ne.endless() || len(ne.Site.Events) != 0 {
		t.Errorf("events %v in endless mode", ne.Site.Events)
	}
}

// TestEngine_NewEducate_ExplorerSeries plays Explorer's two series through the
// handlers: each goes on after its first choice, to its ending, and stops at
// the other one.
func TestEngine_NewEducate_ExplorerSeries(t *testing.T) {
	for _, series := range []struct {
		round, ending uint32
		events        [3]uint32
	}{
		{12, 114, [3]uint32{3218901, 3219001, 3219101}},
		{17, 115, [3]uint32{3229201, 3229301, 3229401}},
	} {
		for option := range 2 {
			table := newEducateTable(t, educateAt(2, series.round))
			for i, event := range series.events {
				ne := table.round(series.round + uint32(i))
				if there := slices.Contains(ne.Site.Events, event); there != (i == 0 || option == 0) {
					t.Fatalf("option %d, round %d: event %d on the map: %v", option, ne.Round, event, there)
				} else if !there {
					break
				}
				before := ne.Attrs[ne.personalityID()]
				table.must(table.game.handleNewEducateMapEvent(table.client, &protobuf.CS_29064{Id: proto.Uint32(2), Event: proto.Uint32(event)}))
				ne = table.finish(option)
				picks := len(ne.Priority)
				if moved := ne.Attrs[ne.personalityID()] - before; option == 0 && (moved != 5 || picks != 1) || option == 1 && (moved != 0 || picks != 0) {
					t.Errorf("event %d, option %d: personality %+d, %d picks", event, option, moved, picks)
				}
				ne.Priority = nil // the pick, not this test's
				table.save(ne)
			}
			last := table.load()
			last.Round = last.gameRounds()
			table.save(last)
			table.must(table.game.handleNewEducateGetEndings(table.client, &protobuf.CS_29003{Id: proto.Uint32(2)}))
			if ne := table.load(); slices.Contains(ne.End.Ends, series.ending) != (option == 0) {
				t.Errorf("option %d: the endings are %v, %d among them expected %v", option, ne.End.Ends, series.ending, option == 0)
			}
		}
	}
}

// TestEngine_NewEducate_AssessmentPrizes: each rank gives its prize at the end
// of the assessment's scene.
func TestEngine_NewEducate_AssessmentPrizes(t *testing.T) {
	for _, one := range []struct {
		char, round          uint32
		share, funds, mood   int64 // of the target's sum, in hundredths
		attributes, expected int64
	}{
		{1, 5, 100, 80, 10, 0, 4}, {1, 5, 75, 80, 0, 0, 3}, {1, 5, 40, 0, -5, 0, 2}, {1, 5, 0, 0, 0, 0, 1},
		{1, 10, 100, 80, 10, 0, 4}, {1, 20, 100, 0, 0, 400, 4},
		{2, 5, 100, 0, 10, 0, 4}, {2, 10, 75, 0, 5, 0, 3}, {2, 20, 40, 0, -5, 0, 2},
	} {
		ne := educateAt(one.char, one.round)
		sum := neTargets[ne.roundConfig().Target].AttrSum * one.share / 100
		first := true
		for id := range ne.Attrs {
			if neAttrs[id].Type == neAttrStat {
				ne.Attrs[id] = 0
				if first {
					ne.Attrs[id], first = sum, false
				}
			}
		}
		done := false
		ne.System, ne.Eval = neSysAssess, &done
		ne.Res[ne.resOfType(neResMood)] = 50
		if int64(ne.assessRank()) != one.expected {
			t.Fatalf("character %d, round %d with %d: rank %d, expected %d", one.char, one.round, sum, ne.assessRank(), one.expected)
		}
		table := newEducateTable(t, ne)
		table.must(table.game.handleNewEducateAssess(table.client, &protobuf.CS_29013{Id: proto.Uint32(one.char)}))
		after := table.finish(0)
		money, mood := ne.resOfType(neResMoney), ne.resOfType(neResMood)
		if funds, moods, attributes := after.Res[money]-ne.Res[money], after.Res[mood]-ne.Res[mood], after.attrSum()-ne.attrSum(); funds != one.funds || moods != one.mood || attributes != one.attributes {
			t.Errorf("character %d, round %d, rank %d: Funds %+d, Mood %+d, attributes %+d; expected %+d, %+d, %+d", one.char, one.round, one.expected, funds, moods, attributes, one.funds, one.mood, one.attributes)
		}
	}
}
