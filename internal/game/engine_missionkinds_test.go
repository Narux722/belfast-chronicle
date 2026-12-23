package game

// Every kind of mission of the client's table is counted by something: an
// event the requests record, a state the server works out, the game itself or
// a price paid on claim. Nobody noticed the ones that weren't until a chain
// stopped at one of them.

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// missionKindsNobodyCounts are the sub types nothing counts, and why they can
// wait: none of their missions is handed out by an open activity, a chain or
// the Commander's Manual.
var missionKindsNobodyCounts = map[uint32]string{
	29:   "the Approaching Storm skirmishes and one event battle (activities of type 18)",
	39:   "Formally Recruit Ookami Mio (hololive, 30278)",
	43:   "the training camp the Commander's Manual replaced (type 44)",
	51:   "the training camp",
	81:   "the training camp",
	103:  "PT missions with no name of the activities before the PT pages",
	104:  "Leave a Like on a Polaris post (30324)",
	105:  "Share a Polaris post (30324)",
	140:  "the training camp",
	181:  "missions of type 7, which nothing names",
	1003: "test rows of 30241, a virtual item the game counts",
	1014: "the training camp; the research catch-up's are its own (teccatchup.go)",
	1015: "the training camp; the research catch-up's are its own (teccatchup.go)",
}

// recordedKinds are the sub types the engine's code records an event with:
// the ones named where a TaskEvent gets its SubType, or given to manualEvent.
func recordedKinds(t *testing.T) map[uint32]bool {
	t.Helper()
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]uint32{}
	named := map[string]bool{}
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") || strings.HasPrefix(source, "local_") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), source, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.ValueSpec:
				for i, name := range node.Names {
					if i >= len(node.Values) {
						break
					}
					if literal, ok := node.Values[i].(*ast.BasicLit); ok && literal.Kind == token.INT {
						if value, err := strconv.ParseUint(literal.Value, 0, 32); err == nil {
							values[name.Name] = uint32(value)
						}
					}
				}
			case *ast.KeyValueExpr:
				key, isName := node.Key.(*ast.Ident)
				value, ok := node.Value.(*ast.Ident)
				if isName && ok && key.Name == "SubType" {
					named[value.Name] = true
				}
			case *ast.CallExpr:
				if called, ok := node.Fun.(*ast.Ident); ok && called.Name == "manualEvent" && len(node.Args) > 0 {
					if kind, ok := node.Args[0].(*ast.Ident); ok {
						named[kind.Name] = true
					}
				}
			}
			return true
		})
	}
	// through manualPortShopStep, and the missions a finished series completes
	kinds := map[uint32]bool{taskSubManualPortShop: true, taskSubManualMerchant: true, TaskSubBossRushMulti: true}
	for name := range named {
		if value, ok := values[name]; ok {
			kinds[value] = true
		}
	}
	return kinds
}

// TestEngine_Missions_EveryKindIsCounted goes over every mission of
// task_data_template: a kind nothing counts fails, unless it is one of the
// ones known to wait.
func TestEngine_Missions_EveryKindIsCounted(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	recorded := recordedKinds(t)
	if len(recorded) < 60 {
		t.Fatalf("only %d kinds recorded: the scan is not reading the code", len(recorded))
	}
	uncounted := map[uint32][]uint32{}
	catchup := tecCatchupTasks(time.Now())
	for _, id := range slices.Sorted(maps.Keys(taskConfigs)) {
		config := taskConfigs[id]
		kind := config.SubType
		if recorded[kind] || kind > 2000 && kind < 3000 || taskGiveCost(config) != nil { // Task:isClientTrigger, CS_20016
			continue
		}
		if _, worked, err := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); err != nil {
			t.Fatal(id, err)
		} else if worked || kind == TaskSubFinishTasks || catchup[id] { // the activities' (activityTaskProgress, tecCatchupProgress)
			continue
		}
		uncounted[kind] = append(uncounted[kind], id)
	}
	for _, kind := range slices.Sorted(maps.Keys(uncounted)) {
		if missionKindsNobodyCounts[kind] == "" {
			t.Errorf("nothing counts sub_type %d: %d missions, %d the first", kind, len(uncounted[kind]), uncounted[kind][0])
		}
	}
	for kind := range missionKindsNobodyCounts {
		if len(uncounted[kind]) == 0 {
			t.Errorf("sub_type %d is counted now: take it out of the list", kind)
		}
	}
	// what the running activities and the chains hand out
	handedOut := map[uint32]uint32{}
	for _, config := range openActivities(time.Now()) {
		if config.Type == 44 { // the training camp, open in the table and nowhere in the game
			continue
		}
		for _, id := range gamedata.IDs(config.ConfigData) {
			handedOut[id] = config.ID
		}
	}
	for kind, ids := range uncounted {
		for _, id := range ids {
			if from := handedOut[id]; from != 0 {
				t.Errorf("activity %d hands out %d, of sub_type %d, which nothing counts", from, id, kind)
			}
			if kindOf := taskConfigs[id].Type; kindOf == taskTypeHidden || kindOf == taskTypeManual || refluxTasks[id].PtAward != 0 {
				t.Errorf("%d, of type %d and sub_type %d, is handed out and nothing counts it", id, kindOf, kind)
			}
		}
	}
}
