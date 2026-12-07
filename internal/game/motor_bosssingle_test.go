package game

// Las etapas de jefe del evento (tipo 111) de r15.

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_BossSingle_Etapas: 51304 pelea sus etapas como batallas de
// actuación (BattleGateRewardPerform): ganar manda cmd 2 con la expedición y
// el cliente la suma a data2_list; la etapa se abre con su pre_chapter
// ganado (IsUnlockByEnemyId); ganar cuenta para las misiones de la etapa
// (sub_type 20 con la expedición como objetivo) y queda al volver a entrar.
func TestOraculo_BossSingle_Etapas(t *testing.T) {
	const act = 51304
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeBossSingle {
		t.Fatalf("51304: %+v, el cliente dice tipo 111", viejo)
	}
	abierta := viejo
	abierta.Time = gamedata.Window{Always: true}
	activityConfigs[act] = abierta
	defer func() { activityConfigs[act] = viejo }()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ganar := func(expedicion uint32) uint32 {
		cliente := clienteFalso(c.ID)
		if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(2), Arg1: proto.Uint32(expedicion)}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_11203](t, cliente, 11203).GetResult()
	}
	if r := ganar(2079002); r == 0 {
		t.Error("ganó STAGE-2 sin ganar STAGE-1")
	}
	if r := ganar(2000001); r == 0 {
		t.Error("ganó una expedición que no es de la página")
	}
	tx, _ := enTx(t, game, c.ID, func(tx *Tx) error { return tx.winBossSingle(abierta, 2079001, time.Now()) })
	if !slices.ContainsFunc(tx.events, func(e TaskEvent) bool { return e.SubType == TaskSubWin && e.Target == 2079001 }) {
		t.Errorf("eventos %+v: falta la victoria con objetivo 2079001 (misión 29065)", tx.events)
	}
	if r := ganar(2079002); r != 0 {
		t.Fatalf("STAGE-2 con STAGE-1 ganada: result %d", r)
	}
	lista, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range lista.GetActivityList() {
		if info.GetId() == act && !slices.Equal(info.GetData2List(), []uint32{2079001, 2079002}) {
			t.Errorf("SC_11200 data2_list %v (2079001 y 2079002)", info.GetData2List())
		}
	}
}
