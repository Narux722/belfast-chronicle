package e2e

// Rotation test, phase 3: with r04 active in a copy, "$ pack <id>" buys an
// event gem pack (60751, 880 gems) and a real-money pack of the same day
// (148, free), and both arrive by mail. Variables: E2E_ADDR, E2E_DB.

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func p3Pack(t *testing.T, c *Client, id string) *protobuf.SC_11101 {
	t.Helper()
	reply, pushes := fleetCall[*protobuf.SC_11101](t, c, &protobuf.CS_11100{Cmd: proto.String("pack"), Arg1: proto.String(id)}, 400*time.Millisecond)
	t.Logf("$ pack %s: result %d msg %q pushes %v", id, reply.GetResult(), reply.GetMsg(), Names(pushes))
	return reply
}

func p3Mails(burst []proto.Message) int {
	if list, ok := Find[*protobuf.SC_30001](burst); ok {
		return int(list.GetUnreadNumber())
	}
	return -1
}

func TestRotPhase3(t *testing.T) {
	env := fleetEnvOrSkip(t)
	c, burst := fleetRelogin(t, env, 1)
	defer c.Close()
	res := fleetResources(burst)
	t.Logf("before: gems %d (paid %d), unread mails %d", res[14], res[4], p3Mails(burst))
	if r := p3Pack(t, c, "60751").GetResult(); r != 0 {
		t.Errorf("$ pack 60751 refused")
	}
	if r := p3Pack(t, c, "148").GetResult(); r != 0 {
		t.Errorf("$ pack 148 refused")
	}
	if r := p3Pack(t, c, "999999").GetResult(); r == 0 {
		t.Errorf("$ pack of a nonexistent id accepted")
	}
	c.Close()
	c2, burst2 := fleetRelogin(t, env, 1)
	defer c2.Close()
	res2 := fleetResources(burst2)
	t.Logf("after: gems %d (paid %d), unread mails %d", res2[14], res2[4], p3Mails(burst2))
	if res[14]+res[4]-res2[14]-res2[4] != 880 {
		t.Errorf("spending 880 gems was expected, %d were spent", int(res[14]+res[4])-int(res2[14]+res2[4]))
	}
}
