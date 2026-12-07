package game

// Misiones de Tactical Research META: lo que el cliente no decide y da la
// wiki EN (META Lab, § Tactical Research, débil).

import (
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// TestMotor_Meta_ReglasDeLaWiki: "Every level+ listing requires >level (ie.
// level 100+ is level 101 and higher to count)"; "OpSi victories count for
// all battle tasks"; "Defeat 1 enemy can increment on lost battles, while
// Defeat 1 enemy in Operation Siren cannot".
func TestMotor_Meta_ReglasDeLaWiki(t *testing.T) {
	var lv100, conNave, derrotar, derrotarSirena metaTaskConfig
	var grupo uint32
	for _, c := range metaTaskConfigs() {
		switch {
		case c.SubType == metaSubWinWithShip && c.TargetID == "100" && lv100.SubType == 0:
			lv100 = c
		case c.SubType == metaSubWinWithShip && metaNumber(c.TargetID) == 0 && metaNumber(c.TargetID2) != 0 && conNave.SubType == 0:
			conNave, grupo = c, metaNumber(c.TargetID2)
		case c.SubType == TaskSubDefeatEnemy:
			derrotar = c
		case c.SubType == metaSubSirenKill:
			derrotarSirena = c
		}
	}
	if lv100.SubType == 0 || conNave.SubType == 0 || derrotar.SubType == 0 || derrotarSirena.SubType == 0 {
		t.Fatal("faltan misiones de task_meta_data_template")
	}
	// una nave del grupo de "con X en la flota" (y de la de Lv. 100+)
	var nave db.Ship
	for id := range metaTacticsSkills {
		if shipGroup(id) == grupo {
			nave = db.Ship{ID: 7, TemplateID: id}
		}
	}
	if nave.TemplateID == 0 {
		t.Fatalf("ninguna nave META del grupo %d", grupo)
	}
	lv100.TargetID2 = conNave.TargetID2
	flota := []uint32{nave.ID}

	// "Lv. 100+" es más de 100
	if n := metaTaskFinishes(lv100, TaskEvent{SubType: metaSubWinWithShip, Target: 100, Count: 1, Fleet: flota}, nave); n != 0 {
		t.Errorf("Lv. 100+ contra un enemigo de nivel 100: %d, la wiki dice que pide 101", n)
	}
	if n := metaTaskFinishes(lv100, TaskEvent{SubType: metaSubWinWithShip, Target: 101, Count: 1, Fleet: flota}, nave); n != 1 {
		t.Errorf("Lv. 100+ contra un enemigo de nivel 101: %d, 1", n)
	}
	// una victoria en Sirena cuenta para las misiones de batalla
	for _, e := range sirenMetaEvents(true, 2, 120, flota) {
		if n := metaTaskFinishes(conNave, e, nave); n != 0 {
			conNave.SubType = 0
		}
	}
	if conNave.SubType != 0 {
		t.Error("una victoria en Sirena no cuenta para \"Win 1 battle with X in your fleet\"")
	}
	// las bajas de una batalla perdida: en la campaña cuentan, en Sirena no
	if n := metaTaskFinishes(derrotar, campaignMetaLossEvent(3), nave); n != 3 {
		t.Errorf("3 bajas en una batalla perdida de la campaña: %d, 3", n)
	}
	for _, e := range sirenMetaEvents(false, 3, 120, flota) {
		if n := metaTaskFinishes(derrotarSirena, e, nave); n != 0 {
			t.Errorf("bajas en una batalla perdida de Sirena: %d, 0", n)
		}
	}
	ganada := uint32(0)
	for _, e := range sirenMetaEvents(true, 3, 120, flota) {
		ganada += metaTaskFinishes(derrotarSirena, e, nave)
	}
	if ganada != 3 {
		t.Errorf("3 bajas en una batalla ganada de Sirena: %d, 3", ganada)
	}
}
