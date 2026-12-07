//go:build !core

package game

// Capa de Daily Raids: EXP del capitán
// y el motor con C/D.

import (
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Experiencia_CapitanCD: con rango C o D el capitán no gana EXP
// (sin fuente; sin el aviso del log).
func TestMotor_Experiencia_CapitanCD(t *testing.T) {
	var expedition expeditionTemplate
	for _, e := range expeditionTemplates {
		expedition = e
		break
	}
	for _, score := range []uint32{0, scoreC} {
		if got := playerBattleExpBase(expedition, score, 6, 50); got != 0 {
			t.Errorf("rango %d: %d de EXP de capitán, se esperaba 0", score, got)
		}
	}
}

// TestLocal_DailyRaids_EXPCapitan: con commander_exp, una batalla ganada de
// Daily Raids da la EXP de capitán de una batalla de campaña de esa etapa
// (playerBattleExp) y la suma al comandante; apagada, nada.
func TestLocal_DailyRaids_EXPCapitan(t *testing.T) {
	ids := make([]uint32, 0, len(dailyStages))
	for id := range dailyStages {
		if _, ok := expeditionTemplates[id]; ok {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("ninguna etapa de Daily Raids con expedición")
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	expedition := expeditionTemplates[ids[0]]
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	for _, prendida := range []bool{true, false} {
		if err := conConfig(t, dailyRaidsPlusFile, conCampos(t, dailyRaidsPlusFile, map[string]any{"commander_exp": prendida}), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		antes, err := game.DB.GetCommander(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		reply := &protobuf.SC_40004{}
		enTx(t, game, c.ID, func(tx *Tx) error {
			return localDailyRaidCommanderExp(tx, reply, expedition, scoreS, 6)
		})
		despues, err := game.DB.GetCommander(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		ganada := uint64(despues.Level)<<32 | uint64(despues.Exp)
		previa := uint64(antes.Level)<<32 | uint64(antes.Exp)
		if !prendida {
			if reply.PlayerExp != nil || ganada != previa {
				t.Errorf("apagada: player_exp %v, el comandante cambió", reply.PlayerExp)
			}
			continue
		}
		espera := playerBattleExp(expedition, scoreS, 6, antes.Level)
		if espera == 0 || reply.GetPlayerExp() != espera {
			t.Errorf("prendida: player_exp %d, una batalla de campaña da %d", reply.GetPlayerExp(), espera)
		}
		if ganada <= previa {
			t.Error("prendida: el comandante no ganó EXP")
		}
	}
}
