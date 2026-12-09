package e2e

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// Request times, for performance work: with E2E_TIMES set to a file, every
// Call adds a line to it, "CS_<id> <microseconds>", from the request sent to
// its reply read. Runs of the same tests against two builds of the server
// then give each request's time with one and the other.
var times struct {
	once sync.Once
	mu   sync.Mutex
	file *os.File
}

func timed(id int, elapsed time.Duration) {
	times.once.Do(func() {
		if path := os.Getenv("E2E_TIMES"); path != "" {
			times.file, _ = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		}
	})
	if times.file == nil {
		return
	}
	times.mu.Lock()
	defer times.mu.Unlock()
	fmt.Fprintf(times.file, "CS_%d %d\n", id, elapsed.Microseconds())
}
