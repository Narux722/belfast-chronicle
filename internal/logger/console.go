package logger

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// consoleWait is how long a line waits for the console before the server goes
// on without it.
const consoleWait = time.Second

// console writes the log's lines to a terminal that may stop taking them: a
// click inside a Windows console selects text, and until the selection ends
// nothing that writes to it comes back. Whoever logs (a request, the loop that
// accepts connections) would stay there with it.
//
// A line is written before write returns, as if there was nothing in between.
// Only when one doesn't come back within wait is the console taken as stopped:
// the next ones are counted and not waited for, until it moves again.
type console struct {
	out     io.Writer
	wait    time.Duration
	mu      sync.Mutex
	lines   chan string
	written chan struct{}
	stopped bool // the writer is still inside a write
	missed  int  // the lines it didn't get meanwhile
}

func newConsole(out io.Writer, wait time.Duration) *console {
	c := &console{out: out, wait: wait, lines: make(chan string), written: make(chan struct{}, 1)}
	go func() {
		for line := range c.lines {
			fmt.Fprintln(c.out, line)
			c.written <- struct{}{}
		}
	}()
	return c
}

func (c *console) write(line string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		select {
		case <-c.written:
			c.stopped = false
		default:
			c.missed++
			return
		}
	}
	if c.missed > 0 {
		line = fmt.Sprintf("(the console was stopped, by a selection in its window: %d lines of the log were not shown here)\n%s", c.missed, line)
		c.missed = 0
	}
	c.lines <- line // the writer is waiting for one
	late := time.NewTimer(c.wait)
	defer late.Stop()
	select {
	case <-c.written:
	case <-late.C:
		c.stopped = true
	}
}

var terminal = sync.OnceValue(func() *console { return newConsole(os.Stdout, consoleWait) })
