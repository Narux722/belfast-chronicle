package game

// Oráculos y pruebas del control aéreo del mapa.

import (
	"context"
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// estadoAereoCliente es calcAirDominanceStatus (support/helpers/
// calculation.lua) copiado rama por rama.
func estadoAereoCliente(v, c, aa, a, x, y float64) int {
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

// TestOraculo_Mapa_EstadoDelDominioAereo: el estado de dominio aéreo es
// el de calcAirDominanceStatus del cliente con las constantes de gameset, y
// lo que resta a la emboscada es el arg del estado (air_dominance_level_<6 -
// estado>): 8 % con Air Supremacy (5), 5 % con Air Superiority (4), nada con
// los demás, como dicen los textos del cliente.
func TestOraculo_Mapa_EstadoDelDominioAereo(t *testing.T) {
	gameset := tablaCliente(t, "gameset")
	g := func(k string) float64 { return numero(t, gameset[k], "key_value") }
	a, x, y := g("air_dominance_a"), g("air_dominance_x"), g("air_dominance_y")
	valores := []float64{0, 1, 75, x, x + 1, 200, y, y + 1, 700, 2000}
	for _, v := range valores {
		for _, c := range []float64{0, 50, x, x + 1, 300, y, y + 1, 900, 1600} {
			for _, aa := range []float64{0, 1500, a, 20000} {
				if got, want := airDominanceStatus(v, c, aa), estadoAereoCliente(v, c, aa, a, x, y); got != want {
					t.Fatalf("valor %v, etapa %v, AA %v: estado %d, el cliente %d", v, c, aa, got, want)
				}
			}
		}
	}
	estrategias := tablaCliente(t, "strategy_data_template")
	for estado := 0; estado <= 5; estado++ {
		want := 0.0
		if estado >= 1 {
			fila := estrategias[strconv.Itoa(int(g("air_dominance_level_"+strconv.Itoa(6-estado))))]
			if v, ok := elementoLua(fila.(map[string]any)["arg"], 1); ok {
				want = v / 10000
			}
		}
		if got := airControlReduce(estado); math.Abs(got-want) > 1e-12 {
			t.Errorf("estado %d: resta %v, el cliente %v", estado, got, want)
		}
	}
	if airControlReduce(5) != 0.08 || airControlReduce(4) != 0.05 {
		t.Errorf("Supremacy %v, Superiority %v (8 %% y 5 %%)", airControlReduce(5), airControlReduce(4))
	}
}

// TestOraculo_Mapa_ValorAereo: el valor aéreo de un portaaviones de
// nivel 100 con su equipo por defecto es calcAirDominanceValue: su aviación ×
// Σ aviones de las ranuras 1-3 (base_list) por el peso de su tipo (p, q, s,
// t) × (0,8 + nivel × r / 100) / 100.
func TestOraculo_Mapa_ValorAereo(t *testing.T) {
	estadisticas := tablaCliente(t, "ship_data_statistics")
	estadisticasEquipo := tablaCliente(t, "equip_data_statistics")
	gameset := tablaCliente(t, "gameset")
	g := func(k string) float64 { return numero(t, gameset[k], "key_value") }
	pesos := map[float64]float64{7: g("air_dominance_p"), 8: g("air_dominance_q"), 9: g("air_dominance_s"), 12: g("air_dominance_t")}
	var ids []uint32
	for id, template := range ownableShips {
		if template.Type == 7 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	revisados := 0
	for _, id := range ids[:min(len(ids), 20)] {
		fila := estadisticas[strconv.Itoa(int(id))].(map[string]any)
		base, equipo := listaLua(fila["base_list"]), listaLua(fila["default_equip_list"])
		aviones := 0.0
		for i := 0; i < 3 && i < len(base) && i < len(equipo); i++ {
			e := strconv.Itoa(int(equipo[i].(float64)))
			pe, _ := estadisticasEquipo[e].(map[string]any)
			tipo, ok := pe["type"].(float64)
			if !ok { // el tipo está en la fila base
				if b, okb := pe["base"].(float64); okb {
					pb, _ := estadisticasEquipo[strconv.Itoa(int(b))].(map[string]any)
					tipo, _ = pb["type"].(float64)
				}
			}
			aviones += base[i].(float64) * pesos[tipo]
		}
		s := reconShip{ship: db.Ship{TemplateID: id, Level: 100}, slots: make([]uint32, shipEquipSlots)}
		air := shipReconProperty(s, nil, nil, reconAir)
		want := air * aviones * (0.8 + 100*g("air_dominance_r")/100) / 100
		if got := shipAirDominance(s, air); math.Abs(got-want) > 1e-9 {
			t.Errorf("%d: valor aéreo %v, el cliente %v", id, got, want)
		}
		if aviones > 0 {
			revisados++
		}
	}
	if revisados == 0 {
		t.Fatal("ningún portaaviones con aviones")
	}
}

// TestMotor_Mapa_ControlAereoEnLaTasa: lo que resta el control aéreo se
// suma a la reducción del equipo en una casilla común; una casilla con su
// ambush_ratio_extra (la del tutorial de 1-1) no cambia.
func TestMotor_Mapa_ControlAereoEnLaTasa(t *testing.T) {
	s := &chapterSession{template: chapterTemplates[304]}
	sin := s.ambushRate(groupRecon{afloat: 40}, 6, 5, 5)
	con := s.ambushRate(groupRecon{afloat: 40, airReduce: 0.08}, 6, 5, 5)
	if math.Abs(sin-con-0.08) > 1e-12 {
		t.Errorf("3-4: sin control %v, con Air Supremacy %v (8 %% menos)", sin, con)
	}
	tutorial := &chapterSession{template: chapterTemplates[101]}
	if r := tutorial.ambushRate(groupRecon{airReduce: 0.08}, 0, 4, 3); r != 1 {
		t.Errorf("1-1 (4,3) con Air Supremacy: %v (segura)", r)
	}
}

// TestMotor_Mapa_ControlAereoEnLaSalida: en una salida con tres
// portaaviones de nivel 120, lo que el motor resta es el del estado que da
// su valor aéreo y su antiaérea contra el air_dominance de la etapa.
func TestMotor_Mapa_ControlAereoEnLaSalida(t *testing.T) {
	var cv uint32
	for id, template := range ownableShips {
		if template.Type == 7 && (cv == 0 || id < cv) {
			cv = id
		}
	}
	ctx := context.Background()
	game, cid, flota := salidaDePrueba(t, 304, []uint32{cv, cv, cv}, 0)
	for _, id := range flota {
		if err := game.DB.UpdateShipGrowth(ctx, db.UpdateShipGrowthParams{TemplateID: cv, Level: 120, MaxLevel: 120, ID: id, CommanderID: cid}); err != nil {
			t.Fatal(err)
		}
	}
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	session.template = &chapterTemplate{}
	*session.template = *chapterTemplates[304]
	session.template.avoidRequire = 100000 // que no corte los encuentros
	odds, err := game.readEncounterOdds(ctx, cid, session, 1)
	if err != nil {
		t.Fatal(err)
	}
	recon, err := readGroupRecon(ctx, game.DB.Queries, cid, session.info.MainGroupList[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if recon.airDominance <= 0 {
		t.Fatalf("el portaaviones %d de nivel 120 no tiene valor aéreo", cv)
	}
	estado := airDominanceStatus(recon.airDominance, float64(session.template.airDominance), recon.antiAir)
	if got, want := odds.recon.airReduce, airControlReduce(estado); got != want {
		t.Errorf("valor aéreo %v contra %d (AA %v): estado %d, resta %v, el motor %v", recon.airDominance, session.template.airDominance, recon.antiAir, estado, want, got)
	}
	// un enemigo casi sin aviones: con más de x (150) de valor la flota domina
	// el aire (con x o menos, el cliente da "sin disputa")
	session.template.airDominance = 1
	if odds, _ := game.readEncounterOdds(ctx, cid, session, 1); odds.recon.airReduce != airControlReduce(4) && odds.recon.airReduce != airControlReduce(5) {
		t.Errorf("contra un enemigo casi sin aire (valor %v): resta %v, Superiority o Supremacy", recon.airDominance, odds.recon.airReduce)
	}
	session.template.airDominance = 0
	if odds, _ := game.readEncounterOdds(ctx, cid, session, 1); odds.recon.airReduce != 0 {
		t.Error("una etapa sin air_dominance restó por control aéreo")
	}
}
