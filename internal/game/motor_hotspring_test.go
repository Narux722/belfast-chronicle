package game

// Las aguas termales del evento (tipo 91).

import (
	"context"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// abrirTermas abre 6030 durante la prueba.
func abrirTermas(t *testing.T) activityConfig {
	t.Helper()
	const act = 6030
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeHotSpring {
		t.Fatalf("6030: %+v, el cliente dice tipo 91", viejo)
	}
	abierta := viejo
	abierta.Time = gamedata.Window{Always: true}
	activityConfigs[act] = abierta
	t.Cleanup(func() { activityConfigs[act] = viejo })
	return abierta
}

func termasDe(t *testing.T, game *Game, commanderID uint32, config activityConfig) db.CommanderActivity {
	t.Helper()
	state, err := activityState(context.Background(), game.DB.Queries, commanderID, config)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// TestOraculo_Termas_Monedas: un drop del ítem virtual 24 de la pileta (Hot
// Springs Pass 65749, link_id 6030) suma a su data2 si está abierta
// (drop.lua); cerrada, queda como ítem virtual, como antes.
func TestOraculo_Termas_Monedas(t *testing.T) {
	if hotSpringCoins()[65749] != 6030 {
		t.Fatalf("65749: %d, el cliente dice link_id 6030 (virtual_type 24)", hotSpringCoins()[65749])
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65749, 2}})) })
	config := abrirTermas(t)
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65749, 3}})) })
	if s := termasDe(t, game, c.ID, config); s.Data2 != 3 {
		t.Errorf("data2 %d (las 3 que cayeron con la pileta abierta)", s.Data2)
	}
}

