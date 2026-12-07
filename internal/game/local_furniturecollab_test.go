//go:build !core

package game

import (
	"testing"
	"time"
)

// TestLocal_MueblesDeColaboracion: con table_overrides.json (time "always" y
// collaboration_furniture_time vacío) los muebles de colaboración se venden,
// como el resto (antes, la fecha de colaboración ya no igualaba a time y
// Furniture:inTime / price los rechazaba: "Unable to purchase this
// decoration at this time", 765 Production).
func TestLocal_MueblesDeColaboracion(t *testing.T) {
	goods, ok := furnitureShop[236]
	if !ok {
		t.Skip("sin la fila 236 de furniture_shop_template")
	}
	if _, ok := goods.price(ResourceGem, time.Now()); !ok && goods.GemPrice > 0 {
		t.Errorf("el mueble de colaboración 236 no se vende: collaboration %s, time %s", goods.CollaborationTime, goods.RawTime)
	}
	if _, ok := goods.price(ResourceDormMoney, time.Now()); !ok && goods.DormIconPrice > 0 {
		t.Errorf("el mueble de colaboración 236 no se vende con monedas del dormitorio")
	}
}
