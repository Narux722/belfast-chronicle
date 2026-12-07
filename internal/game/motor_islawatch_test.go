package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Isla_AvisaElPrecioDelDia: con el dueño en la isla, cuando
// empieza un día de mercado el servidor saca el precio nuevo y lo manda
// (SC_21242), una sola vez.
func TestMotor_Isla_AvisaElPrecioDelDia(t *testing.T) {
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	client := clienteFalso(commander.ID)
	ahora := serverNow()
	watch := &islandWatch{tradeDay: islandTradeDay(ahora).Add(-day).Unix()}
	if err := game.islandWatchTick(client, watch, ahora); err != nil {
		t.Fatal(err)
	}
	var precios []*protobuf.SC_21242
	for _, e := range enviados(t, client) {
		if msg, ok := e.Msg.(*protobuf.SC_21242); ok {
			precios = append(precios, msg)
		}
	}
	fin := uint32(islandTradeDay(ahora).Add(day).Unix())
	if len(precios) != 1 || precios[0].GetIslandId() != commander.ID || precios[0].GetTodayPrice().GetTimestamp() != fin || precios[0].GetTodayPrice().GetPrice() == 0 {
		t.Fatalf("avisos de precio: %v (fin del día %d)", precios, fin)
	}
	if watch.tradeDay != islandTradeDay(ahora).Unix() {
		t.Errorf("el vigilante no recuerda el día avisado")
	}
	otro := clienteFalso(commander.ID)
	if err := game.islandWatchTick(otro, watch, ahora); err != nil {
		t.Fatal(err)
	}
	for _, e := range enviados(t, otro) {
		if _, ok := e.Msg.(*protobuf.SC_21242); ok {
			t.Errorf("el mismo día se avisó dos veces")
		}
	}
}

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
