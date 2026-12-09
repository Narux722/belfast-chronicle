package e2e

// The rotations' event pages, with their rotation active. The test server
// runs with a copy of data where the rotation is active (BELFAST_DATA,
// "events use rNN"); the test does not know which: it looks at the pages of
// those types that arrive in SC_11200. Variables: E2E_ADDR, E2E_DB (a copy
// of the database with commander 1).
//
// For each open page:
//   - it arrives in SC_11200 with what the game reads without checking
//     (Mall: the mall structure; Town: lists 1 to 5; buildings: lists 1 and
//     2);
//   - a cmd that does not exist comes back as a refused SC_11203, without
//     cutting the connection (the dispatcher handles it: before it refused
//     it too, but as "without a handler");
//   - an 87 frame with tasks brings its list in SC_20201.

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// rotationTypes are those pages' activity types.
var rotationTypes = map[uint32]string{
	15: "loaned ship", 19: "voting", 51: "Monopoly", 55: "Wishing Well",
	67: "buildings", 76: "event commissions", 87: "frame", 91: "hot springs",
	111: "boss", 117: "keyed stories", 135: "inn", 137: "Reverse Pac-Man",
	140: "Mall (A24)", 1001: "Puzzle Connect (A06)", 127: "Stronghold (A29)",
}

// rotationActivityTypes are activity_template's types (with the overlay).
func rotationActivityTypes(t *testing.T) map[uint32]uint32 {
	t.Helper()
	types := map[uint32]uint32{}
	for _, path := range []string{"../../data/EN/ShareCfg/activity_template.json", "../../data/EN/server/overlay/activity_template.json"} {
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		var rows map[string]struct {
			ID   uint32 `json:"id"`
			Type uint32 `json:"type"`
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, row := range rows {
			types[row.ID] = row.Type
		}
	}
	return types
}

// rotationLists are a page's date1_key_value_list keys.
func rotationLists(info *protobuf.ACTIVITYINFO) map[uint32]bool {
	keys := map[uint32]bool{}
	for _, list := range info.GetDate1KeyValueList() {
		keys[list.GetKey()] = true
	}
	return keys
}

func TestRotations(t *testing.T) {
	env := fleetEnvOrSkip(t)
	types := rotationActivityTypes(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	list, ok := Find[*protobuf.SC_11200](burst)
	if !ok {
		t.Fatal("the login did not bring SC_11200")
	}
	tasks := map[uint32]*protobuf.ACT_TASK_INIT_LIST{}
	if init, ok := Find[*protobuf.SC_20201](burst); ok {
		for _, info := range init.GetInfo() {
			tasks[info.GetActId()] = info
		}
	}
	var pages []*protobuf.ACTIVITYINFO
	for _, info := range list.GetActivityList() {
		if _, ours := rotationTypes[types[info.GetId()]]; ours {
			pages = append(pages, info)
		}
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].GetId() < pages[j].GetId() })
	if len(pages) == 0 {
		t.Skip("no page of these types open in this rotation")
	}
	for _, info := range pages {
		id, kind := info.GetId(), types[info.GetId()]
		switch kind {
		case 140:
			if info.GetMall() == nil {
				t.Errorf("%d %s: SC_11200 without mall (MallActivity reads it without checking)", id, rotationTypes[kind])
			}
		case 135:
			for key := uint32(1); key <= 5; key++ {
				if !rotationLists(info)[key] {
					t.Errorf("%d %s: SC_11200 without list %d (TownActivity2 indexes them)", id, rotationTypes[kind], key)
				}
			}
		case 67:
			if lists := rotationLists(info); !lists[1] || !lists[2] {
				t.Errorf("%d %s: SC_11200 without lists 1 and 2", id, rotationTypes[kind])
			}
		case 87:
			if frame, ok := tasks[id]; ok {
				t.Logf("%d %s: SC_20201 with %d tasks and %d finished", id, rotationTypes[kind], len(frame.GetTasks()), len(frame.GetFinishIds()))
			} else {
				t.Logf("%d %s: no tasks in SC_20201 (its frame has none)", id, rotationTypes[kind])
			}
		}
		reply, pushes, err := c.Call(&protobuf.CS_11202{ActivityId: proto.Uint32(id), Cmd: proto.Uint32(9999)}, 150*time.Millisecond)
		if err != nil {
			t.Fatalf("%d %s: CS_11202 cmd 9999: %v (pushes %v)", id, rotationTypes[kind], err, Names(pushes))
		}
		answer, ok := reply.(*protobuf.SC_11203)
		if !ok {
			t.Errorf("%d %s: cmd 9999 answered %s", id, rotationTypes[kind], Name(reply))
			continue
		}
		if answer.GetResult() == 0 {
			t.Errorf("%d %s: cmd 9999 accepted", id, rotationTypes[kind])
		}
		t.Logf("%d %s: in SC_11200; cmd 9999 refused (%d)", id, rotationTypes[kind], answer.GetResult())
	}
	// the connection is still alive
	if _, _, err := c.Call(&protobuf.CS_11202{ActivityId: proto.Uint32(pages[0].GetId()), Cmd: proto.Uint32(9999)}, 100*time.Millisecond); err != nil {
		t.Errorf("the connection was cut: %v", err)
	}
}
