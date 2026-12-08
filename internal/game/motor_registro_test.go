package game

import (
	"context"
	"strconv"
	"testing"
	"time"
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
