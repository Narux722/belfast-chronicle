package game

// Oráculo de la estrella 6 "Clear with a Full Combo".

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// comboCliente es AchieveType6 de chapterleveldata.lua: count = combo si no
// hubo batallas D ni C, si no 0; se cumple con count >= num.
func comboCliente(historial map[uint32]uint32, combo, num uint32) bool {
	count := uint32(0)
	if historial[scoreD]+historial[scoreC] == 0 {
		count = combo
	}
	return count >= num
}

// TestOraculo_Estrellas_FullCombo: la estrella 6 se cumple como dice
// el cliente: sin batallas D ni C en la salida y con el combo en su N; una
// batalla C la pierde aunque el combo vuelva a subir. Las notas se guardan en
// battle_statistics (scoreHistory) y la apertura del submarino también
// cuenta (writeBack).
func TestOraculo_Estrellas_FullCombo(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"chapter_stars.json": texto(`{"enabled": true, "all_stars_on_win": false}`)}) {
		return
	}
	var etapa, num uint32
	posicion := -1
	for id, rules := range chapterStarRules() {
		for i, rule := range rules {
			if rule[0] == starFullCombo && chapterTemplates[id] != nil && (etapa == 0 || id < etapa) {
				etapa, num, posicion = id, rule[1], i
			}
		}
	}
	if posicion < 0 {
		t.Fatal("ninguna etapa con la estrella 6")
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	ctx := context.Background()
	jugar := func(notas []uint32) bool {
		session := &chapterSession{template: chapterTemplates[etapa]}
		session.info = newChapter(session.template, sortieFleets{}, 0)
		for _, nota := range notas {
			session.recordBattleScore(nota)
			if nota > scoreC {
				session.info.ContinuousKillCount = proto.Uint32(session.info.GetContinuousKillCount() + 1)
			} else {
				session.info.ContinuousKillCount = proto.Uint32(0)
			}
		}
		historial := strategyList(session.info.GetBattleStatistics())
		want := comboCliente(historial, session.info.GetContinuousKillCount(), num)
		progress := db.ChapterProgress{CommanderID: c.ID, ChapterID: etapa}
		if _, err := recordChapterStars(ctx, game.DB.Queries, c.ID, session, &progress); err != nil {
			t.Fatal(err)
		}
		got := [3]uint32{progress.KillBossCount, progress.KillEnemyCount, progress.TakeBoxCount}[posicion] >= num
		if got != want {
			t.Errorf("%d notas %v: estrella 6 %v, el cliente %v", etapa, notas, got, want)
		}
		return got
	}
	todas := func(n uint32, nota uint32) []uint32 {
		var l []uint32
		for range n {
			l = append(l, nota)
		}
		return l
	}
	if !jugar(todas(num, scoreS)) {
		t.Errorf("%d: %d victorias S sin C ni D no dieron la estrella", etapa, num)
	}
	if jugar(todas(num-1, scoreA)) {
		t.Errorf("%d: un combo de %d dio la estrella (pide %d)", etapa, num-1, num)
	}
	if jugar(append([]uint32{scoreC}, todas(num+2, scoreS)...)) {
		t.Errorf("%d: con una batalla C la estrella se dio igual", etapa)
	}

	// la apertura del submarino también cuenta (writeBack, UpdateComboHistory)
	session := &chapterSession{template: chapterTemplates[1601]}
	session.info = newChapter(session.template, sortieFleets{
		main:    []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
		support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{2}}}},
	}, 0)
	session.subStrike(scoreC)
	if strategyList(session.info.GetBattleStatistics())[scoreC] != 1 || session.info.GetContinuousKillCount() != 0 {
		t.Errorf("apertura C: battle_statistics %v, combo %d", session.info.GetBattleStatistics(), session.info.GetContinuousKillCount())
	}
	session.subStrike(scoreS)
	if strategyList(session.info.GetBattleStatistics())[scoreS] != 1 || session.info.GetContinuousKillCount() != 1 {
		t.Errorf("apertura S: battle_statistics %v, combo %d", session.info.GetBattleStatistics(), session.info.GetContinuousKillCount())
	}
}
