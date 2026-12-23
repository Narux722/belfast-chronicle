package connection

import (
	"errors"
	"fmt"
	"syscall"
	"testing"
)

// TestEngine_Connection_WindowsDrop: a game that drops its connection on Windows
// is one that left, not an error of the server.
func TestEngine_Connection_WindowsDrop(t *testing.T) {
	for _, code := range []syscall.Errno{10053, 10054} {
		if err := fmt.Errorf("read tcp: %w", code); !isClosedConnError(err) {
			t.Errorf("%d isn't taken as a closed connection", code)
		}
	}
	if isClosedConnError(errors.New("anything else")) {
		t.Error("another error is taken as a closed connection")
	}
}
