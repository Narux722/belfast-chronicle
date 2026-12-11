package game

// Oracles and tests of the map's encounters.

import (
	"context"
	"math"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// rateAmbushClient is Chapter:getAmbushRate ported from chapterleveldata.lua
// on the client's row.
func rateAmbushClient(theRow map[string]any, recon, reduction float64, steps, row, column int) float64 {
	ratio, _ := theRow["investigation_ratio"].(float64)
	term := ratio / (ratio + recon) / 4
	extraCell, extraStage := 0.0, 0.0
	for _, e := range listLua(theRow["ambush_ratio_extra"]) {
		v := listLua(e)
		switch len(v) {
		case 1:
			extraStage = v[0].(float64) / 10000
		case 3:
			if int(v[0].(float64)) == row && int(v[1].(float64)) == column {
				extraCell = v[2].(float64) / 10000
			}
		}
	}
	extra := extraCell + extraStage
	rate := 0.05 + term*math.Max(float64(steps-1), 0) + extra
	if extra == 0 {
		rate -= reduction
	}
	return math.Min(math.Max(rate, 0), 1)
}

// TestOracle_Map_RateAmbush: the rate of each cell of each stage with
// encounters is the client's getAmbushRate, with different recons, steps and
// gear reduction (1-1: only (4,3), safe).
func TestOracle_Map_RateAmbush(t *testing.T) {
	chapters := tableClient(t, "chapter_template")
	checked := 0
	for _, id := range numericKeys(chapters) {
		template := chapterTemplates[uint32(id)]
		theRow := chapters[strconv.Itoa(id)].(map[string]any)
		if template == nil || !template.isAmbush {
			continue
		}
		session := &chapterSession{template: template}
		for _, grid := range template.grids {
			for _, recon := range []float64{0, 40, 160} {
				for _, steps := range []int{0, 1, 3, 8} {
					for _, reduction := range []float64{0, 0.05} {
						got := session.ambushRate(groupRecon{afloat: recon, ambushReduce: reduction}, uint32(steps), grid.row, grid.column)
						want := rateAmbushClient(theRow, recon, reduction, steps, int(grid.row), int(grid.column))
						if math.Abs(got-want) > 1e-9 {
							t.Fatalf("%d (%d,%d) recon %v steps %d red %v: %v, the client %v", id, grid.row, grid.column, recon, steps, reduction, got, want)
						}
					}
				}
			}
		}
		checked++
	}
	if checked < 100 {
		t.Errorf("only %d stages with ambushes", checked)
	}
	s := &chapterSession{template: chapterTemplates[101]}
	if s.ambushRate(groupRecon{}, 0, 4, 3) != 1 || s.ambushRate(groupRecon{}, 5, 4, 4) != 0 {
		t.Errorf("1-1: (4,3) %v (safe), (4,4) %v (never)", s.ambushRate(groupRecon{}, 0, 4, 3), s.ambushRate(groupRecon{}, 5, 4, 4))
	}
}

// TestOracle_Map_SkillOfCat: what a cat adds to an attribute is the client's
// getAbilitysAddition: its skills at its level (updateAbilitys) by
// commander_attribute_template's rates, in commander_form's formula; it adds
// nothing to evasion (it has no rate).
func TestOracle_Map_SkillOfCat(t *testing.T) {
	gameset := tableClient(t, "gameset")
	attributes := tableClient(t, "commander_attribute_template")
	data := tableClient(t, "commander_data_template")
	g := func(k string) float64 { return number(t, gameset[k], "key_value") }
	checked := 0
	for _, id := range numericKeys(data) {
		row := data[strconv.Itoa(id)].(map[string]any)
		for _, level := range []uint32{1, 15, 30} {
			cat := db.Meowfficer{TemplateID: uint32(id), Level: level}
			var skills [3]float64
			for i, field := range []string{"command_value", "tactic_value", "support_value"} {
				v := number(t, row, field)
				skills[i] = math.Floor(v + v*float64(level-1)*g("commander_grow_form_a")/g("commander_grow_form_b"))
			}
			for _, attr := range []string{"air", "dodge"} {
				adds := 0.0
				for i, aid := range []string{"101", "102", "103"} {
					if r, ok := attributes[aid].(map[string]any)["rate_"+attr].(float64); ok && r/10000 > 0 {
						adds += skills[i] * r / 10000
					}
				}
				want := math.Round((g("commander_form_a")-g("commander_form_b")/(adds+g("commander_form_c")))*g("commander_form_n")*1000) / 1000
				if got := meowfficerAbilityAddition(cat, attr); math.Abs(got-want) > 1e-9 {
					t.Fatalf("cat %d level %d %s: %v, the client %v", id, level, attr, got, want)
				}
				if attr == "dodge" && want != 0 {
					t.Errorf("cat %d: evasion adds %v from skills", id, want)
				}
			}
		}
		checked++
		if checked > 40 {
			break
		}
	}
}

// TestOracle_Map_Recon: the aviation of a level 100 carrier with a plane and
// a cat is Ship:getProperties: floor(floor(sheet at its level) × (1 + the
// cat's skill / 100)) + the plane's aviation, with the client's tables.
func TestOracle_Map_Recon(t *testing.T) {
	stats := tableClient(t, "ship_data_statistics")
	gears := tableClient(t, "equip_data_statistics")
	var carrier uint32
	for _, id := range numericKeys(stats) {
		row := stats[strconv.Itoa(id)].(map[string]any)
		if kind, _ := row["type"].(float64); kind == 7 {
			if _, ok := ownableShips[uint32(id)]; ok {
				carrier = uint32(id)
				break
			}
		}
	}
	var plane uint32
	var aviation float64
	for _, id := range numericKeys(gears) {
		row := gears[strconv.Itoa(id)].(map[string]any)
		if a, _ := row["attribute_1"].(string); a == "air" {
			v, ok := row["value_1"].(float64)
			if text, isText := row["value_1"].(string); isText { // tonumber
				n, err := strconv.ParseFloat(text, 64)
				v, ok = n, err == nil
			}
			if ok && v > 0 {
				plane, aviation = uint32(id), v
				break
			}
		}
	}
	if carrier == 0 || plane == 0 {
		t.Fatal("no carrier or no plane with aviation")
	}
	row := stats[strconv.Itoa(int(carrier))].(map[string]any)
	attrs, growth := listLua(row["attrs"]), listLua(row["attrs_growth"])
	base := attrs[4].(float64) + 99*growth[4].(float64)/1000
	cat := db.Meowfficer{TemplateID: 0, Level: 30}
	for id := range meowfficerTemplates {
		cat.TemplateID = id
		break
	}
	skill := meowfficerAbilityAddition(cat, "air")
	want := math.Floor(math.Floor(base)*(1+skill/100)) + aviation
	s := reconShip{ship: db.Ship{TemplateID: carrier, Level: 100}, slots: []uint32{plane, 0, 0, 0, 0}}
	if got := shipReconProperty(s, []db.Meowfficer{cat}, nil, reconAir); math.Abs(got-want) > 1e-9 {
		t.Errorf("aviation of %d level 100 with %d and a cat: %v, the client %v", carrier, plane, got, want)
	}
}

// TestEngine_Map_EvasionWithTech: a ship's evasion for the ambush
// (getDodgeSums, getProperties) is the old one (shipDodge) plus, with the
// ship at its maximum star, its type's fleet tech.
func TestEngine_Map_EvasionWithTech(t *testing.T) {
	var highest, other uint32
	for id, template := range ownableShips {
		if template.Type != 1 || template.StarMax == 0 {
			continue
		}
		if template.Star >= template.StarMax && (highest == 0 || id < highest) {
			highest = id
		}
		if template.Star < template.StarMax && (other == 0 || id < other) {
			other = id
		}
	}
	tech := map[uint32]map[uint32]uint32{shipTypeDestroyer: {techAttrDodge: 7}}
	for _, tc := range []struct {
		theTemplate uint32
		adds        float64
	}{{highest, 7}, {other, 0}} {
		ship := db.Ship{TemplateID: tc.theTemplate, Level: 80, Intimacy: 6000}
		s := reconShip{ship: ship, slots: make([]uint32, shipEquipSlots)}
		before := shipDodge(ship, s.slots, nil, attrBonus{})
		if got := shipReconProperty(s, nil, tech, reconDodge); got != before+tc.adds {
			t.Errorf("%d: evasion %v, before %v (+%v from tech)", tc.theTemplate, got, before, tc.adds)
		}
	}
}

// sortieWithFleet sorties to the stage with the ships (templates) and returns
// the game, the commander and the saved session.
func sortieWithFleet(t *testing.T, stage uint32, templates []uint32) (*Game, uint32, []uint32) {
	t.Helper()
	game, cid, fleet := sortieOfTest(t, stage, templates, 0)
	return game, cid, fleet
}

// TestEngine_Map_WithoutEncountersWithRecon: with a fleet whose recon (all
// its ships) reaches avoid_require there are no encounters in the sortie
// (GetWillActiveAmbush); below it, there are; in clearing mode, never.
func TestEngine_Map_WithoutEncountersWithRecon(t *testing.T) {
	ctx := context.Background()
	game, cid, fleet := sortieWithFleet(t, 304, []uint32{101171})
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	odds, err := game.readEncounterOdds(ctx, cid, session, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !odds.active || odds.recon.all <= 0 || odds.recon.all >= float64(session.template.avoidRequire) {
		t.Fatalf("a level 1 Laffey in 3-4 (avoid_require %d): active %v, recon %v", session.template.avoidRequire, odds.active, odds.recon)
	}
	// the same ship at level 120 with high affection reaches the threshold
	ship, _ := shipsByID(ctx, game.DB.Queries, cid, fleet)
	s := reconShip{ship: ship[fleet[0]], slots: make([]uint32, shipEquipSlots)}
	low := shipReconProperty(s, nil, nil, reconAir) + shipReconProperty(s, nil, nil, reconDodge)
	s.ship.Level = 120
	high := shipReconProperty(s, nil, nil, reconAir) + shipReconProperty(s, nil, nil, reconDodge)
	if high <= low {
		t.Errorf("aviation + evasion at level 120 (%v) does not beat level 1's (%v)", high, low)
	}
	session.template = &chapterTemplate{}
	*session.template = *chapterTemplates[304]
	session.template.avoidRequire = uint32(odds.recon.all)
	if odds, _ := game.readEncounterOdds(ctx, cid, session, 1); odds.active {
		t.Error("with recon at avoid_require there were encounters")
	}
	session.template.avoidRequire = chapterTemplates[304].avoidRequire
	session.info.LoopFlag = proto.Uint32(1)
	if odds, _ := game.readEncounterOdds(ctx, cid, session, 1); odds.active {
		t.Error("in clearing mode there were encounters")
	}
}

// TestEngine_Map_AttackAir: with ambush_event_ratio the encounter is box
// 3001 (BoxAirStrike) at its weight; OpBox takes from each ship afloat the
// layer's amount (5 %, box 3001's effect_id) without sinking it, and the
// move with an encounter leaves step_count at 0 (NeedClearStep).
func TestEngine_Map_AttackAir(t *testing.T) {
	ctx := context.Background()
	game, cid, fleet := sortieWithFleet(t, 304, []uint32{101171, 101171})
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	yes := &chapterTemplate{}
	*yes = *session.template
	yes.airStrikes = [][2]uint32{{3001, 10000}}
	yes.ambushRatios = []ambushRatio{{anyCell: true, ratio: 10000}}
	session.template = yes
	group := session.info.MainGroupList[0]
	group.StepCount = proto.Uint32(4)
	for _, cell := range session.info.CellList { // the random enemies can block the way
		if isEnemyCell(cell) {
			setCell(cell, attachNone, 0, cellFlagActive)
		}
	}
	var destination [2]uint32
	for _, grid := range yes.grids {
		if grid.kind == 0 && grid.walkable && session.encounterCell(grid.row, grid.column) != nil && session.findPath(group.GetPos().GetRow(), group.GetPos().GetColumn(), grid.row, grid.column) != nil {
			destination = [2]uint32{grid.row, grid.column}
			break
		}
	}
	r := session.move(1, destination[0], destination[1], encounterOdds{active: true})
	if len(r.GetMapUpdate()) != 1 || r.GetMapUpdate()[0].GetItemType() != attachBox || r.GetMapUpdate()[0].GetItemId() != 3001 {
		t.Fatalf("encounter: %v", r.GetMapUpdate())
	}
	if group.GetStepCount() != 0 {
		t.Errorf("step_count %d after the encounter (the client sets it to 0)", group.GetStepCount())
	}
	session.template = chapterTemplates[304]
	group.ShipList[0].HpRant = proto.Uint32(5000)
	group.ShipList[1].HpRant = proto.Uint32(500)
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	box := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opBox), GroupId: proto.Uint32(1)})
	if box.GetResult() != 0 || len(box.GetShipUpdate()) != 2 {
		t.Fatalf("opening the airstrike: result %d, %v", box.GetResult(), box.GetShipUpdate())
	}
	hp := map[uint32]uint32{}
	for _, s := range box.GetShipUpdate() {
		hp[s.GetId()] = s.GetHpRant()
	}
	// 5 % of the maximum HP (map_strikes.json, box 3001's effect_id 5)
	if hp[fleet[0]] != 4500 || hp[fleet[1]] != 1 {
		t.Errorf("after the airstrike: %v (4500 and 1: it never sinks)", hp)
	}
}
