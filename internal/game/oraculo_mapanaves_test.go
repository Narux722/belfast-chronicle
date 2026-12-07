package game

// Oráculos y pruebas de las naves que sueltan las batallas de la campaña.

import (
	"strconv"
	"testing"
)

// topeCliente es la rareza máxima que muestra el award_display de una
// expedición en la tabla del cliente (los "Mystery Ship" con tope), 0 sin
// ninguno.
func topeCliente(t *testing.T, expediciones, virtuales map[string]any, id uint32) uint32 {
	t.Helper()
	fila, _ := expediciones[strconv.Itoa(int(id))].(map[string]any)
	tope := uint32(0)
	for _, e := range listaLua(fila["award_display"]) {
		par := listaLua(e)
		if len(par) < 2 {
			continue
		}
		item, _ := virtuales[strconv.Itoa(int(par[1].(float64)))].(map[string]any)
		switch item["display"] {
		case "Chance to receive SR or lower ships":
			tope = max(tope, 5)
		case "Chance to receive Elite or lower ships":
			tope = max(tope, 4)
		case "Chance to receive R or lower ships":
			tope = max(tope, 3)
		case "Chance to receive Common ships":
			tope = max(tope, 2)
		}
	}
	return tope
}

// TestOraculo_Botin_TopeDeRareza: cada flota de cada etapa puede soltar
// naves hasta la rareza que dice su award_display en el cliente (el jefe
// hasta SR, las comunes hasta Elite en la campaña), solo de la lista de la
// etapa; en 3-4 las SR salen solo del jefe.
func TestOraculo_Botin_TopeDeRareza(t *testing.T) {
	expediciones := tablaCliente(t, "expedition_data_template")
	virtuales := tablaCliente(t, "item_virtual_data_statistics")
	revisadas := 0
	for _, id := range []uint32{101, 304, 704, 901, 1204, 1304, 1504} {
		template := chapterTemplates[id]
		lista := map[uint32]bool{}
		for _, ref := range stageShips(template, 6) {
			lista[ref.id] = true
		}
		fleets := append([]uint32{}, template.bosses...)
		for _, e := range template.enemies {
			fleets = append(fleets, e.id)
		}
		fleets = append(fleets, template.elites...)
		fleets = append(fleets, template.ambushes...)
		for _, exp := range fleets {
			expedition := expeditionTemplates[exp]
			want := topeCliente(t, expediciones, virtuales, exp)
			if got := fleetShipCap(expedition); got != want {
				t.Errorf("%d flota %d: tope %d, el cliente %d", id, exp, got, want)
			}
			for _, ref := range stageShips(template, want) {
				if !lista[ref.id] || shipTemplateOf(ref.id).Rarity > want {
					t.Errorf("%d flota %d: la nave %d (rareza %d) no está en la lista o pasa el tope %d", id, exp, ref.id, shipTemplateOf(ref.id).Rarity, want)
				}
			}
			revisadas++
		}
	}
	if revisadas < 50 {
		t.Errorf("solo %d flotas revisadas", revisadas)
	}
	tresCuatro := chapterTemplates[304]
	for _, e := range tresCuatro.enemies {
		for _, ref := range stageShips(tresCuatro, fleetShipCap(expeditionTemplates[e.id])) {
			if shipTemplateOf(ref.id).Rarity >= 5 {
				t.Errorf("3-4: la flota común %d puede soltar la SR %d", e.id, ref.id)
			}
		}
	}
}

// soltadas cuenta en cuántas de n batallas la flota suelta nave.
func soltadas(template *chapterTemplate, expedition expeditionTemplate, score uint32, n int) int {
	count := 0
	for range n {
		if len(scenarioShipDrop(template, expedition, score)) > 0 {
			count++
		}
	}
	return count
}

// TestMotor_Jefe_GarantiaConS: sin la capa, el jefe vencido con S
// siempre suelta una nave y con A ninguna, y las flotas comunes nunca (lo
// que no tiene fuente queda en la capa).
func TestMotor_Jefe_GarantiaConS(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"map_ships.json": texto(`{"enabled": false}`)}) {
		return
	}
	template := chapterTemplates[304]
	jefe := expeditionTemplates[template.bosses[0]]
	comun := expeditionTemplates[template.enemies[0].id]
	if got := soltadas(template, jefe, scoreS, 200); got != 200 {
		t.Errorf("jefe con S: %d naves en 200", got)
	}
	if got := soltadas(template, jefe, scoreA, 200); got != 0 {
		t.Errorf("jefe con A sin la capa: %d naves en 200", got)
	}
	if got := soltadas(template, comun, scoreS, 200); got != 0 {
		t.Errorf("flota común sin la capa: %d naves en 200", got)
	}
}
