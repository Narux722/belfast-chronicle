//go:build !core

package game

import (
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Tienda_PackDelPaseDeLaRotacion: el pack que desbloquea la línea
// de pago de un pase que la rotación abre se vende aunque su fecha quede
// fuera del período de la rotación; los de otros pases, no.
func TestLocal_Tienda_PackDelPaseDeLaRotacion(t *testing.T) {
	rotacion := gamedata.RotationEntry{ID: "h04", Events: []gamedata.RotationEvent{
		{Name: "a", Activities: []uint32{4747, 7001}},
		{Name: "b", Activities: []uint32{30321}},
	}}
	packs := map[uint32]passPack{1000: {activity: 7001}, 1005: {activity: 7006}, 1016: {activity: 7017}}
	if got := rotationPassPacks(rotacion, packs); !slices.Equal(got, []uint32{1000}) {
		t.Fatalf("packs de los pases de la rotación: %v, quería [1000]", got)
	}
	if got := rotationPassPacks(gamedata.RotationEntry{}, packs); len(got) != 0 {
		t.Fatalf("sin actividades no hay packs: %v", got)
	}
}
