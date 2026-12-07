//go:build !core

package game

import (
	"testing"
)

// TestLocal_Mapa_SinCajas: con map_boxes.json apagado no aparece ninguna caja.
func TestLocal_Mapa_SinCajas(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"map_boxes.json": texto(`{"enabled": false}`)}) {
		return
	}
	for _, cell := range newChapter(chapterTemplates[102], sortieFleets{}, 0).GetCellList() {
		if cell.GetItemType() == attachBox {
			t.Fatalf("caja en %v con la opción apagada", cell.GetPos())
		}
	}
}

// TestLocal_Mapa_CajasDeLaCapa: con map_boxes.json como viene, las cajas que
// elige la capa salen de la lista de su casilla o de su etapa, son de un tipo
// que el motor abre y los cofres dan lo suyo (300 de oro el Supply Chest 3,
// un pack de equipo el Gear Chest 102).
func TestLocal_Mapa_CajasDeLaCapa(t *testing.T) {
	cajasPorOleada(t)
	abrirCajas(t)
}
