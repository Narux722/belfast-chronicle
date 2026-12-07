//go:build !core

package game

import (
	"slices"
	"testing"
)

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
