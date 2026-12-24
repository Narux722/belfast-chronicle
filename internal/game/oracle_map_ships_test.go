package game

// Oracles and tests of the ships the campaign battles drop.

import (
	"strconv"
	"testing"
)

// capClient is the maximum rarity an expedition's award_display shows in the
// client's table (the "Mystery Ship" with a cap), 0 without any.
func capClient(t *testing.T, expeditions, virtual map[string]any, id uint32) uint32 {
	t.Helper()
	row, _ := expeditions[strconv.Itoa(int(id))].(map[string]any)
	limitCap := uint32(0)
	for _, e := range listLua(row["award_display"]) {
		pair := listLua(e)
		if len(pair) < 2 {
			continue
		}
		item, _ := virtual[strconv.Itoa(int(pair[1].(float64)))].(map[string]any)
		switch item["display"] {
		case "Chance to receive SR or lower ships":
			limitCap = max(limitCap, 5)
		case "Chance to receive Elite or lower ships":
			limitCap = max(limitCap, 4)
		case "Chance to receive R or lower ships":
			limitCap = max(limitCap, 3)
		case "Chance to receive Common ships":
			limitCap = max(limitCap, 2)
		}
	}
	return limitCap
}

// TestOracle_Loot_CapOfRarity: each fleet of each stage can drop ships up to
// the rarity its award_display says in the client (the boss up to SR, the
// common ones up to Elite in the campaign), only from the stage's list; in
// 3-4 the SR come only from the boss.
func TestOracle_Loot_CapOfRarity(t *testing.T) {
	expeditions := tableClient(t, "expedition_data_template")
	virtual := tableClient(t, "item_virtual_data_statistics")
	checked := 0
	for _, id := range []uint32{101, 304, 704, 901, 1204, 1304, 1504} {
		template := chapterTemplates[id]
		list := map[uint32]bool{}
		for _, ref := range stageShips(template, 6) {
			list[ref.id] = true
		}
		fleets := append([]uint32{}, template.bosses...)
		for _, e := range template.enemies {
			fleets = append(fleets, e.id)
		}
		fleets = append(fleets, template.elites...)
		fleets = append(fleets, template.ambushes...)
		for _, exp := range fleets {
			expedition := expeditionTemplates[exp]
			want := capClient(t, expeditions, virtual, exp)
			if got := fleetShipCap(expedition); got != want {
				t.Errorf("%d fleet %d: cap %d, the client %d", id, exp, got, want)
			}
			for _, ref := range stageShips(template, want) {
				if !list[ref.id] || shipTemplateOf(ref.id).Rarity > want {
					t.Errorf("%d fleet %d: ship %d (rarity %d) is not in the list or goes over cap %d", id, exp, ref.id, shipTemplateOf(ref.id).Rarity, want)
				}
			}
			checked++
		}
	}
	if checked < 50 {
		t.Errorf("only %d fleets checked", checked)
	}
	threeFour := chapterTemplates[304]
	for _, e := range threeFour.enemies {
		for _, ref := range stageShips(threeFour, fleetShipCap(expeditionTemplates[e.id])) {
			if shipTemplateOf(ref.id).Rarity >= 5 {
				t.Errorf("3-4: common fleet %d can drop SR %d", e.id, ref.id)
			}
		}
	}
}

// released counts in how many of n battles the fleet drops a ship.
func released(template *chapterTemplate, expedition expeditionTemplate, score uint32, n int) int {
	count := 0
	for range n {
		if len(scenarioShipDrop(template, expedition, score)) > 0 {
			count++
		}
	}
	return count
}

// TestEngine_Boss_GuaranteeWithS: without the layer, the boss defeated with
// S always drops a ship and with A none (how often has no source: it stays in the
// layer), and the common fleets by their size.
func TestEngine_Boss_GuaranteeWithS(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"map_ships.json": text(`{"enabled": false}`)}) {
		return
	}
	closeTestActivity(t, 7000) // the plan that doubles 3-4's SRs, while its rotation runs
	template := chapterTemplates[304]
	boss := expeditionTemplates[template.bosses[0]]
	common := expeditionTemplates[template.enemies[0].id]
	if got := released(template, boss, scoreS, 200); got != 200 {
		t.Errorf("boss with S: %d ships in 200", got)
	}
	if got := released(template, boss, scoreA, 200); got != 0 {
		t.Errorf("boss with A without the layer: %d ships in 200", got)
	}
	const n = 6000
	for size, want := range []int{32, 51, 73} {
		for kind := range uint32(3) {
			common.Type = 3*kind + uint32(size) + 1
			if got := released(template, common, scoreS, n); got < n*(want-3)/100 || got > n*(want+3)/100 {
				t.Errorf("fleet of type %d: %d ships in %d (%d %%)", common.Type, got, n, want)
			}
		}
	}
	common.Type = expeditionTypeElite
	if got := released(template, common, scoreS, n); got < n*70/100 || got > n*76/100 {
		t.Errorf("elite: %d ships in %d (73 %%)", got, n)
	}
	for _, fleet := range []expeditionTemplate{boss, common} {
		rarities := map[uint32]int{}
		total := 0
		for range 3 * n {
			for _, drop := range scenarioShipDrop(template, fleet, scoreS) {
				rarities[shipTemplateOf(drop.GetId()).Rarity]++
				total++
			}
		}
		// 80, 16, 4 and 1.5 among the ones the fleet can drop
		if share := func(rarity uint32) float64 { return 100 * float64(rarities[rarity]) / float64(total) }; share(2) < 75 || share(2) > 83 || share(3) < 13 || share(3) > 19 || share(4) < 2 || share(4) > 6 || share(5) > 3 {
			t.Errorf("rarities %v of %d", rarities, total)
		}
	}
	for range 100 {
		if fleet := expeditionTemplates[template.anyEnemy()]; fleet.Type == 0 || fleet.Type > expeditionTypeCargoLarge || fleetShipCap(fleet) == 0 && fleet.Type < expeditionTypeCargoSmall {
			t.Fatalf("the stage's fleet: %+v", fleet)
		}
	}
}
