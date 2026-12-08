package game

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOraculo_Registro_SistemasDeSalida: los sistemas cuyas batallas el
// servidor cuenta como salidas son los que el cliente cuenta
// (battle_cost_template.attack_count 1), y el ejercicio es el único con 2.
func TestOraculo_Registro_SistemasDeSalida(t *testing.T) {
	cliente := tablaCliente(t, "battle_cost_template")
	if len(cliente) == 0 {
		t.Fatal("tabla del cliente vacía")
	}
	vistos := 0
	for id, fila := range cliente {
		row, _ := fila.(map[string]any)
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil || row == nil {
			continue
		}
		vistos++
		cuenta, _ := row["attack_count"].(float64)
		if got := sortieSystems[uint32(n)]; got != (cuenta == 1) {
			t.Errorf("sistema %d: attack_count %v en el cliente, salida %v en el servidor", n, cuenta, got)
		}
		if (cuenta == 2) != (uint32(n) == systemDuel) {
			t.Errorf("sistema %d: attack_count %v, el ejercicio es el sistema %d", n, cuenta, systemDuel)
		}
	}
	if vistos < 20 {
		t.Fatalf("solo %d filas de battle_cost_template", vistos)
	}
}

// TestMotor_Registro_Perfil: lo que el perfil cuenta. Una salida ganada y una
// perdida, una batalla de un sistema que no es salida (Operation Siren), dos
// ejercicios (uno ganado), dos comisiones y una de evento (que el cliente no
// cuenta), y el rango más alto, que no baja.
func TestMotor_Registro_Perfil(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()

	if got := sortieEvents(systemWorld, true); got != nil {
		t.Fatalf("Operation Siren no es una salida: %v", got)
	}
	enTx(t, game, commander.ID, func(tx *Tx) error {
		tx.event(sortieEvents(systemScenario, true)...)
		tx.event(sortieEvents(systemRoutine, false)...)
		tx.event(sortieEvents(systemWorld, true)...)
		tx.event(TaskEvent{SubType: TaskSubExercise, Target: exerciseTaskWin, Count: 1})
		tx.event(TaskEvent{SubType: TaskSubExercise, Count: 1})
		tx.event(TaskEvent{SubType: TaskSubCommission, Count: 1}, TaskEvent{SubType: TaskSubCommission, Count: 1})
		// una comisión de evento cuenta para las misiones, no para el perfil
		tx.event(TaskEvent{SubType: TaskSubCommission, Count: 1}, TaskEvent{SubType: taskSubEventCommission, Target: 7, Count: 1})
		return tx.recordBestRank(5)
	})
	enTx(t, game, commander.ID, func(tx *Tx) error { return tx.recordBestRank(3) })

	record, err := commanderBattleRecord(ctx, game.DB.Queries, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := (battleRecord{sorties: 2, sortieWins: 1, exercises: 2, exerciseWins: 1, commissions: 2, bestRank: 5}); record != want {
		t.Fatalf("registro: %+v, quería %+v", record, want)
	}

	info, err := game.playerInfo(ctx, commander, nil)
	if err != nil {
		t.Fatal(err)
	}
	if info.GetAttackCount() != 2 || info.GetWinCount() != 1 || info.GetPvpAttackCount() != 2 || info.GetPvpWinCount() != 1 ||
		info.GetCollectAttackCount() != 2 || info.GetMaxRank() != 5 {
		t.Fatalf("SC_11003: salidas %d/%d, ejercicios %d/%d, comisiones %d, rango %d", info.GetAttackCount(), info.GetWinCount(),
			info.GetPvpAttackCount(), info.GetPvpWinCount(), info.GetCollectAttackCount(), info.GetMaxRank())
	}
	card, err := game.detailInfo(ctx, commander)
	if err != nil {
		t.Fatal(err)
	}
	if card.GetAttackCount() != 2 || card.GetWinCount() != 1 || card.GetPvpAttackCount() != 2 || card.GetPvpWinCount() != 1 || card.GetCollectAttackCount() != 2 {
		t.Fatalf("DETAIL_INFO: %v", card)
	}
}

// TestMotor_Registro_SinHistoria: un comandante que no peleó tiene todo en 0
// y el rango más bajo.
func TestMotor_Registro_SinHistoria(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	record, err := commanderBattleRecord(context.Background(), game.DB.Queries, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := (battleRecord{bestRank: 1}); record != want {
		t.Fatalf("registro: %+v, quería %+v", record, want)
	}
}

// TestMotor_Registro_BatallaDeMapa: una batalla de campaña ganada, peleada
// por el camino real (CS_40001 y CS_40003), suma una salida y una victoria
// al perfil, hace avanzar la medalla de victorias y le da a la facción de
// las naves la EXP que ganaron, tengan las estrellas que tengan (una Laffey
// de tres estrellas: no es la plantilla de la primera).
func TestMotor_Registro_BatallaDeMapa(t *testing.T) {
	ctx := context.Background()
	const laffeyTresEstrellas = 101173
	if _, primera := shipTemplates[laffeyTresEstrellas]; primera || shipTemplateOf(laffeyTresEstrellas).Nationality != 1 {
		t.Fatalf("la plantilla %d tenía que ser una Laffey (Eagle Union) de más de una estrella", laffeyTresEstrellas)
	}
	game, cid, flota := salidaDePrueba(t, 102, []uint32{laffeyTresEstrellas, 101171}, 0)
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	var objetivo *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			objetivo = cell
			break
		}
	}
	if objetivo == nil {
		t.Fatal("1-2 sin enemigos")
	}
	session.info.MainGroupList[0].Pos = cellPos(objetivo.GetPos().GetRow(), objetivo.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	client := clienteFalso(cid)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: objetivo.ItemId, ShipIdList: flota}); err != nil {
		t.Fatal(err)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range flota {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
	}
	client = clienteFalso(cid)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: objetivo.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	reply := primero[*protobuf.SC_40004](t, client, 40004)
	if reply.GetResult() != 0 || len(reply.GetShipExpList()) != len(flota) {
		t.Fatalf("CS_40003: result %d, %d naves con EXP", reply.GetResult(), len(reply.GetShipExpList()))
	}
	ganada := uint32(0)
	for _, nave := range reply.GetShipExpList() {
		ganada += nave.GetExp()
	}

	record, err := commanderBattleRecord(ctx, game.DB.Queries, cid)
	if err != nil {
		t.Fatal(err)
	}
	if record.sorties != 1 || record.sortieWins != 1 {
		t.Errorf("perfil después de una batalla ganada: %d salidas, %d victorias", record.sorties, record.sortieWins)
	}
	if got := progresoMedalla(t, game, cid, medallaVictorias); got != 1 {
		t.Errorf("medalla de victorias: %d, quería 1", got)
	}
	eagleUnion := nationExpMedals()[1]
	if len(eagleUnion) == 0 {
		t.Fatal("sin medalla de facción de Eagle Union")
	}
	if got := progresoMedalla(t, game, cid, eagleUnion[0][1]); ganada == 0 || got != ganada {
		t.Errorf("EXP de Eagle Union en su medalla: %d; las naves ganaron %d", got, ganada)
	}
}
