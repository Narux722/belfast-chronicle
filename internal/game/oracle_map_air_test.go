package game

// Oracles and tests of the map's air control.

import (
	"context"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// stateAirClient is calcAirDominanceStatus (support/helpers/calculation.lua)
// copied branch by branch.
func stateAirClient(v, c, aa, a, x, y float64) int {
	c = c * (a / (aa + a))
	if v == 0 {
		if c <= x {
			return 0
		} else if c <= y {
			return 2
		}
		return 1
	} else if v <= x {
		if c == 0 {
			return 0
		} else if c <= x {
			return 0
		} else if c <= y {
			if v <= c*0.75 {
				return 2
			} else if v <= c*1.3 {
				return 3
			}
			return 4
		} else if v <= c*0.5 {
			return 1
		} else if v <= c*0.75 {
			return 2
		} else if v <= c*1.3 {
			return 3
		}
		return 4
	} else if v <= y {
		if c == 0 {
			return 4
		} else if c <= y {
			if v <= c*0.75 {
				return 2
			} else if v <= c*1.3 {
				return 3
			}
			return 4
		} else if v <= c*0.5 {
			return 1
		} else if v <= c*0.75 {
			return 2
		} else if v <= c*1.3 {
			return 3
		}
		return 4
	} else if c == 0 {
		return 5
	} else if v <= c*0.5 {
		return 1
	} else if v <= c*0.75 {
		return 2
	} else if v <= c*1.3 {
		return 3
	} else if v <= c*2 {
		return 4
	}
	return 5
}

// TestOracle_Map_StateOfDomainAir: the air dominance state is the client's
// calcAirDominanceStatus with gameset's constants, and what it takes from
// the ambush is the state's arg (air_dominance_level_<6 - state>): 8 % with
// Air Supremacy (5), 5 % with Air Superiority (4), nothing with the others,
// as the client's texts say.
func TestOracle_Map_StateOfDomainAir(t *testing.T) {
	gameset := tableClient(t, "gameset")
	g := func(k string) float64 { return number(t, gameset[k], "key_value") }
	a, x, y := g("air_dominance_a"), g("air_dominance_x"), g("air_dominance_y")
	values := []float64{0, 1, 75, x, x + 1, 200, y, y + 1, 700, 2000}
	for _, v := range values {
		for _, c := range []float64{0, 50, x, x + 1, 300, y, y + 1, 900, 1600} {
			for _, aa := range []float64{0, 1500, a, 20000} {
				if got, want := airDominanceStatus(v, c, aa), stateAirClient(v, c, aa, a, x, y); got != want {
					t.Fatalf("value %v, stage %v, AA %v: state %d, the client %d", v, c, aa, got, want)
				}
			}
		}
	}
	strategies := tableClient(t, "strategy_data_template")
	for state := 0; state <= 5; state++ {
		want := 0.0
		if state >= 1 {
			row := strategies[strconv.Itoa(int(g("air_dominance_level_"+strconv.Itoa(6-state))))]
			if v, ok := elementLua(row.(map[string]any)["arg"], 1); ok {
				want = v / 10000
			}
		}
		if got := airControlReduce(state); math.Abs(got-want) > 1e-12 {
			t.Errorf("state %d: takes %v, the client %v", state, got, want)
		}
	}
	if airControlReduce(5) != 0.08 || airControlReduce(4) != 0.05 {
		t.Errorf("Supremacy %v, Superiority %v (8 %% y 5 %%)", airControlReduce(5), airControlReduce(4))
	}
}

// TestOracle_Map_ValueAir: the air value of a level 100 carrier with its
// default gear is calcAirDominanceValue: its aviation × Σ planes of slots 1-3
// (base_list) by its type's weight (p, q, s, t) × (0.8 + level × r / 100) /
// 100.
func TestOracle_Map_ValueAir(t *testing.T) {
	stats := tableClient(t, "ship_data_statistics")
	statsGear := tableClient(t, "equip_data_statistics")
	gameset := tableClient(t, "gameset")
	g := func(k string) float64 { return number(t, gameset[k], "key_value") }
	weights := map[float64]float64{7: g("air_dominance_p"), 8: g("air_dominance_q"), 9: g("air_dominance_s"), 12: g("air_dominance_t")}
	var ids []uint32
	for id, template := range ownableShips {
		if template.Type == 7 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	checked := 0
	for _, id := range ids[:min(len(ids), 20)] {
		row := stats[strconv.Itoa(int(id))].(map[string]any)
		base, gear := listLua(row["base_list"]), listLua(row["default_equip_list"])
		planes := 0.0
		for i := 0; i < 3 && i < len(base) && i < len(gear); i++ {
			e := strconv.Itoa(int(gear[i].(float64)))
			pe, _ := statsGear[e].(map[string]any)
			kind, ok := pe["type"].(float64)
			if !ok { // the type is in the base row
				if b, okb := pe["base"].(float64); okb {
					pb, _ := statsGear[strconv.Itoa(int(b))].(map[string]any)
					kind, _ = pb["type"].(float64)
				}
			}
			planes += base[i].(float64) * weights[kind]
		}
		s := reconShip{ship: db.Ship{TemplateID: id, Level: 100}, slots: make([]uint32, shipEquipSlots)}
		air := shipReconProperty(s, nil, nil, reconAir)
		want := air * planes * (0.8 + 100*g("air_dominance_r")/100) / 100
		if got := shipAirDominance(s, air); math.Abs(got-want) > 1e-9 {
			t.Errorf("%d: air value %v, the client %v", id, got, want)
		}
		if planes > 0 {
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no carrier with planes")
	}
}

// TestEngine_Map_ControlAirInRate: what air control takes is added to the
// gear's reduction on a common cell; a cell with its ambush_ratio_extra
// (1-1's tutorial one) does not change.
func TestEngine_Map_ControlAirInRate(t *testing.T) {
	s := &chapterSession{template: chapterTemplates[304]}
	without := s.ambushRate(groupRecon{afloat: 40}, 6, 5, 5)
	with := s.ambushRate(groupRecon{afloat: 40, airReduce: 0.08}, 6, 5, 5)
	if math.Abs(without-with-0.08) > 1e-12 {
		t.Errorf("3-4: without control %v, with Air Supremacy %v (8 %% less)", without, with)
	}
	tutorial := &chapterSession{template: chapterTemplates[101]}
	if r := tutorial.ambushRate(groupRecon{airReduce: 0.08}, 0, 4, 3); r != 1 {
		t.Errorf("1-1 (4,3) with Air Supremacy: %v (safe)", r)
	}
}

// TestEngine_Map_ControlAirInSortie: in a sortie with three level 120
// carriers, what the engine takes is the state's given by their air value
// and their anti-air against the stage's air_dominance.
func TestEngine_Map_ControlAirInSortie(t *testing.T) {
	var cv uint32
	for id, template := range ownableShips {
		if template.Type == 7 && (cv == 0 || id < cv) {
			cv = id
		}
	}
	ctx := context.Background()
	game, cid, fleet := sortieOfTest(t, 304, []uint32{cv, cv, cv}, 0)
	for _, id := range fleet {
		if err := game.DB.UpdateShipGrowth(ctx, db.UpdateShipGrowthParams{TemplateID: cv, Level: 120, MaxLevel: 120, ID: id, CommanderID: cid}); err != nil {
			t.Fatal(err)
		}
	}
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	session.template = &chapterTemplate{}
	*session.template = *chapterTemplates[304]
	session.template.avoidRequire = 100000 // so it does not cut the encounters
	odds, err := game.readEncounterOdds(ctx, cid, session, 1)
	if err != nil {
		t.Fatal(err)
	}
	recon, err := readGroupRecon(ctx, game.DB.Queries, cid, session.info.MainGroupList[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if recon.airDominance <= 0 {
		t.Fatalf("level 120 carrier %d has no air value", cv)
	}
	state := airDominanceStatus(recon.airDominance, float64(session.template.airDominance), recon.antiAir)
	if got, want := odds.recon.airReduce, airControlReduce(state); got != want {
		t.Errorf("air value %v against %d (AA %v): state %d, takes %v, the engine %v", recon.airDominance, session.template.airDominance, recon.antiAir, state, want, got)
	}
	// an enemy almost without planes: with more than x (150) of value the fleet
	// dominates the air (with x or less, the client gives "uncontested")
	session.template.airDominance = 1
	if odds, _ := game.readEncounterOdds(ctx, cid, session, 1); odds.recon.airReduce != airControlReduce(4) && odds.recon.airReduce != airControlReduce(5) {
		t.Errorf("against an enemy almost without air (value %v): takes %v, Superiority or Supremacy", recon.airDominance, odds.recon.airReduce)
	}
	session.template.airDominance = 0
	if odds, _ := game.readEncounterOdds(ctx, cid, session, 1); odds.recon.airReduce != 0 {
		t.Error("a stage without air_dominance took for air control")
	}
}
