package e2e

// Events and activities QA. Helpers with the ev prefix so they do not clash
// with the package's other tests. Variables: E2E_ADDR (test server), E2E_DB
// (a copy of the database it uses), E2E_OUT (output folder for the JSON
// files).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

type evEnv struct {
	addr, db, out string
}

func evSetup(t *testing.T) evEnv {
	t.Helper()
	env := evEnv{os.Getenv("E2E_ADDR"), os.Getenv("E2E_DB"), os.Getenv("E2E_OUT")}
	if env.addr == "" || env.db == "" {
		t.Skip("E2E_ADDR / E2E_DB not set")
	}
	if env.out == "" {
		env.out = os.TempDir()
	}
	return env
}

// evJSON is msg as protojson (one line).
func evJSON(msg proto.Message) string {
	if msg == nil {
		return "null"
	}
	b, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(msg)
	if err != nil {
		return fmt.Sprintf("<%v>", err)
	}
	return string(b)
}

// evDump writes msgs as a JSON array of {name, msg} to out/file.
func evDump(t *testing.T, env evEnv, file string, msgs []proto.Message) {
	t.Helper()
	var parts []string
	for _, m := range msgs {
		parts = append(parts, fmt.Sprintf("{\"name\":%q,\"msg\":%s}", Name(m), evJSON(m)))
	}
	data := "[" + strings.Join(parts, ",\n") + "]"
	if err := os.WriteFile(filepath.Join(env.out, file), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// evOp sends CS_11202 and returns SC_11203 and the pushes.
func evOp(t *testing.T, c *Client, act, cmd, arg1, arg2 uint32, argList []uint32) (*protobuf.SC_11203, []proto.Message) {
	t.Helper()
	req := &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2), ArgList: argList}
	reply, pushes, err := c.Call(req, 300*time.Millisecond)
	if err != nil {
		t.Fatalf("CS_11202 act %d cmd %d: %v", act, cmd, err)
	}
	return reply.(*protobuf.SC_11203), pushes
}

// evRecord is one check line for the report.
type evRecord struct {
	Flow, Sent, Want, Got, Status string
}

// evLog collects check lines.
type evLog struct {
	t    *testing.T
	recs []evRecord
}

// check records a check: ok tells whether got matches want; when it doesn't,
// the test fails.
func (l *evLog) check(flow, sent, want, got string, ok bool) bool {
	status := "OK"
	if !ok {
		status = "FAIL"
	}
	l.recs = append(l.recs, evRecord{flow, sent, want, got, status})
	line := fmt.Sprintf("[%s] %s | sent %s | want %s | got %s", status, flow, sent, want, got)
	if !ok {
		l.t.Error(line)
		return false
	}
	l.t.Log(line)
	return true
}

// note records an informative line (INFO), or a check that could not be made
// (NOT TESTED).
func (l *evLog) note(flow, sent, want, got, status string) {
	l.recs = append(l.recs, evRecord{flow, sent, want, got, status})
	l.t.Logf("[%s] %s | sent %s | want %s | got %s", status, flow, sent, want, got)
}

func (l *evLog) write(env evEnv, file string) {
	b, _ := json.MarshalIndent(l.recs, "", " ")
	if err := os.WriteFile(filepath.Join(env.out, file), b, 0o644); err != nil {
		l.t.Fatal(err)
	}
}

// evDrops is a short form of a drop list.
func evDrops(drops []*protobuf.DROPINFO) string {
	var parts []string
	for _, d := range drops {
		parts = append(parts, fmt.Sprintf("[%d,%d,%d]", d.GetType(), d.GetId(), d.GetNumber()))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// evActivity is activity id in an SC_11200 of msgs.
// evOpen is ActivityOpen.
func evOpen(msgs []proto.Message, id uint32) bool {
	return ActivityOpen(msgs, id)
}

func evActivity(msgs []proto.Message, id uint32) *protobuf.ACTIVITYINFO {
	for _, m := range msgs {
		if list, ok := m.(*protobuf.SC_11200); ok {
			for _, a := range list.GetActivityList() {
				if a.GetId() == id {
					return a
				}
			}
		}
	}
	return nil
}

// evTaskProgress is task id's progress in the SC_20201 of msgs (-1 absent,
// -2 finished).
func evTaskProgress(msgs []proto.Message, act, task uint32) int {
	for _, m := range msgs {
		if list, ok := m.(*protobuf.SC_20201); ok {
			for _, a := range list.GetInfo() {
				if a.GetActId() != act {
					continue
				}
				for _, id := range a.GetFinishIds() {
					if id == task {
						return -2
					}
				}
				for _, tk := range a.GetTasks() {
					if tk.GetId() == task {
						return int(tk.GetProgress())
					}
				}
			}
		}
	}
	return -1
}

// evPushNames lists the pushes' names in a compact string.
func evPushNames(msgs []proto.Message) string {
	return strings.Join(Names(msgs), ",")
}

// evClaimTasks sends CS_20205 for act's tasks and returns its reply.
func evClaimTasks(t *testing.T, c *Client, act uint32, tasks ...uint32) (*protobuf.SC_20206, []proto.Message) {
	t.Helper()
	reply, pushes, err := c.Call(&protobuf.CS_20205{ActId: proto.Uint32(act), TaskIds: tasks}, 300*time.Millisecond)
	if err != nil {
		t.Fatalf("CS_20205 %d %v: %v", act, tasks, err)
	}
	return reply.(*protobuf.SC_20206), pushes
}
