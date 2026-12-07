//go:build !core

package game

import (
	"testing"
)

// TestLocal_Mall_Tirada: apagada la capa, el Mall no da atributos (cmd 8).
func TestLocal_Mall_Tirada(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"mall.json": texto(`{"enabled": false}`)}) {
		return
	}
	if _, ok := localMallStaffAttrs([][]uint32{{1, 2}}); ok {
		t.Error("tiró atributos apagada")
	}
}
