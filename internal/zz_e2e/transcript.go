package e2e

// Transcripts: with E2E_TRANSCRIPT=<dir>
// every connection writes what it sends and receives to
// <dir>/<test>-<n>.jsonl, one message a line, so two runs can be compared
// message by message. <test>
// is the Test function that dialed (from the call stack), n the connection's
// number within it. Without the variable nothing is written and nothing
// changes.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

var (
	transcriptMu    sync.Mutex
	transcriptConns = map[string]int{}
	transcriptJSON  = protojson.MarshalOptions{UseProtoNames: true}
)

// transcript is one connection's transcript file.
type transcript struct {
	mu   sync.Mutex
	file *os.File
}

// testName is the name of the Test function in the call stack.
func testName() string {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		frame, more := frames.Next()
		name := frame.Function[strings.LastIndex(frame.Function, ".")+1:]
		if strings.HasPrefix(name, "Test") {
			return name
		}
		if !more {
			return "sin-prueba"
		}
	}
}

// newTranscript opens the next transcript of the running test, nil without
// E2E_TRANSCRIPT.
func newTranscript() *transcript {
	dir := os.Getenv("E2E_TRANSCRIPT")
	if dir == "" {
		return nil
	}
	name := testName()
	transcriptMu.Lock()
	transcriptConns[name]++
	n := transcriptConns[name]
	transcriptMu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	file, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%d.jsonl", name, n)))
	if err != nil {
		return nil
	}
	return &transcript{file: file}
}

// write records msg; dir is "cs" (sent) or "sc" (received).
func (t *transcript) write(dir string, msg proto.Message) {
	if t == nil || msg == nil {
		return
	}
	raw, err := transcriptJSON.Marshal(msg)
	if err != nil {
		return
	}
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil {
		return
	}
	name := string(msg.ProtoReflect().Descriptor().Name())
	line, _ := json.Marshal(struct {
		Dir  string          `json:"dir"`
		Name string          `json:"name"`
		Msg  json.RawMessage `json:"msg"`
	}{dir, name, compact.Bytes()})
	t.mu.Lock()
	defer t.mu.Unlock()
	t.file.Write(append(line, '\n'))
}

// close closes the file.
func (t *transcript) close() {
	if t != nil {
		t.file.Close()
	}
}
