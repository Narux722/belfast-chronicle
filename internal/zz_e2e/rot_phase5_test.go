package e2e

// Rotation test, phase 5: fixes found in the emulator. Old events' bosses
// with loop_flag 1 (oldptboss.go) and "$ maps <n>" (mapevents.go).
// Variables: E2E_ADDR, E2E_DB.

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func TestRotPhase5Loop(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	if cur, ok := Find[*protobuf.SC_13000](burst); ok && cur.GetCurrentChapter().GetId() != 0 {
		t.Logf("chapter in progress %d, loop %d: retreat", cur.GetCurrentChapter().GetId(), cur.GetCurrentChapter().GetLoopFlag())
		fleetCall[*protobuf.SC_13104](t, c, &protobuf.CS_13103{Act: proto.Uint32(0), GroupId: proto.Uint32(0), ActArg_1: proto.Uint32(0), ActArg_2: proto.Uint32(0)}, 300*time.Millisecond)
	}
	ships := fleetGroups(burst)[1].GetShipList()
	for _, ch := range []struct {
		name string
		id   uint32
		loop uint32
	}{{"Snowrealm A1", 1790001, 1}, {"Sea of Stars A1", 1780001, 1}, {"Heart-Linking SP1", 1800001, 0}} {
		m, sortie := fleetSortie(t, c, ch.id, fleetMainFleet(1, ships), 0)
		if m == nil {
			t.Errorf("%s: sortie refused %d", ch.name, sortie.GetResult())
			continue
		}
		got := sortie.GetCurrentChapter().GetLoopFlag()
		t.Logf("%s: loop_flag %d (%d expected)", ch.name, got, ch.loop)
		if got != ch.loop {
			t.Errorf("%s: loop_flag %d", ch.name, got)
		}
		m.clear(1, 15)
		t.Logf("%s: battles %d, boss %v, refusals %v", ch.name, m.battles, m.bossDown, m.refusals)
		if !m.bossDown || len(m.refusals) > 0 {
			t.Errorf("%s: the boss could not be defeated", ch.name)
		}
		m.op(0, 0, 0, 0)
	}
}

func p5Maps(t *testing.T, c *Client, arg string) (uint32, []uint32) {
	t.Helper()
	if err := c.Send(&protobuf.CS_11100{Cmd: proto.String("maps"), Arg1: proto.String(arg)}); err != nil {
		t.Fatal(err)
	}
	msgs := c.Drain(800 * time.Millisecond)
	res := uint32(9999)
	if reply, ok := Find[*protobuf.SC_11101](msgs); ok {
		res = reply.GetResult()
		t.Logf("$ maps %s: result %d msg %q", arg, res, reply.GetMsg())
	}
	var ids []uint32
	if list, ok := Find[*protobuf.SC_11200](msgs); ok {
		for _, a := range list.GetActivityList() {
			ids = append(ids, a.GetId())
		}
	}
	return res, ids
}

func TestRotPhase5Maps(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, _ := fleetRelogin(t, env, 1)
	defer c.Close()
	maps := []uint32{50326, 50327, 50461, 50462, 5301}
	present := func(ids []uint32) []uint32 {
		var out []uint32
		for _, id := range maps {
			if slices.Contains(ids, id) {
				out = append(out, id)
			}
		}
		return out
	}
	res, ids := p5Maps(t, c, "2")
	t.Logf("with $ maps 2: %d activities, maps present %v", len(ids), present(ids))
	if res != 0 || !slices.Equal(present(ids), []uint32{50461, 50462}) {
		t.Errorf("only Snowrealm's maps were expected")
	}
	c.Close()
	c2, burst := fleetRelogin(t, env, 1)
	var relog []uint32
	if list, ok := Find[*protobuf.SC_11200](burst); ok {
		for _, a := range list.GetActivityList() {
			relog = append(relog, a.GetId())
		}
	}
	t.Logf("after logging in again: maps present %v", present(relog))
	if !slices.Equal(present(relog), []uint32{50461, 50462}) {
		t.Errorf("the choice was not saved")
	}
	res, ids = p5Maps(t, c2, "0")
	t.Logf("with $ maps 0: maps present %v", present(ids))
	if res != 0 || len(present(ids)) != 5 {
		t.Errorf("the 5 were expected again")
	}
	bad, _ := p5Maps(t, c2, "9")
	if bad == 0 {
		t.Errorf("$ maps 9 accepted")
	}
	c2.Close()
}
