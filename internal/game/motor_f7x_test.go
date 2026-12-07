package game

// Los tipos de actividad de las rotaciones que el servidor no
// atendía.

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_DosEventosJuntos: lo que el juego pide para una sola actividad de
// un tipo cuando una rotacion abre dos. Misiones al azar (110):
// el pedido de una sortea las de todas. Catch-up de investigacion (69): los
// planos van a la de id mas bajo que no este completa.
func TestMotor_DosEventosJuntos(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	// dos eventos con misiones al azar
	var azar []activityConfig
	for _, id := range slices.Sorted(maps.Keys(randomDailyPools())) {
		if len(randomDailyPools()[id]) > 0 && activityConfigs[id].Type == activityTypeRandomDailyTask && len(azar) < 2 {
			azar = append(azar, abrirActividad(t, id, activityTypeRandomDailyTask))
		}
	}
	if len(azar) < 2 {
		t.Fatalf("hacen falta dos actividades de misiones al azar con lista: %d", len(azar))
	}
	var avisos []proto.Message
	tx, _ := enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.drawRandomDailies(azar[0], 1, time.Now())
		avisos = tx.pushesAfterReply
		return err
	})
	_ = tx
	for _, config := range azar {
		if s := estadoDe(t, game, c.ID, config); s.Data1 == 0 {
			t.Errorf("las misiones al azar de %d no se sortearon", config.ID)
		}
	}
	otra := false
	for _, m := range avisos {
		if push, ok := m.(*protobuf.SC_11201); ok && push.GetActivityInfo().GetId() == azar[1].ID {
			otra = true
		}
	}
	if !otra {
		t.Errorf("no aviso la otra actividad de misiones al azar (%d)", azar[1].ID)
	}
	// dos catch-up de investigacion
	actos := blueprintCatchupActs()
	var ids []uint32
	for _, id := range slices.Sorted(maps.Keys(actos)) {
		if len(ids) < 2 {
			abrirActividad(t, id, activityTypeBlueprintCatchup)
			ids = append(ids, id)
		}
	}
	if len(ids) < 2 {
		t.Fatalf("hacen falta dos catch-up: %v", ids)
	}
	dar := func(n uint32) []*protobuf.DROPINFO {
		var drops []*protobuf.DROPINFO
		enTx(t, game, c.ID, func(tx *Tx) (err error) {
			drops, err = tx.researchActivityCatchupDrop(n, time.Now())
			return err
		})
		return drops
	}
	primero, segundo := actos[ids[0]], actos[ids[1]]
	if d := dar(primero.max); len(d) != 1 || d[0].GetId() != primero.item || d[0].GetNumber() != primero.max {
		t.Fatalf("planos del primer catch-up: %v", d)
	}
	if d := dar(2); len(d) != 1 || d[0].GetId() != segundo.item || d[0].GetNumber() != 2 {
		t.Fatalf("con el primero completo, los planos van al segundo: %v", d)
	}
	if s := estadoDe(t, game, c.ID, activityConfigs[ids[1]]); s.Data1 != 2 {
		t.Errorf("data1 del segundo catch-up: %d", s.Data1)
	}
}

