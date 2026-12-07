//go:build !core

package game

// La capa local_town.go.

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Town_Capa: con town.json, mejorar un local que produjo una hora
// cobra antes sus 360.000 de oro (en award_list) y tres burbujas dan 3000 +
// 2700 + 2400; apagada, la mejora no da nada y las burbujas tampoco.
func TestLocal_Town_Capa(t *testing.T) {
	caso := func(t *testing.T, prendida bool) {
		config := abrirPosada(t)
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		enTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 66011, 10000}}))
		})
		s := posadaDe(t, game, c.ID, config)
		s.places[1], s.starts[1] = 2, uint32(time.Now().Add(-time.Hour).Unix())
		enTx(t, game, c.ID, func(tx *Tx) error { return tx.saveTown(config, s) })
		mejora := operarPosada(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(2)})
		if mejora.GetResult() != 0 {
			t.Fatalf("mejorar: result %d", mejora.GetResult())
		}
		cobrado := uint32(0)
		for _, d := range mejora.GetAwardList() {
			cobrado += d.GetNumber()
		}
		if prendida && (cobrado < 359_000 || cobrado > 361_000) {
			t.Errorf("prendida: la mejora cobró %d (unos 360.000)", cobrado)
		}
		if !prendida && cobrado != 0 {
			t.Errorf("apagada: la mejora cobró %d", cobrado)
		}
		tables, _ := townTables()
		want := uint32(0)
		if prendida {
			want = 8100
		}
		if got := localTownBubbleCoins(tables.configs[50434], 3); got != want {
			t.Errorf("tres burbujas: %d, se esperaba %d", got, want)
		}
	}
	t.Run("prendida", func(t *testing.T) { caso(t, true) })
	t.Run("apagada", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"town.json": texto(`{"enabled": false}`)}) {
			return
		}
		caso(t, false)
	})
}

// TestLocal_Town_PosadaDeLaCapa: con town.json como viene, las tres burbujas
// del final dan 3000, 2700 y 2400 de oro.
func TestLocal_Town_PosadaDeLaCapa(t *testing.T) {
	posada(t, 3000+2700+2400)
}

// TestLocal_PuebloDelOeste_Burbujas: con town.json como viene, dos burbujas
// del pueblo del oeste dan 1500 y 1350 lingotes.
func TestLocal_PuebloDelOeste_Burbujas(t *testing.T) {
	if got := localFrontierBubbleIngots(2); got != 1500+1350 {
		t.Errorf("dos burbujas: %d lingotes, se esperaban 2850", got)
	}
}
