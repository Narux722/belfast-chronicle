//go:build !core

package game

import (
	"testing"
)

// TestLocal_Mall_Roll: with the layer off, the Mall gives no attributes (cmd 8).
func TestLocal_Mall_Roll(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"mall.json": text(`{"enabled": false}`)}) {
		return
	}
	if _, ok := localMallStaffAttrs([][]uint32{{1, 2}}); ok {
		t.Error("it rolled attributes while off")
	}
}
