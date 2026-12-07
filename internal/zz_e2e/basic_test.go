package e2e

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestNewAccountLogin(t *testing.T) {
	addr := os.Getenv("E2E_ADDR")
	if addr == "" {
		t.Skip("E2E_ADDR not set")
	}
	uid := fmt.Sprintf("claude-e2e-%d", time.Now().Unix())
	c, burst, err := NewAccount(addr, uid, "ClaudeQA", 101171)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	t.Logf("commander %d, login burst %d messages: %v", c.CommanderID, len(burst), Names(burst))
	for _, msg := range burst {
		if r, ok := Result(msg); ok && r != 0 {
			t.Errorf("%s result %d", Name(msg), r)
		}
	}
}
