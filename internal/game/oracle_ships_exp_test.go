package game

// Oracle of the ships' EXP: the client's Ship:addExp (model/vo/ship.lua,
// with framework/levelexp.lua) ported, against addShipExp, on a grid of
// levels, caps, EXP and gains, for UR and non-UR ships that accumulate EXP
// at the cap (can_get_proficency) or not.

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// curveClient is the client's ship_level: exp (exp_ur for the UR) per level.
// getConfigFromLevel1 gives the last row for a level that is not there.
type curveClient struct {
	exp, expUR map[uint32]uint32
	last       uint32
}

func newCurveClient(t *testing.T) curveClient {
	t.Helper()
	c := curveClient{exp: map[uint32]uint32{}, expUR: map[uint32]uint32{}}
	for _, theRow := range tableClient(t, "ship_level") {
		row, _ := theRow.(map[string]any)
		level, _ := row["level"].(float64)
		exp, _ := row["exp"].(float64)
		expUR, _ := row["exp_ur"].(float64)
		c.exp[uint32(level)], c.expUR[uint32(level)] = uint32(exp), uint32(expUR)
		c.last = max(c.last, uint32(level))
	}
	return c
}

func (c curveClient) interval(level uint32, ur bool) uint32 {
	if _, ok := c.exp[level]; !ok {
		level = c.last
	}
	if ur {
		return c.expUR[level]
	}
	return c.exp[level]
}

// addExpClient is Ship:addExp(exp, true) (a map's exit always passes true;
// LOCK_FULL_EXP is false in the client).
func addExpClient(c curveClient, level, exp, limitCap, won, overflowCap uint32, ur, carries bool) (uint32, uint32) {
	if level == limitCap {
		if exp >= overflowCap {
			return level, exp
		}
		if !carries {
			won = 0
		}
	}
	exp += won
	raised := false
	// canLevelUp: getLevelExpConfig(level+1) always exists (last row)
	for c.interval(level, ur) <= exp && !(limitCap <= level) {
		exp -= c.interval(level, ur)
		level = min(level+1, limitCap)
		raised = true
	}
	if level == limitCap {
		if carries {
			exp = min(exp, overflowCap)
		} else if raised {
			exp = 0
		}
	}
	return level, exp
}

// TestOracle_Ships_CurveOfEXP: the engine's curves are the client's ship_level
// exp and exp_ur, level by level, and the accumulated EXP cap is gameset
// exp_overflow_max.
func TestOracle_Ships_CurveOfEXP(t *testing.T) {
	c := newCurveClient(t)
	if int(c.last) != len(shipLevelExp) || len(shipLevelExp) != len(shipLevelExpUR) {
		t.Fatalf("levels: client %d, engine %d and %d", c.last, len(shipLevelExp), len(shipLevelExpUR))
	}
	for level := uint32(1); level <= c.last; level++ {
		if shipLevelExp[level-1] != c.exp[level] || shipLevelExpUR[level-1] != c.expUR[level] {
			t.Errorf("level %d: engine %d/%d, client %d/%d", level, shipLevelExp[level-1], shipLevelExpUR[level-1], c.exp[level], c.expUR[level])
		}
	}
	gameset := tableClient(t, "gameset")
	row, _ := gameset["exp_overflow_max"].(map[string]any)
	if v, _ := row["key_value"].(float64); uint32(v) != expOverflowMax || expOverflowMax == 0 {
		t.Errorf("exp_overflow_max: engine %d, client %v", expOverflowMax, row["key_value"])
	}
}

// TestOracle_Ships_AddEXP: addShipExp gives the same level and the same EXP
// as Ship:addExp on the whole grid, for a ship of each combination of UR and
// can_get_proficency.
func TestOracle_Ships_AddEXP(t *testing.T) {
	c := newCurveClient(t)
	ships := map[shipLeveling]uint32{}
	for _, id := range slices.Sorted(maps.Keys(shipLevelings)) {
		if _, ok := ships[shipLevelings[id]]; !ok {
			ships[shipLevelings[id]] = id
		}
	}
	if len(ships) < 4 {
		t.Logf("combinations with a ship: %v", ships)
	}
	cases := 0
	for class, theShip := range ships {
		for _, limitCap := range []uint32{70, 100, 105, 120, 125} {
			for _, level := range []uint32{1, 2, 69, 70, 99, 100, 104, 119, 120, 124, 125} {
				if level > limitCap {
					continue
				}
				for _, exp := range []uint32{0, 1, 99, 3000, 400000, 2999999, 3000000, 3100000} {
					for _, won := range []uint32{0, 1, 100, 2500, 99999, 1000000, 9000000} {
						cases++
						ship := db.Ship{TemplateID: theShip, Level: level, Exp: exp, MaxLevel: limitCap}
						addShipExp(&ship, won)
						levelC, expC := addExpClient(c, level, exp, limitCap, won, expOverflowMax, class.ur, class.accumulate)
						if ship.Level != levelC || ship.Exp != expC {
							t.Fatalf("%s, cap %d, level %d, exp %d, +%d: engine %d/%d, client %d/%d",
								describeClass(class, theShip), limitCap, level, exp, won, ship.Level, ship.Exp, levelC, expC)
						}
					}
				}
			}
		}
	}
	t.Logf("%d cases in %d ship classes", cases, len(ships))
}

func describeClass(class shipLeveling, ship uint32) string {
	return fmt.Sprintf("ship %s (UR %v, accumulates %v)", strconv.FormatUint(uint64(ship), 10), class.ur, class.accumulate)
}

// TestOracle_Ships_EnhanceCapAndReason: each attribute's point cap and the
// Enhance's EXP per point are the client's (Ship:getModAttrTopLimit and
// Ship:getModExpRatio), on each ship with a ship_data_strengthen row and at
// levels 1 to 125:
//
//	cap   = calcFloor((3 + 7 × min(level, 100) / 100) × durability[i] × 0.1)
//	ratio = 1 if the attribute is in lock (ship_data_statistics), otherwise max(level_exp[i], 1)
func TestOracle_Ships_EnhanceCapAndReason(t *testing.T) {
	templates := tableClient(t, "ship_data_template")
	theStats := tableClient(t, "ship_data_statistics")
	reinforcements := tableClient(t, "ship_data_strengthen")
	calcFloorClient := func(x float64) float64 { return math.Floor(x + 1e-09) }
	list := func(v any, i int) (float64, bool) {
		m, _ := v.(map[string]any)
		f, ok := m[strconv.Itoa(i+1)].(float64)
		return f, ok
	}
	ships, cases := 0, 0
	for id, theRow := range templates {
		row, _ := theRow.(map[string]any)
		n, err := strconv.ParseUint(id, 10, 32)
		sid, _ := row["strengthen_id"].(float64)
		enhanceRow, ok := reinforcements[strconv.FormatFloat(sid, 'f', -1, 64)].(map[string]any)
		if err != nil || !ok {
			continue
		}
		if _, ok := ownableShips[uint32(n)]; !ok {
			continue
		}
		strengthen, ok := strengthens[ownableShips[uint32(n)].StrengthenID]
		if !ok {
			t.Errorf("ship %s: without ship_data_strengthen row %v in the engine", id, sid)
			continue
		}
		var lock []string
		if stats, ok := theStats[id].(map[string]any); ok {
			m, _ := stats["lock"].(map[string]any)
			for _, v := range m {
				if s, ok := v.(string); ok {
					lock = append(lock, s)
				}
			}
		}
		ships++
		for i, attr := range shipModAttrs {
			durab, _ := list(enhanceRow["durability"], i)
			levelExp, _ := list(enhanceRow["level_exp"], i)
			reason := uint32(1)
			if !slices.Contains(lock, attr.name) {
				reason = uint32(max(levelExp, 1))
			}
			for _, level := range []uint32{1, 30, 70, 99, 100, 101, 120, 125} {
				cases++
				ship := db.Ship{TemplateID: uint32(n), Level: level}
				limitCap := uint32(calcFloorClient((3 + 7*(float64(min(level, 100))/100)) * durab * 0.1))
				if got := shipModTopLimit(ship, strengthen, i); got != limitCap {
					t.Fatalf("ship %s level %d %s: cap engine %d, client %d", id, level, attr.name, got, limitCap)
				}
				if got := shipModExpRatio(ship, strengthen, i); got != reason {
					t.Fatalf("ship %s %s: ratio engine %d, client %d (lock %v)", id, attr.name, got, reason, lock)
				}
			}
		}
	}
	if ships == 0 {
		t.Fatal("no ship with its strengthen row")
	}
	t.Logf("%d ships, %d cases", ships, cases)
}
