package game

// Oráculos y pruebas del mapa de campaña:
// lo que el cliente calcula o lee del mapa, con su código portado y citado,
// contra el motor.

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// elementoLua es el elemento i (desde 1) de una tabla Lua normalizada (un
// mapa "1", "2"... o una lista), si está.
func elementoLua(v any, i int) (float64, bool) {
	switch lista := v.(type) {
	case map[string]any:
		n, ok := lista[strconv.Itoa(i)].(float64)
		return n, ok
	case []any:
		if i <= len(lista) {
			n, ok := lista[i-1].(float64)
			return n, ok
		}
	}
	return 0, false
}

// TestOraculo_Mapa_MunicionDeLaNave: la munición que una nave le
// suma a su flota es Ship:getShipAmmo (model/vo/ship.lua): la de su ficha
// (ship_data_statistics.ammo), más effect[1] de la fila de
// skill_benefit_template de cada habilidad (id = habilidad .. "%.2d" nivel)
// de tipo BENEFIT_SKILL (2) o BENEFIT_EQUIP (3) que esté activa
// (IsBenefitSkillActive: tipo 2 sin limit[1] o con limit[1] igual a las
// naves de su tipo en el equipo; tipo 3 con un equipo de limit puesto), más
// equip_parameters.ammo de su equipo activo. Las habilidades son las suyas y
// las de su equipo (getAllSkills, GetEquipmentSkills: Round Shot, 3740, trae
// la 60120).
func TestOraculo_Mapa_MunicionDeLaNave(t *testing.T) {
	estadisticas := tablaCliente(t, "ship_data_statistics")
	beneficios := tablaCliente(t, "skill_benefit_template")
	// la ficha de cada nave, sin habilidades
	revisadas := 0
	for id := range ownableShips {
		fila, ok := estadisticas[strconv.Itoa(int(id))]
		if !ok {
			continue
		}
		if got := shipAmmo(db.Ship{TemplateID: id}, nil, nil, 1); float64(got) != numero(t, fila, "ammo") {
			t.Errorf("nave %d: munición %d, el cliente %v", id, got, numero(t, fila, "ammo"))
		}
		revisadas++
	}
	if revisadas == 0 {
		t.Fatal("ninguna nave revisada")
	}
	// cada fila de habilidad, con 1 a 3 naves de su tipo en el equipo
	const laffey = 101171
	base := numero(t, estadisticas[strconv.Itoa(laffey)], "ammo")
	esperada := func(habilidad, nivel float64, naves int, equipos []float64) float64 {
		fila, ok := beneficios[fmt.Sprintf("%d%02d", int(habilidad), int(nivel))].(map[string]any)
		if !ok {
			return base
		}
		tipo := numero(t, fila, "type")
		activa := false
		switch tipo {
		case 2:
			limite, hay := elementoLua(fila["limit"], 1)
			activa = !hay || int(limite) == naves
		case 3:
			for i := 1; ; i++ {
				equipo, hay := elementoLua(fila["limit"], i)
				if !hay {
					break
				}
				activa = activa || slices.Contains(equipos, equipo)
			}
		}
		if !activa || (tipo != 2 && tipo != 3) {
			return base
		}
		efecto, _ := elementoLua(fila["effect"], 1)
		return base + efecto
	}
	filas := 0
	for _, id := range clavesNumericas(beneficios) {
		fila := beneficios[strconv.Itoa(id)].(map[string]any)
		habilidad, nivel := numero(t, fila, "skill_id"), numero(t, fila, "lv")
		var equipos []float64
		if limite, hay := elementoLua(fila["limit"], 1); hay && numero(t, fila, "type") == 3 {
			equipos = []float64{limite}
		}
		for naves := 1; naves <= 3; naves++ {
			got := shipAmmo(db.Ship{TemplateID: laffey}, []db.ShipSkill{{SkillID: uint32(habilidad), Level: uint32(nivel)}}, nil, naves)
			if want := esperada(habilidad, nivel, naves, nil); float64(got) != want {
				t.Errorf("habilidad %v nivel %v con %d naves: munición %d, el cliente %v", habilidad, nivel, naves, got, want)
			}
			if len(equipos) > 0 { // tipo 3 con su equipo puesto
				slots := []uint32{uint32(equipos[0]), 0, 0, 0, 0}
				got := shipAmmo(db.Ship{TemplateID: laffey}, []db.ShipSkill{{SkillID: uint32(habilidad), Level: uint32(nivel)}}, slots, naves)
				if want := esperada(habilidad, nivel, naves, equipos); float64(got) != want {
					t.Errorf("habilidad %v nivel %v con el equipo %v: munición %d, el cliente %v", habilidad, nivel, equipos[0], got, want)
				}
			}
		}
		filas++
	}
	if filas < 400 {
		t.Fatalf("solo %d filas de skill_benefit_template", filas)
	}
	// Round Shot (3740): su habilidad 60120 nivel 1 es la fila 6012001 (+1)
	if got, want := shipAmmo(db.Ship{TemplateID: laffey}, nil, []uint32{3740, 0, 0, 0, 0}, 1), esperada(60120, 1, 1, nil); float64(got) != want || want != base+1 {
		t.Errorf("Laffey con Round Shot: munición %d, el cliente %v (ficha %v)", got, want, base)
	}
}

// TestMotor_Mapa_PetroleoApoyoSubmarino: una etapa submarine_support
// (misc_arg; 1601 y 1602) cobra al salir gameset
// submarine_support_oil_consume más si lleva flota de apoyo
// (TrackingCommand: IsSupportSubmarineStage); otra etapa con apoyo, no.
func TestMotor_Mapa_PetroleoApoyoSubmarino(t *testing.T) {
	apoyo := sortieFleets{support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{1}}}}}
	gameset := tablaCliente(t, "gameset")
	extra := numero(t, gameset["submarine_support_oil_consume"], "key_value")
	if got := supportSubmarineOil(chapterTemplates[1601], apoyo); float64(got) != extra || extra == 0 {
		t.Errorf("1601 con apoyo: %d de petróleo más, el cliente %v", got, extra)
	}
	if got := supportSubmarineOil(chapterTemplates[1601], sortieFleets{}); got != 0 {
		t.Errorf("1601 sin apoyo: %d de petróleo más", got)
	}
	if got := supportSubmarineOil(chapterTemplates[1501], apoyo); got != 0 {
		t.Errorf("1501 (apoyo sin submarine_support): %d de petróleo más", got)
	}
}

// beneficioDeItem es ActivityBuff.GetBenefitCondition para un "desc": el
// ítem de su benefit_condition (un número), 0 sin él.
func beneficioDeItem(fila map[string]any) float64 {
	switch v := fila["benefit_condition"].(type) {
	case string:
		n, err := strconv.Atoi(v)
		if err == nil {
			return float64(n)
		}
	case float64:
		return v
	}
	return 0
}

