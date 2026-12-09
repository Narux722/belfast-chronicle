package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_Manual_PurchasesByShop: a CS_16001 purchase counts for the
// Manual step of its shop: the Supply Shop (150), the merit one (155), the
// Free Supplies Pack (154, with its id) and the Siren vouchers shop (314).
func TestEngine_Manual_PurchasesByShop(t *testing.T) {
	cases := map[uint32]TaskEvent{
		21001: {SubType: taskSubManualSupplyShop},
		23001: {SubType: taskSubManualMeritShop},
		60000: {SubType: taskSubManualFreePack, Target: 60000},
	}
	for id, expected := range cases {
		got := manualShopEvents(id)
		if len(got) != 1 || got[0].SubType != expected.SubType || got[0].Target != expected.Target {
			t.Errorf("purchase %d: %+v, expected %+v", id, got, expected)
		}
	}
	for id, goods := range shopTemplate {
		if worldShopGenre(goods.Genre) {
			if got := manualShopEvents(id); len(got) != 1 || got[0].SubType != taskSubManualSirenExchange {
				t.Errorf("vouchers shop %d: %+v", id, got)
			}
			break
		}
	}
	if got := manualDerivedEvents(TaskEvent{SubType: metaSubSirenWin, Count: 1}); len(got) != 1 || got[0].SubType != taskSubManualSirenBattle {
		t.Errorf("a victory in Siren: %+v", got)
	}
}

// TestEngine_Manual_DerivedStates: the steps that are a state come from the
// commander: gear of rarity 3 or more (44) and any (1060 without templates),
// and a map at "Safe" (1025: chapter 101, risk_levels
// [[3,3],[2,2],[1,1],[0,0]], safe with 3 passes).
func TestEngine_Manual_DerivedStates(t *testing.T) {
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	q := store.Queries
	before, _, err := newQuestState(ctx, q, commander.ID).manualGear(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	beforeR3, _, _ := newQuestState(ctx, q, commander.ID).manualGear([]uint32{3}, []uint32{0})
	if err := q.AddEquipment(ctx, db.AddEquipmentParams{CommanderID: commander.ID, EquipID: 5, Count: 2}); err != nil {
		t.Fatal(err)
	}
	if err := q.AddEquipment(ctx, db.AddEquipmentParams{CommanderID: commander.ID, EquipID: 2, Count: 1}); err != nil {
		t.Fatal(err)
	}
	s := newQuestState(ctx, q, commander.ID)
	if got, _, err := s.manualGear([]uint32{3}, []uint32{0}); err != nil || got != beforeR3+2 {
		t.Errorf("gear of rarity 3 or more: %d (%d), %v", got, beforeR3+2, err)
	}
	if got, _, err := s.manualGear(nil, nil); err != nil || got != before+3 {
		t.Errorf("any gear: %d (%d), %v", got, before+3, err)
	}
	for _, passes := range []uint32{2, 3} {
		if err := q.SaveChapterProgress(ctx, db.SaveChapterProgressParams{CommanderID: commander.ID, ChapterID: 101, Progress: 100, PassCount: passes}); err != nil {
			t.Fatal(err)
		}
		s := newQuestState(ctx, q, commander.ID)
		got, _, err := s.manualSafeStages()
		expected := uint32(0)
		if passes >= 3 {
			expected = 1
		}
		if err != nil || got != expected {
			t.Errorf("with %d passes: %d maps at Safe (%d), %v", passes, got, expected, err)
		}
	}
}

// TestEngine_Manual_BattlesDerivedAnd: the META boss (311) and the Siren
// daily (317) come from the engine's events; a victory in War Archives
// counts 142 and that of a boss in Clearing Mode 1024; the Extreme Challenge
// counts from the Hard level (the month's second).
func TestEngine_Manual_BattlesDerivedAnd(t *testing.T) {
	for sub, expected := range map[uint32]uint32{metaSubShowdown: taskSubManualMetaBattle, metaSubPortMission: taskSubManualSirenDaily} {
		if got := manualDerivedEvents(TaskEvent{SubType: sub, Count: 1}); len(got) != 1 || got[0].SubType != expected {
			t.Errorf("event %d: %+v (expected %d)", sub, got, expected)
		}
	}
	var file uint32
	for id := range remasterChapters {
		file = id
		break
	}
	if file == 0 || chapterTemplates[file] == nil {
		t.Skip("no War Archives chapter")
	}
	session := &chapterSession{template: chapterTemplates[file], info: &protobuf.CURRENTCHAPTERINFO{LoopFlag: proto.Uint32(1)}}
	got := manualScenarioEvents(session, true)
	if len(got) != 2 || got[0].SubType != taskSubManualArchiveBattle || got[1].SubType != taskSubManualClearingMode {
		t.Errorf("War Archives in Clearing Mode, boss: %+v", got)
	}
	if got := manualScenarioEvents(session, false); len(got) != 1 {
		t.Errorf("without a boss, only War Archives: %+v", got)
	}
	levels := limitChallengeMonths[uint32(serverNow().Month())].Stage
	if len(levels) >= 2 && (manualHardChallenge(levels[0]) || !manualHardChallenge(levels[1])) {
		t.Errorf("Extreme Challenge: Normal %v, Hard %v", manualHardChallenge(levels[0]), manualHardChallenge(levels[1]))
	}
}
