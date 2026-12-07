package game

// Ayudas de las pruebas del motor que corren también en el core.

import (
	"context"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// abrirActividad abre una actividad durante la prueba y comprueba su tipo.
func abrirActividad(t *testing.T, id, tipo uint32) activityConfig {
	t.Helper()
	vieja, existia := activityConfigs[id]
	if !existia || vieja.Type != tipo {
		t.Fatalf("%d: %+v, el cliente dice tipo %d", id, vieja.Type, tipo)
	}
	abierta := vieja
	abierta.Time = gamedata.Window{Always: true}
	activityConfigs[id] = abierta
	t.Cleanup(func() { activityConfigs[id] = vieja })
	return abierta
}

func estadoDe(t *testing.T, game *Game, commanderID uint32, config activityConfig) db.CommanderActivity {
	t.Helper()
	state, err := activityState(context.Background(), game.DB.Queries, commanderID, config)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

