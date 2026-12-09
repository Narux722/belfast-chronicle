//go:build !core

package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotation_StagesOfBoss: From Zero to Hero's stages (5260, r05)
// have their expedition (table_overrides.json, the 2024 EN snapshot: client
// 9.3.397 has them with 0) and are open in the rotation's window
// (local_rotation.go bossStages). Without that the game said "This event has
// ended" at every stronghold.
func TestLocal_Rotation_StagesOfBoss(t *testing.T) {
	rot := rotationWith(t, 5260)
	if rot == "" {
		t.Skip("no rotation opens 5260")
	}
	if !withRotationActive(t, rot) {
		return
	}
	config, ok := activityConfigs[5260]
	if !ok {
		t.Fatal("no activity 5260")
	}
	stages := gamedata.IDs(config.ConfigData)
	if len(stages) != 5 {
		t.Fatalf("stages of 5260: %v", stages)
	}
	now := time.Now()
	for _, id := range stages {
		stage, ok := bossSingleEnemies()[id]
		switch {
		case !ok:
			t.Errorf("stage %d is not in activity_single_enemy", id)
		case stage.ExpeditionID == 0:
			t.Errorf("stage %d still has no expedition", id)
		case !expeditionKnown(stage.ExpeditionID):
			t.Errorf("stage %d points to expedition %d, which does not exist", id, stage.ExpeditionID)
		case !stage.Time.Open(now):
			t.Errorf("stage %d is not open in the rotation: %+v", id, stage.Time)
		}
	}
}

func expeditionKnown(id uint32) bool {
	_, ok := expeditionTemplates[id]
	return ok
}

// TestLocal_Rotation_WindowOfBossOfEvent: the game lets Spring Festive
// Fiasco's boss battles (5178, r05) start only inside
// activity_event_worldboss time (checkBattleTimeInBossAct); the rotation
// puts it in its window (it was 2024-01-30 to 02-21).
func TestLocal_Rotation_WindowOfBossOfEvent(t *testing.T) {
	rot := rotationWith(t, 5178)
	if rot == "" {
		t.Skip("no rotation opens 5178")
	}
	if !withRotationActive(t, rot) {
		return
	}
	rows, err := gamedata.Table[struct {
		Time gamedata.Window `json:"time"`
	}]("activity_event_worldboss")
	if err != nil {
		t.Fatal(err)
	}
	row, ok := rows[activityConfigs[5178].ConfigID]
	if !ok {
		t.Fatalf("no row %d of activity_event_worldboss", activityConfigs[5178].ConfigID)
	}
	if !row.Time.Open(time.Now()) {
		t.Errorf("the boss's battle window is not open: %+v", row.Time)
	}
}

// TestLocal_TicketsOfExchangeOfShops: the event shops of h03 (50807) and h04
// (4930) sell 70219 and 70145, which client 9.3.397 does not have; the rows
// come back through table_overrides.json, with their ship selection.
func TestLocal_TicketsOfExchangeOfShops(t *testing.T) {
	for _, id := range []uint32{70219, 70145} {
		if !itemExists(id) {
			t.Errorf("item %d is not in item_data_statistics", id)
		}
	}
}

// TestLocal_ShopOfDivergentChessboard: shop 30252 (h01) has its 18 items
// (table_overrides.json, the 2021 EN snapshot; client 9.3.397 does not have
// them).
func TestLocal_ShopOfDivergentChessboard(t *testing.T) {
	n := 0
	for _, goods := range eventPages().goods {
		if goods.Activity == 30252 {
			n++
		}
	}
	if n != 18 {
		t.Errorf("shop 30252 has %d items, expected 18", n)
	}
}
