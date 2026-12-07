package game

import (
	"testing"
)

// TestMotor_Isla_CambiosDeNPC: de un conjunto de personajes de evento al
// siguiente salen las altas (2), los cambios de objeto (1) y las bajas (3).
func TestMotor_Isla_CambiosDeNPC(t *testing.T) {
	antes := map[uint32]uint32{10: 100, 20: 200}
	despues := map[uint32]uint32{20: 201, 30: 300}
	got := islandNpcChanges(antes, despues)
	esperado := [][3]uint32{{islandNpcUpdate, 20, 201}, {islandNpcAdd, 30, 300}, {islandNpcDel, 10, 100}}
	if len(got) != len(esperado) {
		t.Fatalf("cambios: %v", got)
	}
	for i, e := range esperado {
		if got[i].GetType() != e[0] || got[i].GetId() != e[1] || got[i].GetObjectId() != e[2] {
			t.Errorf("cambio %d: %v, se esperaba %v", i, got[i], e)
		}
	}
	if len(islandNpcChanges(antes, antes)) != 0 {
		t.Errorf("sin cambios no se avisa nada")
	}
}
