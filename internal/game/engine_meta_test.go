package game

// Tactical Research META missions: what the client does not decide and the
// EN wiki gives (META Lab, § Tactical Research, weak).

import (
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_Meta_RulesOfWiki: "Every level+ listing requires >level (ie.
// level 100+ is level 101 and higher to count)"; "OpSi victories count for
// all battle tasks"; "Defeat 1 enemy can increment on lost battles, while
// Defeat 1 enemy in Operation Siren cannot".
func TestEngine_Meta_RulesOfWiki(t *testing.T) {
	var lv100, withShip, defeat, defeatSiren metaTaskConfig
	var group uint32
	for _, c := range metaTaskConfigs() {
		switch {
		case c.SubType == metaSubWinWithShip && c.TargetID == "100" && lv100.SubType == 0:
			lv100 = c
		case c.SubType == metaSubWinWithShip && metaNumber(c.TargetID) == 0 && metaNumber(c.TargetID2) != 0 && withShip.SubType == 0:
			withShip, group = c, metaNumber(c.TargetID2)
		case c.SubType == TaskSubDefeatEnemy:
			defeat = c
		case c.SubType == metaSubSirenKill:
			defeatSiren = c
		}
	}
	if lv100.SubType == 0 || withShip.SubType == 0 || defeat.SubType == 0 || defeatSiren.SubType == 0 {
		t.Fatal("task_meta_data_template missions are missing")
	}
	// a ship of the "with X in the fleet" group (and of the Lv. 100+ one)
	var ship db.Ship
	for id := range metaTacticsSkills {
		if shipGroup(id) == group {
			ship = db.Ship{ID: 7, TemplateID: id}
		}
	}
	if ship.TemplateID == 0 {
		t.Fatalf("no META ship of group %d", group)
	}
	lv100.TargetID2 = withShip.TargetID2
	fleet := []uint32{ship.ID}

	// "Lv. 100+" is more than 100
	if n := metaTaskFinishes(lv100, TaskEvent{SubType: metaSubWinWithShip, Target: 100, Count: 1, Fleet: fleet}, ship); n != 0 {
		t.Errorf("Lv. 100+ against a level 100 enemy: %d, the wiki says it asks for 101", n)
	}
	if n := metaTaskFinishes(lv100, TaskEvent{SubType: metaSubWinWithShip, Target: 101, Count: 1, Fleet: fleet}, ship); n != 1 {
		t.Errorf("Lv. 100+ against a level 101 enemy: %d, 1", n)
	}
	// a victory in Siren counts for the battle missions
	for _, e := range sirenMetaEvents(true, 2, 120, fleet) {
		if n := metaTaskFinishes(withShip, e, ship); n != 0 {
			withShip.SubType = 0
		}
	}
	if withShip.SubType != 0 {
		t.Error("a victory in Siren does not count for \"Win 1 battle with X in your fleet\"")
	}
	// the kills of a lost battle: in the campaign they count, in Siren they do not
	if n := metaTaskFinishes(defeat, campaignMetaLossEvent(3), ship); n != 3 {
		t.Errorf("3 kills in a lost campaign battle: %d, 3", n)
	}
	for _, e := range sirenMetaEvents(false, 3, 120, fleet) {
		if n := metaTaskFinishes(defeatSiren, e, ship); n != 0 {
			t.Errorf("kills in a lost Siren battle: %d, 0", n)
		}
	}
	won := uint32(0)
	for _, e := range sirenMetaEvents(true, 3, 120, fleet) {
		won += metaTaskFinishes(defeatSiren, e, ship)
	}
	if won != 3 {
		t.Errorf("3 kills in a won Siren battle: %d, 3", won)
	}
}
