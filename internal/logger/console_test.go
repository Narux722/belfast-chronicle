package logger

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"
)

// gate is a terminal that can be stopped, as a selection stops a console.
type gate struct {
	mu      sync.Mutex
	open    sync.Mutex // held while it is stopped
	written bytes.Buffer
}

func (g *gate) Write(text []byte) (int, error) {
	g.open.Lock()
	defer g.open.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.written.Write(text)
}

func (g *gate) text() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.written.String()
}

func TestEngine_Console_WritesEachLineBeforeGoingOn(t *testing.T) {
	out := &gate{}
	c := newConsole(out, time.Minute)
	for _, line := range []string{"one", "two", "three"} {
		c.write(line)
		if !strings.HasSuffix(out.text(), line+"\n") {
			t.Fatalf("after %q the console has %q", line, out.text())
		}
	}
	if out.text() != "one\ntwo\nthree\n" {
		t.Errorf("the console has %q", out.text())
	}
}

func TestEngine_Console_AStoppedOneDoesntStopTheServer(t *testing.T) {
	const wait = 50 * time.Millisecond
	out := &gate{}
	c := newConsole(out, wait)
	c.write("before")
	out.open.Lock()
	start := time.Now()
	c.write("the one that waits")
	var all sync.WaitGroup
	for range 100 {
		all.Go(func() { c.write("not shown") })
	}
	all.Wait()
	if took := time.Since(start); took > 20*wait {
		t.Errorf("101 lines on a stopped console took %v", took)
	}
	out.open.Unlock()
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(out.text(), "the one that waits") && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(wait) // the writer tells it has finished
	c.write("after")
	got := out.text()
	if !strings.Contains(got, "100 lines of the log were not shown here") || !strings.HasSuffix(got, "\nafter\n") || strings.Contains(got, "not shown\n") {
		t.Errorf("the console has %q", got)
	}
}
