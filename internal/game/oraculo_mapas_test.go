package game

// Oráculos de mapas y batalla:
// cada cálculo que el cliente hace sobre algo que el servidor decide, con la
// fórmula del cliente portada y citada, contra el motor.

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// numero es un campo numérico de una fila del cliente (normalizada: float64).
func numero(t *testing.T, fila any, campo string) float64 {
	t.Helper()
	m, ok := fila.(map[string]any)
	if !ok {
		t.Fatalf("fila sin campos: %#v", fila)
	}
	v, ok := m[campo].(float64)
	if !ok {
		t.Fatalf("campo %s no numérico: %#v", campo, m[campo])
	}
	return v
}

// clavesNumericas son las claves de una tabla del cliente, ordenadas.
func clavesNumericas(tabla map[string]any) []int {
	var ids []int
	for k := range tabla {
		if id, err := strconv.Atoi(k); err == nil {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids
}

// TestOraculo_Mapas_PetroleoPorNave: el petróleo que cuesta una nave en una
// batalla, como lo calcula el cliente (model/vo/ship.lua
// getStartBattleExpend y getEndBattleExpend):
//   - al empezar, oil_at_start, salvo los submarinos (ShipType.SubShipType:
//     QianTing 8, QianMu 17, FengFanS 22, de model/const/shiptype.lua), que no pagan;
//   - al ganar, floor(oil_at_end × fight_oil_ratio / 10000), con la fila de
//     ship_level del nivel o la última si el nivel la pasa
//     (framework/levelexp.lua getConfigFromLevel1).
//
// El motor lo usa en las Daily Raids (battleStartOil, battleEndOil).
func TestOraculo_Mapas_PetroleoPorNave(t *testing.T) {
	plantillas := tablaCliente(t, "ship_data_template")
	estadisticas := tablaCliente(t, "ship_data_statistics")
	niveles := tablaCliente(t, "ship_level")
	ultimoNivel := slices.Max(clavesNumericas(niveles))
	submarinos := []float64{8, 17, 22}
	ratio := func(nivel int) float64 {
		fila, ok := niveles[strconv.Itoa(nivel)]
		if !ok {
			fila = niveles[strconv.Itoa(ultimoNivel)]
		}
		return numero(t, fila, "fight_oil_ratio")
	}
	revisadas := 0
	for id := range ownableShips {
		plantilla, ok := plantillas[strconv.Itoa(int(id))]
		if !ok {
			continue // nave que el cliente no tiene (no debería haber)
		}
		tipo := numero(t, estadisticas[strconv.Itoa(int(id))], "type")
		for _, nivel := range []int{1, 2, 50, 70, 99, 100, 120, ultimoNivel, ultimoNivel + 5} {
			inicio := numero(t, plantilla, "oil_at_start")
			if slices.Contains(submarinos, tipo) {
				inicio = 0
			}
			fin := math.Floor(numero(t, plantilla, "oil_at_end") * ratio(nivel) / 10000)
			naves := map[uint32]db.Ship{1: {TemplateID: id, Level: uint32(nivel)}}
			if got := battleStartOil(naves); float64(got) != inicio {
				t.Errorf("nave %d nivel %d: inicio %d, el cliente %v", id, nivel, got, inicio)
			}
			if got := battleEndOil(naves); float64(got) != fin {
				t.Errorf("nave %d nivel %d: fin %d, el cliente %v", id, nivel, got, fin)
			}
			revisadas++
		}
	}
	if revisadas == 0 {
		t.Fatal("ninguna nave revisada")
	}
}

// TestOraculo_Mapas_TiempoDelTraspaso: lo que dura cada salida de un
// Operational Handover de campaña, a partir del mejor tiempo registrado
// (model/proxy/chapterautoproxy.lua GetFixTime, TYPE.SLG):
// floor(récord × time_rate) + time_correction de chapter_auto_statistics; sin
// fila, el récord. El motor lo usa para el tiempo del día y para el fin de
// cada salida (chapterAutoFixTime).
func TestOraculo_Mapas_TiempoDelTraspaso(t *testing.T) {
	filas := tablaCliente(t, "chapter_auto_statistics")
	if len(filas) == 0 {
		t.Fatal("chapter_auto_statistics vacía")
	}
	for _, id := range clavesNumericas(filas) {
		fila := filas[strconv.Itoa(id)]
		for _, record := range []uint32{1, 30, 61, 95, 300, 1000, 3600} {
			want := math.Floor(float64(record)*numero(t, fila, "time_rate")) + numero(t, fila, "time_correction")
			if got := chapterAutoFixTime(uint32(id), record); float64(got) != want {
				t.Errorf("etapa %d récord %d: %d s, el cliente %v", id, record, got, want)
			}
		}
	}
	// una etapa sin fila: el récord tal cual
	sinFila := uint32(1)
	for ; ; sinFila++ {
		if _, ok := filas[fmt.Sprint(sinFila)]; !ok {
			break
		}
	}
	if got := chapterAutoFixTime(sinFila, 123); got != 123 {
		t.Errorf("etapa %d sin fila: %d s, el cliente 123", sinFila, got)
	}
}
