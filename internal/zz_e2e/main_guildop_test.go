package e2e

import (
	"os"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func TestMainGuildOperation(t *testing.T) {
	addr, dbPath := os.Getenv("E2E_MAIN_ADDR"), os.Getenv("E2E_MAIN_DB")
	if addr == "" {
		t.Skip()
	}
	c, _, err := LoginCommander(addr, dbPath, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	reply, pushes, err := c.Call(&protobuf.CS_61005{Type: proto.Uint32(0)}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("SC_61006: %s (pushes %v)", prototext.Format(reply), Names(pushes))
	reply, pushes, err = c.Call(&protobuf.CS_61027{Type: proto.Uint32(0)}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("SC_61028: %s (pushes %v)", prototext.Format(reply), Names(pushes))
}
