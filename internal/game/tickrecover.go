package game

import (
	"fmt"
	"runtime/debug"

	"github.com/ggmolly/belfast/internal/logger"
)

// recoverTick logs a panic of a background tick or timer, with its stack,
// and lets the server go on: a panic in a goroutine without recover ends the
// whole program, and a tick or a timer has no client to close instead. It is
// the first deferred call of the tick or the timer's function.
func recoverTick(scope string) {
	if recovered := recover(); recovered != nil {
		logger.LogEvent(scope, "Panic", fmt.Sprintf("%v\n%s", recovered, debug.Stack()), logger.LOG_LEVEL_ERROR)
	}
}
