package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Isla_TiendasDeSemillas (logcat del
// 2026-12-06): la página de tiendas de la isla pide cada tienda en su fecha
// (IslandShopAgency:GetNewOrOverdueShopIds) y las de semillas de Sweetscent
// Orchard y Newsprout Nursery (10112 y 10113) se rechazaban porque piden las
// habilidades 404 y 405, que nada daba; sus lugares están abiertos desde el
// inicio. Ahora la isla tiene desde el inicio las habilidades de tienda
// (tipo 4) y las tres tiendas de semillas abren.
func TestMotor_Isla_TiendasDeSemillas(t *testing.T) {
	game := nuevoJuego(t)
	com := nuevoComandante(t, game.DB, time.Now())
	tx := newTx(context.Background(), game.DB.Queries, com.ID)
	state, err := tx.island()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{10111, 10112, 10113} {
		if !state.islandShopOpen(id, time.Now()) {
			t.Errorf("la tienda de semillas %d no abre", id)
		}
	}
}

// TestMotor_Isla_RestauranteConBuffs (auditoría de buffs del 2026-12-06):
// el precio de un plato suma los buffs de precio de venta de los asistentes
// (Sales Boost: +5 % en los restaurantes que lista), como el juego en su
// estimación; vencido o en otro restaurante, nada.
func TestMotor_Isla_RestauranteConBuffs(t *testing.T) {
	game := nuevoJuego(t)
	com := nuevoComandante(t, game.DB, time.Now())
	tx := newTx(context.Background(), game.DB.Queries, com.ID)
	state, err := tx.island()
	if err != nil {
		t.Fatal(err)
	}
	ahora := time.Now()
	asistente := &protobuf.PB_ISLAND_SHIP{Id: proto.Uint32(1), BuffList: []*protobuf.PB_ISLAND_BUFF{{Id: proto.Uint32(5), StartTime: proto.Uint32(uint32(ahora.Unix()))}}}
	if got := state.restaurantPricePercent([]*protobuf.PB_ISLAND_SHIP{asistente}, 601, ahora); got != 5 {
		t.Errorf("restaurante 601 con Sales Boost: %v %%, se esperaba 5", got)
	}
	if got := state.restaurantPricePercent([]*protobuf.PB_ISLAND_SHIP{asistente}, 999, ahora); got != 0 {
		t.Errorf("otro restaurante: %v", got)
	}
	if got := state.restaurantPricePercent([]*protobuf.PB_ISLAND_SHIP{asistente}, 601, ahora.Add(9*time.Hour)); got != 0 {
		t.Errorf("Sales Boost vencido: %v", got)
	}
}
