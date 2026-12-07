//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_EntrenamientoDeIdolos: la página de PT de Heart-Linking Harmony
// (5308, IdolV3PtPage) entrena sus tres buffs con el cmd 3. El servidor
// rechazaba el cmd y la rotación dejaba buff_time en la fecha de 2024, así que
// el juego escondía los buffs (auditoría estática de las rotaciones, M2).
func TestMotor_EntrenamientoDeIdolos(t *testing.T) {
	const pagina = 5308
	rot := rotacionCon(t, pagina)
	if rot == "" {
		t.Skip("ninguna rotación abre la página 5308")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	config := activityConfigs[pagina]
	row, ok := eventPages().pts[config.ConfigID]
	if !ok {
		t.Fatal("sin la fila de activity_event_pt de 5308")
	}
	now := time.Now()
	if !ptInBuffTime(row, now) {
		t.Fatalf("buff_time %s: la rotación no lo pone en su ventana", row.BuffTime)
	}
	grupos := ptBuffGroups(row)
	if len(grupos) != 3 {
		t.Fatalf("buff_group leído: %v", grupos)
	}
	ctx := context.Background()
	store := nuevaBase(t)
	c := nuevoComandante(t, store, now)
	nivel := func(n int) db.CommanderActivity {
		state, err := activityState(ctx, store.Queries, c.ID, config)
		if err != nil {
			t.Fatal(err)
		}
		state.Data1List = slices.Clone(row.Target[:n])
		if err := store.Queries.SaveActivity(ctx, db.SaveActivityParams(state)); err != nil {
			t.Fatal(err)
		}
		return state
	}
	tx := newTx(ctx, store.Queries, c.ID)
	info := func() *protobuf.ACTIVITYINFO {
		lists, err := activityKeyValues(ctx, store.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		info := &protobuf.ACTIVITYINFO{}
		ptBuffInfo(row, info, lists[pagina])
		return info
	}
	if got := info().Data3List; !slices.Equal(got, []uint32{grupos[0][0], grupos[1][0], grupos[2][0]}) {
		t.Fatalf("buffs al empezar: %v, se esperaba el nivel 1 de cada grupo", got)
	}
	state := nivel(3)
	if _, err := tx.trainPTBuff(config, row, state, 3, grupos[0][1], now); err != nil {
		t.Fatalf("entrenar con el punto 3: %v", err)
	}
	if got := info(); !slices.Equal(got.Data2List, []uint32{3}) || got.Data3List[0] != grupos[0][1] {
		t.Fatalf("después de entrenar: data2_list %v, data3_list %v", got.Data2List, got.Data3List)
	}
	if _, err := tx.trainPTBuff(config, row, state, 3, grupos[1][1], now); err != errPtClaimed {
		t.Errorf("el punto 3 dos veces: %v", err)
	}
	if _, err := tx.trainPTBuff(config, row, state, 6, grupos[1][1], now); err != errPtNotReached {
		t.Errorf("el punto 6 con nivel 3: %v", err)
	}
	state = nivel(6)
	if _, err := tx.trainPTBuff(config, row, state, 6, grupos[1][2], now); err != errPtBuffNext {
		t.Errorf("saltear un nivel: %v", err)
	}
	drops, err := tx.trainPTBuff(config, row, state, 6, grupos[0][2], now)
	if err != nil {
		t.Fatalf("subir al máximo: %v", err)
	}
	if len(drops) != 1 || drops[0].GetId() != 30355 {
		t.Fatalf("el máximo dio %v, se esperaba el ítem 30355 de drop_display", drops)
	}
	if _, err := tx.trainPTBuff(config, row, state, 6, grupos[0][2], now.AddDate(5, 0, 0)); err != errPtBuffTime {
		t.Errorf("después de buff_time: %v", err)
	}
}
