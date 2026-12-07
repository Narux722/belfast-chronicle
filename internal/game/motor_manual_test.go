package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_Manual_EstadosDerivados: los pasos que son un estado salen del
// comandante: equipo de rareza 3 o más (44) y cualquiera (1060 sin
// plantillas), y un mapa en "Safe" (1025: chapter 101, risk_levels
// [[3,3],[2,2],[1,1],[0,0]], seguro con 3 pasadas).
func TestMotor_Manual_EstadosDerivados(t *testing.T) {
	store := nuevaBase(t)
	commander := nuevoComandante(t, store, time.Now())
	ctx := context.Background()
	q := store.Queries
	antes, _, err := newQuestState(ctx, q, commander.ID).manualGear(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	antesR3, _, _ := newQuestState(ctx, q, commander.ID).manualGear([]uint32{3}, []uint32{0})
	if err := q.AddEquipment(ctx, db.AddEquipmentParams{CommanderID: commander.ID, EquipID: 5, Count: 2}); err != nil {
		t.Fatal(err)
	}
	if err := q.AddEquipment(ctx, db.AddEquipmentParams{CommanderID: commander.ID, EquipID: 2, Count: 1}); err != nil {
		t.Fatal(err)
	}
	s := newQuestState(ctx, q, commander.ID)
	if got, _, err := s.manualGear([]uint32{3}, []uint32{0}); err != nil || got != antesR3+2 {
		t.Errorf("equipo de rareza 3 o más: %d (%d), %v", got, antesR3+2, err)
	}
	if got, _, err := s.manualGear(nil, nil); err != nil || got != antes+3 {
		t.Errorf("equipo cualquiera: %d (%d), %v", got, antes+3, err)
	}
	for _, pasadas := range []uint32{2, 3} {
		if err := q.SaveChapterProgress(ctx, db.SaveChapterProgressParams{CommanderID: commander.ID, ChapterID: 101, Progress: 100, PassCount: pasadas}); err != nil {
			t.Fatal(err)
		}
		s := newQuestState(ctx, q, commander.ID)
		got, _, err := s.manualSafeStages()
		esperado := uint32(0)
		if pasadas >= 3 {
			esperado = 1
		}
		if err != nil || got != esperado {
			t.Errorf("con %d pasadas: %d mapas en Safe (%d), %v", pasadas, got, esperado, err)
		}
	}
}

// TestMotor_Manual_BatallasYDerivados: el jefe META (311) y la diaria de
// Sirena (317) salen de los eventos del motor; una victoria en War Archives
// cuenta 142 y la de un jefe en Clearing Mode 1024; el Extreme Challenge
// cuenta desde el nivel Hard (el segundo del mes).
func TestMotor_Manual_BatallasYDerivados(t *testing.T) {
	for sub, esperado := range map[uint32]uint32{metaSubShowdown: taskSubManualMetaBattle, metaSubPortMission: taskSubManualSirenDaily} {
		if got := manualDerivedEvents(TaskEvent{SubType: sub, Count: 1}); len(got) != 1 || got[0].SubType != esperado {
			t.Errorf("evento %d: %+v (se esperaba %d)", sub, got, esperado)
		}
	}
	var archivo uint32
	for id := range remasterChapters {
		archivo = id
		break
	}
	if archivo == 0 || chapterTemplates[archivo] == nil {
		t.Skip("sin capítulo de War Archives")
	}
	sesion := &chapterSession{template: chapterTemplates[archivo], info: &protobuf.CURRENTCHAPTERINFO{LoopFlag: proto.Uint32(1)}}
	got := manualScenarioEvents(sesion, true)
	if len(got) != 2 || got[0].SubType != taskSubManualArchiveBattle || got[1].SubType != taskSubManualClearingMode {
		t.Errorf("War Archives en Clearing Mode, jefe: %+v", got)
	}
	if got := manualScenarioEvents(sesion, false); len(got) != 1 {
		t.Errorf("sin jefe, solo War Archives: %+v", got)
	}
	niveles := limitChallengeMonths[uint32(serverNow().Month())].Stage
	if len(niveles) >= 2 && (manualHardChallenge(niveles[0]) || !manualHardChallenge(niveles[1])) {
		t.Errorf("Extreme Challenge: Normal %v, Hard %v", manualHardChallenge(niveles[0]), manualHardChallenge(niveles[1]))
	}
}
