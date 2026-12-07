//go:build !core

package game

// La capa de client-tables.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_ClientTables_PrayPool: con un Wishing Well abierto, client-tables
// apunta activity_const.ACTIVITY_PRAY_POOL a esa actividad (el
// juego 9.3.397 solo abre la 51151, que ninguna tabla tiene); sin
// uno, no toca la fila.
func TestLocal_ClientTables_PrayPool(t *testing.T) {
	ahora := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	fila := func() any {
		return ClientDerived(ahora)["activity_const"]["ACTIVITY_PRAY_POOL"]["act_id"]
	}
	if openPrayActivity(ahora) == 0 && fila() != nil {
		t.Errorf("sin Wishing Well abierto, ACTIVITY_PRAY_POOL = %v", fila())
	}
	const act = 30409
	// los otros Wishing Well que la rotación activa tenga abiertos (5010 en la
	// línea cronológica), cerrados mientras dura la prueba
	for id, config := range activityConfigs {
		if config.Type == activityTypeBuildPray && id != act {
			cerrado := config
			cerrado.Time = gamedata.Window{}
			activityConfigs[id] = cerrado
			defer func() { activityConfigs[id] = config }()
		}
	}
	viejo := activityConfigs[act]
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeBuildPray, Time: gamedata.Window{Always: true}}
	defer func() { activityConfigs[act] = viejo }()
	if got := fila(); got != uint32(act) {
		t.Errorf("con 30409 abierta, ACTIVITY_PRAY_POOL = %v", got)
	}
}
