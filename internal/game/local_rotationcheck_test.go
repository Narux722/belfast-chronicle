//go:build !core

package game

// `events check` sees the activity types the dispatcher
// answers (activityOperation, the dispatcher's own function) and warns of
// the types the client operates with CS_11202 that it doesn't.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// sourceClient is a script of the pinned client's Lua (sourceLuaClient);
// without it, the test is skipped.
func sourceClient(t *testing.T, path string) string {
	t.Helper()
	dir := sourceLuaClient()
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(path)))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("no client Lua %s in %s", path, dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestOracle_EventsCheck_BranchesOfTheClient: the types of
// ActivityOperationCommand's branches [client:
// controller/command/activity/activityoperationcommand.lua, its keys
// [ActivityConst.ACTIVITY_TYPE_*], with the values of
// model/const/activityconst.lua] are all in checkClientOperated.
func TestOracle_EventsCheck_BranchesOfTheClient(t *testing.T) {
	constants := map[string]uint32{}
	for _, m := range regexp.MustCompile(`var_0_0\.(ACTIVITY_TYPE_[A-Z0-9_]+) = (\d+)`).FindAllStringSubmatch(sourceClient(t, "model/const/activityconst.lua.lua"), -1) {
		n, _ := strconv.Atoi(m[2])
		constants[m[1]] = uint32(n)
	}
	command := sourceClient(t, "controller/command/activity/activityoperationcommand.lua.lua")
	var branches []uint32
	for _, m := range regexp.MustCompile(`\[ActivityConst\.(ACTIVITY_TYPE_[A-Z0-9_]+)\]`).FindAllStringSubmatch(command, -1) {
		kind, ok := constants[m[1]]
		if !ok {
			t.Fatalf("%s without a value in activityconst.lua", m[1])
		}
		if !slices.Contains(branches, kind) {
			branches = append(branches, kind)
		}
	}
	if len(branches) != 47 {
		t.Errorf("ActivityOperationCommand branches: %d, the count used to be 47", len(branches))
	}
	for _, kind := range branches {
		if !checkClientOperated[kind] {
			t.Errorf("type %d: the client operates it (ActivityOperationCommand) and the check does not know it", kind)
		}
	}
}

// TestOracle_EventsCheck_OtherSends: the commands that send CS_11202 outside
// ActivityOperationCommand and operate a type of their own are in
// checkClientOperated; among them, the event commissions' one, which sends
// it through EventProxy:SendEventRequest.
func TestOracle_EventsCheck_OtherSends(t *testing.T) {
	collection := sourceClient(t, "controller/command/activity/activitycollectioneventcommand.lua.lua")
	if !regexp.MustCompile(`SendEventRequest\(11202,`).MatchString(collection) || !regexp.MustCompile(`ACTIVITY_TYPE_COLLECTION_EVENT`).MatchString(collection) {
		t.Fatal("activitycollectioneventcommand.lua no longer sends CS_11202 for COLLECTION_EVENT")
	}
	// 29 (Valentine's, ACTIVITY_TYPE_LOVE_LETTER) isn't operated: no client
	// code but its constant names it; its gift comes by mail (valentinemail.go)
	for _, kind := range []uint32{15, 19, 32, 51, 53, 76, 106, 109, 112, 114, 117, 118, 134, 135, 137, 138, 140} {
		if !checkClientOperated[kind] {
			t.Errorf("type %d: missing in checkClientOperated", kind)
		}
	}
}

// TestLocal_EventsCheck_OfTheDispatcher: what the check counts as handled
// comes from the dispatcher (activityOperation); a type the client operates
// and the dispatcher does not handle is "without a handler", even if another
// list names it.
func TestLocal_EventsCheck_OfTheDispatcher(t *testing.T) {
	for kind := uint32(0); kind < 1100; kind++ {
		got := checkServer(kind)
		switch {
		case activityOperation(kind) != nil:
			if got != checkWorks {
				t.Errorf("type %d: the dispatcher handles it and the check says %q", kind, got)
			}
		case checkClientOperated[kind]:
			if got != checkMissing {
				t.Errorf("type %d: the client operates it, the dispatcher does not, and the check says %q", kind, got)
			}
		}
		if checkClientOperated[kind] && checkOtherPackets[kind] {
			t.Errorf("type %d: in checkClientOperated and in checkOtherPackets", kind)
		}
	}
	// the ones the check said were handled without being so; 111 is handled by
	// the dispatcher
	for _, kind := range []uint32{100, 111} {
		if got := checkServer(kind); activityOperation(kind) == nil && got != checkMissing {
			t.Errorf("type %d: %q, it must be %q while the dispatcher does not handle it", kind, got, checkMissing)
		}
	}
	// the UR exchange (115) does not operate: its exchange is a purchase in its shop
	if got := checkServer(115); got != checkPassive {
		t.Errorf("type 115: %q, it must be %q", got, checkPassive)
	}
}
