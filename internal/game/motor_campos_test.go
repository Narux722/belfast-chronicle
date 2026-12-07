package game

// Los ticks de los campos de oro y petróleo.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Campos_Tick: los ticks van cada 20 minutos desde el registro, y
// en cada uno el servidor manda SC_11004 con lo que los campos produjeron.
func TestMotor_Campos_Tick(t *testing.T) {
	registro := time.Date(2026, 12, 1, 10, 7, 30, 0, time.UTC).Unix()
	for _, caso := range []struct {
		ahora  time.Time
		espera time.Time
	}{
		{time.Unix(registro, 0), time.Unix(registro+1200, 0)},
		{time.Unix(registro+1199, 0), time.Unix(registro+1200, 0)},
		{time.Unix(registro+1200, 0), time.Unix(registro+2400, 0)},
		{time.Unix(registro+5000, 0), time.Unix(registro+6000, 0)},
	} {
		if got := nextFieldTick(registro, caso.ahora); !got.Equal(caso.espera) {
			t.Errorf("después de %v: %v, se esperaba %v", caso.ahora.Sub(time.Unix(registro, 0)), got.Sub(time.Unix(registro, 0)), caso.espera.Sub(time.Unix(registro, 0)))
		}
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now().Add(-2*time.Hour))
	client := clienteFalso(c.ID)
	if err := game.pushFieldTick(client); err != nil {
		t.Fatal(err)
	}
	msg := primero[*protobuf.SC_11004](t, client, 11004)
	campos := map[uint32]uint32{}
	for _, r := range msg.GetResourceList() {
		campos[r.GetType()] = r.GetNum()
	}
	if campos[ResourceOilField] == 0 || campos[ResourceGoldField] == 0 {
		t.Errorf("dos horas después del registro, campos %v: tendrían que haber producido", campos)
	}
}
