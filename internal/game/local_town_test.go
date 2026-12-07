//go:build !core

package game

// La capa local_town.go.

import (
	"testing"
)

// TestLocal_Town_PosadaDeLaCapa: con town.json como viene, las tres burbujas
// del final dan 3000, 2700 y 2400 de oro.
func TestLocal_Town_PosadaDeLaCapa(t *testing.T) {
	posada(t, 3000+2700+2400)
}

