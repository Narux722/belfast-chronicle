//go:build !core

package game

import "testing"

// TestLocal_Rotacion_LasComprasDePacksNoSonDeLaRanura: lo que se compra en
// la tienda es del comandante, no de la rotación. Al dejar una rotación no se
// guarda aparte ni se quita, así que un pack comprado sigue comprado en otra
// rotación y al volver.
func TestLocal_Rotacion_LasComprasDePacksNoSonDeLaRanura(t *testing.T) {
	for _, tabla := range rotationSlotTables {
		switch tabla.table {
		case "commander_shop_purchases", "commander_shop_group_purchases":
			t.Errorf("%s está entre las tablas que se guardan por rotación: una compra se perdería al cambiar", tabla.table)
		}
	}
}
