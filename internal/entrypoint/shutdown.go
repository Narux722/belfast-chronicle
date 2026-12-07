package entrypoint

import (
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
)

// stopWait is how long a stop waits for the requests being handled. A
// closed console gives a Windows process about five seconds.
const stopWait = 4 * time.Second

// stopSignals are what asks the server to stop: Ctrl-C, and SIGTERM, which
// on Windows is also a closed console, a logoff or a shutdown.
var stopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

// stop ends the server in order when it is asked to: no new connections,
// the requests being handled finish, every client is told why (reason) and
// the database is left in one file. A second signal doesn't wait for any of
// it.
func stop(server *connection.Server, store *db.Store, signals <-chan os.Signal, reason uint8) {
	go func() {
		<-signals
		os.Exit(1)
	}()
	logger.LogEvent("Server", "Stop", "stopping: no new connections, waiting for the requests being handled", logger.LOG_LEVEL_INFO)
	if server.Shutdown(reason, stopWait) {
		logger.LogEvent("Server", "Stop", fmt.Sprintf("a request was still being handled after %s: it is cut", stopWait), logger.LOG_LEVEL_WARN)
	}
	busy, err := store.Close()
	switch {
	case err != nil:
		logger.LogEvent("Server", "Stop", "closing the database: "+err.Error(), logger.LOG_LEVEL_ERROR)
	case busy:
		logger.LogEvent("Server", "Stop", "database closed with part of its write-ahead log: something was still using it", logger.LOG_LEVEL_WARN)
	default:
		logger.LogEvent("Server", "Stop", "database closed, in one file", logger.LOG_LEVEL_INFO)
	}
}
