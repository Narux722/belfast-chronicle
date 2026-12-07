package game

// Oráculo de la EXP de las naves: Ship:addExp del cliente
// (model/vo/ship.lua, con framework/levelexp.lua) portado, contra addShipExp,
// en una grilla de niveles, topes, EXP y ganancias, para naves UR y no UR que
// acumulan EXP al tope (can_get_proficency) o no.

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// curvaCliente es ship_level del cliente: exp (exp_ur para las UR) por nivel.
// getConfigFromLevel1 da la última fila para un nivel que no está.
type curvaCliente struct {
	exp, expUR map[uint32]uint32
	ultimo     uint32
}

func nuevaCurvaCliente(t *testing.T) curvaCliente {
	t.Helper()
	c := curvaCliente{exp: map[uint32]uint32{}, expUR: map[uint32]uint32{}}
	for _, fila := range tablaCliente(t, "ship_level") {
		row, _ := fila.(map[string]any)
		nivel, _ := row["level"].(float64)
		exp, _ := row["exp"].(float64)
		expUR, _ := row["exp_ur"].(float64)
		c.exp[uint32(nivel)], c.expUR[uint32(nivel)] = uint32(exp), uint32(expUR)
		c.ultimo = max(c.ultimo, uint32(nivel))
	}
	return c
}

func (c curvaCliente) intervalo(nivel uint32, ur bool) uint32 {
	if _, ok := c.exp[nivel]; !ok {
		nivel = c.ultimo
	}
	if ur {
		return c.expUR[nivel]
	}
	return c.exp[nivel]
}

// addExpCliente es Ship:addExp(exp, true) (la salida de un mapa siempre pasa
// true; LOCK_FULL_EXP es false en el cliente).
func addExpCliente(c curvaCliente, nivel, exp, tope, ganada, desborde uint32, ur, acumula bool) (uint32, uint32) {
	if nivel == tope {
		if exp >= desborde {
			return nivel, exp
		}
		if !acumula {
			ganada = 0
		}
	}
	exp += ganada
	subio := false
	// canLevelUp: getLevelExpConfig(nivel+1) siempre existe (última fila)
	for c.intervalo(nivel, ur) <= exp && !(tope <= nivel) {
		exp -= c.intervalo(nivel, ur)
		nivel = min(nivel+1, tope)
		subio = true
	}
	if nivel == tope {
		if acumula {
			exp = min(exp, desborde)
		} else if subio {
			exp = 0
		}
	}
	return nivel, exp
}

// TestOraculo_Naves_CurvaDeEXP: las curvas del motor son ship_level exp y
// exp_ur del cliente, nivel por nivel, y el tope de EXP acumulada es gameset
// exp_overflow_max.
func TestOraculo_Naves_CurvaDeEXP(t *testing.T) {
	c := nuevaCurvaCliente(t)
	if int(c.ultimo) != len(shipLevelExp) || len(shipLevelExp) != len(shipLevelExpUR) {
		t.Fatalf("niveles: cliente %d, motor %d y %d", c.ultimo, len(shipLevelExp), len(shipLevelExpUR))
	}
	for nivel := uint32(1); nivel <= c.ultimo; nivel++ {
		if shipLevelExp[nivel-1] != c.exp[nivel] || shipLevelExpUR[nivel-1] != c.expUR[nivel] {
			t.Errorf("nivel %d: motor %d/%d, cliente %d/%d", nivel, shipLevelExp[nivel-1], shipLevelExpUR[nivel-1], c.exp[nivel], c.expUR[nivel])
		}
	}
	gameset := tablaCliente(t, "gameset")
	fila, _ := gameset["exp_overflow_max"].(map[string]any)
	if v, _ := fila["key_value"].(float64); uint32(v) != expOverflowMax || expOverflowMax == 0 {
		t.Errorf("exp_overflow_max: motor %d, cliente %v", expOverflowMax, fila["key_value"])
	}
}

// TestOraculo_Naves_SumarEXP: addShipExp da el mismo nivel y la misma EXP que
// Ship:addExp en toda la grilla, para una nave de cada combinación de UR y
// can_get_proficency.
func TestOraculo_Naves_SumarEXP(t *testing.T) {
	c := nuevaCurvaCliente(t)
	naves := map[shipLeveling]uint32{}
	for _, id := range slices.Sorted(maps.Keys(shipLevelings)) {
		if _, ok := naves[shipLevelings[id]]; !ok {
			naves[shipLevelings[id]] = id
		}
	}
	if len(naves) < 4 {
		t.Logf("combinaciones con nave: %v", naves)
	}
	casos := 0
	for clase, nave := range naves {
		for _, tope := range []uint32{70, 100, 105, 120, 125} {
			for _, nivel := range []uint32{1, 2, 69, 70, 99, 100, 104, 119, 120, 124, 125} {
				if nivel > tope {
					continue
				}
				for _, exp := range []uint32{0, 1, 99, 3000, 400000, 2999999, 3000000, 3100000} {
					for _, ganada := range []uint32{0, 1, 100, 2500, 99999, 1000000, 9000000} {
						casos++
						ship := db.Ship{TemplateID: nave, Level: nivel, Exp: exp, MaxLevel: tope}
						addShipExp(&ship, ganada)
						nivelC, expC := addExpCliente(c, nivel, exp, tope, ganada, expOverflowMax, clase.ur, clase.accumulate)
						if ship.Level != nivelC || ship.Exp != expC {
							t.Fatalf("%s, tope %d, nivel %d, exp %d, +%d: motor %d/%d, cliente %d/%d",
								describirClase(clase, nave), tope, nivel, exp, ganada, ship.Level, ship.Exp, nivelC, expC)
						}
					}
				}
			}
		}
	}
	t.Logf("%d casos en %d clases de nave", casos, len(naves))
}

func describirClase(clase shipLeveling, nave uint32) string {
	return fmt.Sprintf("nave %s (UR %v, acumula %v)", strconv.FormatUint(uint64(nave), 10), clase.ur, clase.accumulate)
}

// TestOraculo_Naves_EnhanceTopeYRazon: el tope de puntos de cada atributo y la
// EXP por punto del Enhance son los del cliente (Ship:getModAttrTopLimit y
// Ship:getModExpRatio), en cada nave con fila de ship_data_strengthen y en
// niveles de 1 a 125:
//
//	tope  = calcFloor((3 + 7 × min(nivel, 100) / 100) × durability[i] × 0.1)
//	razón = 1 si el atributo está en lock (ship_data_statistics), si no max(level_exp[i], 1)
func TestOraculo_Naves_EnhanceTopeYRazon(t *testing.T) {
	plantillas := tablaCliente(t, "ship_data_template")
	estadisticas := tablaCliente(t, "ship_data_statistics")
	refuerzos := tablaCliente(t, "ship_data_strengthen")
	calcFloorCliente := func(x float64) float64 { return math.Floor(x + 1e-09) }
	lista := func(v any, i int) (float64, bool) {
		m, _ := v.(map[string]any)
		f, ok := m[strconv.Itoa(i+1)].(float64)
		return f, ok
	}
	naves, casos := 0, 0
	for id, fila := range plantillas {
		row, _ := fila.(map[string]any)
		n, err := strconv.ParseUint(id, 10, 32)
		sid, _ := row["strengthen_id"].(float64)
		refuerzo, ok := refuerzos[strconv.FormatFloat(sid, 'f', -1, 64)].(map[string]any)
		if err != nil || !ok {
			continue
		}
		if _, ok := ownableShips[uint32(n)]; !ok {
			continue
		}
		strengthen, ok := strengthens[ownableShips[uint32(n)].StrengthenID]
		if !ok {
			t.Errorf("nave %s: sin la fila %v de ship_data_strengthen en el motor", id, sid)
			continue
		}
		var lock []string
		if stats, ok := estadisticas[id].(map[string]any); ok {
			m, _ := stats["lock"].(map[string]any)
			for _, v := range m {
				if s, ok := v.(string); ok {
					lock = append(lock, s)
				}
			}
		}
		naves++
		for i, attr := range shipModAttrs {
			durabilidad, _ := lista(refuerzo["durability"], i)
			levelExp, _ := lista(refuerzo["level_exp"], i)
			razon := uint32(1)
			if !slices.Contains(lock, attr.name) {
				razon = uint32(max(levelExp, 1))
			}
			for _, nivel := range []uint32{1, 30, 70, 99, 100, 101, 120, 125} {
				casos++
				ship := db.Ship{TemplateID: uint32(n), Level: nivel}
				tope := uint32(calcFloorCliente((3 + 7*(float64(min(nivel, 100))/100)) * durabilidad * 0.1))
				if got := shipModTopLimit(ship, strengthen, i); got != tope {
					t.Fatalf("nave %s nivel %d %s: tope motor %d, cliente %d", id, nivel, attr.name, got, tope)
				}
				if got := shipModExpRatio(ship, strengthen, i); got != razon {
					t.Fatalf("nave %s %s: razón motor %d, cliente %d (lock %v)", id, attr.name, got, razon, lock)
				}
			}
		}
	}
	if naves == 0 {
		t.Fatal("ninguna nave con su fila de refuerzo")
	}
	t.Logf("%d naves, %d casos", naves, casos)
}
