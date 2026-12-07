//go:build !core

package game

import (
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_ConfianzaDeLasPaginasDeOtrasRotaciones (capa
// npc_trust.json): las páginas de Trust de r01, r02, r06, r09 y h04 ("Clear
// Main Campaign stages after Chapter 3 ... to earn Trust") cobran en el jefe
// de la campaña desde el capítulo 3 mientras están abiertas; antes quedaban en 0.
func TestLocal_ConfianzaDeLasPaginasDeOtrasRotaciones(t *testing.T) {
	plantilla := chapterTemplates[301]
	if plantilla == nil || len(plantilla.bosses) == 0 {
		t.Fatal("3-1 sin jefe")
	}
	jefe := plantilla.bosses[0]
	paginas := eventPages()
	for _, id := range []uint32{5321, 5885, 5362, 5909, 5986, 4742, 4726} {
		config := abrirActividad(t, id, activityTypePTBuff)
		pt := paginas.pts[config.ConfigID].Pt
		drops := npcTrustDropsFor(npcTrustSettings(), plantilla, jefe, true, nil, nil, time.Now())
		if !slices.ContainsFunc(drops, func(d *protobuf.DROPINFO) bool { return d.GetId() == pt && d.GetNumber() > 0 }) {
			t.Errorf("página %d (PT %d): el jefe de 3-1 da %v", id, pt, drops)
		}
	}
}

// TestLocal_TiendaDelEventoPorLaMonedaDeSusArticulos (capa
// local_mapeventsall.go): las tiendas de los Archivos de Guerra (1000002 a
// 1000122) no traen config_client.pt_id; lo que cobran sale de sus artículos
// (activity_shop_template), como GetShopActivityByRes del cliente. Con dos
// tiendas en el grupo (r09: 1000082 y la de la villa, 5967), local_event.shop
// era 0.
func TestLocal_TiendaDelEventoPorLaMonedaDeSusArticulos(t *testing.T) {
	pts := eventLinkPTs()
	for tienda, moneda := range map[uint32]uint32{1000082: 221011, 1000002: 221001, 5967: 66005, 50330: 607, 5245: 399} {
		if !slices.Contains(pts.shops[tienda], moneda) {
			t.Errorf("tienda %d: cobra %v, falta %d", tienda, pts.shops[tienda], moneda)
		}
	}
	if pts.pages[1000081] != 221011 {
		t.Errorf("página 1000081: PT %d", pts.pages[1000081])
	}
}
