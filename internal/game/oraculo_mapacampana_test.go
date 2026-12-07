package game

// Oráculos y pruebas del mapa de campaña:
// lo que el cliente calcula o lee del mapa, con su código portado y citado,
// contra el motor.

import (
	"context"
	"fmt"
	"maps"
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

// submarinoDePrueba es la primera nave submarina que se puede tener.
func submarinoDePrueba(t *testing.T) uint32 {
	t.Helper()
	var ids []uint32
	for id, ship := range ownableShips {
		if slices.Contains(subShipTypes, ship.Type) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("ninguna nave submarina")
	}
	return slices.Min(ids)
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

// configLimpieza es Chapter:getConfig con isLoop (model/vo/chapter.lua): el
// campo de chapter_template_loop salvo que falte o sea "&&", si no el de
// chapter_template.
func configLimpieza(base, loop map[string]any, campo string) any {
	if v, ok := loop[campo]; ok && v != "&&" {
		return v
	}
	return base[campo]
}

// listaNormal es una lista de enteros del motor como la deja normalizar.
func listaNormal[T ~int | ~uint32](lista []T) map[string]any {
	m := map[string]any{}
	for i, v := range lista {
		m[strconv.Itoa(i+1)] = float64(v)
	}
	return m
}

// TestOraculo_Mapa_ModoLimpieza: cada capítulo con fila en
// chapter_template_loop tiene su plantilla de modo limpieza y en ella cada
// campo que el motor usa vale lo que Chapter:getConfig devuelve con isLoop:
// casillas, oleadas, jefe, emboscadas y evasión.
func TestOraculo_Mapa_ModoLimpieza(t *testing.T) {
	bases := tablaCliente(t, "chapter_template")
	loops := tablaCliente(t, "chapter_template_loop")
	revisadas := 0
	for _, id := range clavesNumericas(loops) {
		clave := strconv.Itoa(id)
		base, ok := bases[clave].(map[string]any)
		if !ok {
			continue // capítulo que el cliente ya no tiene
		}
		loop := loops[clave].(map[string]any)
		plantilla := chapterLoopTemplates[uint32(id)]
		if plantilla == nil {
			t.Errorf("%d: sin plantilla de modo limpieza", id)
			continue
		}
		revisadas++
		casillas := map[string]any{}
		for i, g := range plantilla.grids {
			casillas[strconv.Itoa(i+1)] = map[string]any{"1": float64(g.row), "2": float64(g.column), "3": g.walkable, "4": float64(g.kind)}
		}
		pesos := map[string]any{}
		for i, e := range plantilla.enemies {
			pesos[strconv.Itoa(i+1)] = map[string]any{"1": float64(e.id), "2": float64(e.weight)}
		}
		esperado := func(campo string) any {
			v := configLimpieza(base, loop, campo)
			switch campo {
			case "grids": // el transitable del cliente es booleano o 0/1
				casillas := map[string]any{}
				for k, g := range v.(map[string]any) {
					fila := g.(map[string]any)
					copia := map[string]any{"1": fila["1"], "2": fila["2"], "3": fila["3"], "4": fila["4"]}
					if n, ok := fila["3"].(float64); ok {
						copia["3"] = n != 0
					}
					casillas[k] = copia
				}
				return casillas
			case "expedition_id_weight_list": // el motor guarda id y peso
				pesos := map[string]any{}
				for k, e := range v.(map[string]any) {
					fila := e.(map[string]any)
					pesos[k] = map[string]any{"1": fila["1"], "2": fila["2"]}
				}
				return pesos
			}
			return v
		}
		ambush := 0.0
		if plantilla.isAmbush {
			ambush = 1
		}
		for _, c := range []struct {
			campo string
			motor any
		}{
			{"grids", casillas},
			{"expedition_id_weight_list", pesos},
			{"enemy_refresh", listaNormal(plantilla.enemyRefresh)},
			{"elite_refresh", listaNormal(plantilla.eliteRefresh)},
			{"elite_expedition_list", listaNormal(plantilla.elites)},
			{"boss_expedition_id", listaNormal(plantilla.bosses)},
			{"boss_refresh", float64(plantilla.bossRefresh)},
			{"is_ambush", ambush},
			{"ambush_expedition_list", listaNormal(plantilla.ambushes)},
			{"avoid_ratio", float64(plantilla.avoidRatio)},
			{"ammo_total", float64(plantilla.ammoTotal)},
		} {
			if !igualNormal(c.motor, esperado(c.campo)) {
				t.Errorf("%d %s: el motor tiene %v, el cliente lee %v", id, c.campo, c.motor, esperado(c.campo))
			}
		}
	}
	if revisadas < 1000 {
		t.Fatalf("solo %d capítulos con modo limpieza (el cliente tiene 1015)", revisadas)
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

// TestOraculo_Mapa_ItemDeOperacion (parte C): qué etapas aceptan el
// plan de alta eficiencia (61001) es Chapter:GetSpItems (model/vo/
// chapter.lua): una fila "desc" de benefit_buff_template en su
// special_operation_list (leída con getConfig: en limpieza, la de
// chapter_template_loop) cuya benefit_condition es el ítem. Sus buffs, los
// de usage_arg (los que lee TrackingCommand.CalculateSpItemMoreCostRate).
func TestOraculo_Mapa_ItemDeOperacion(t *testing.T) {
	const plan = 61001
	bases := tablaCliente(t, "chapter_template")
	loops := tablaCliente(t, "chapter_template_loop")
	buffs := tablaCliente(t, "benefit_buff_template")
	items := tablaCliente(t, "item_data_statistics")
	acepta := func(lista any) bool {
		for i := 1; ; i++ {
			id, hay := elementoLua(lista, i)
			if !hay {
				return false
			}
			fila, ok := buffs[strconv.Itoa(int(id))].(map[string]any)
			if ok && fila["benefit_type"] == "desc" && beneficioDeItem(fila) == plan {
				return true
			}
		}
	}
	conPlan := 0
	for _, id := range clavesNumericas(bases) {
		base := bases[strconv.Itoa(id)].(map[string]any)
		if got, want := stageTakesItem(chapterTemplates[uint32(id)], plan), acepta(base["special_operation_list"]); got != want {
			t.Errorf("%d normal: el motor acepta el plan %v, el cliente %v", id, got, want)
		}
		loop, ok := loops[strconv.Itoa(id)].(map[string]any)
		if !ok || chapterLoopTemplates[uint32(id)] == nil {
			continue
		}
		want := acepta(configLimpieza(base, loop, "special_operation_list"))
		if got := stageTakesItem(chapterLoopTemplates[uint32(id)], plan); got != want {
			t.Errorf("%d limpieza: el motor acepta el plan %v, el cliente %v", id, got, want)
		}
		if want {
			conPlan++
		}
	}
	if conPlan < 800 { // 879 en 9.3.397: las 1155 filas con [47, 48] menos las de capítulos que el cliente ya no tiene
		t.Errorf("solo %d etapas aceptan el plan en limpieza", conPlan)
	}
	fila := items[strconv.Itoa(plan)].(map[string]any)
	if got, want := fmt.Sprint(operationItems()[plan]), fmt.Sprint([]uint32{5, 8, 9, 47, 48}); got != want || fila["usage_arg"] != "[5,8,9,47,48]" {
		t.Errorf("buffs del plan: %s, el cliente %v", got, fila["usage_arg"])
	}
}

// TestMotor_Mapa_PlanConBonoDelDia (parte C): el cliente no deja usar
// el plan en una etapa a la que le queda bono del día (GetActiveSPItemID:
// GetRestDailyBonus > 0); con el bono gastado, sí.
func TestMotor_Mapa_PlanConBonoDelDia(t *testing.T) {
	ctx := context.Background()
	var etapa *chapterTemplate
	var veces uint32
	for _, id := range slices.Sorted(maps.Keys(chapterLoopTemplates)) {
		template := chapterLoopTemplates[id]
		if rest, _ := chapterDailyBonus(template, 0); rest > 0 && stageTakesItem(template, 61001) {
			etapa, veces = template, rest
			break
		}
	}
	if etapa == nil {
		t.Fatal("ninguna etapa con bono del día que acepte el plan")
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	if _, err := sortieOperationBuffs(ctx, game.DB.Queries, c.ID, etapa, 61001); !refused(err) {
		t.Errorf("%d con bono del día: el plan entra (%v), el cliente no lo deja", etapa.id, err)
	}
	progreso, err := chapterProgress(ctx, game.DB.Queries, c.ID, etapa.id)
	if err != nil {
		t.Fatal(err)
	}
	progreso.TodayDefeatCount = veces
	if err := game.DB.Queries.SaveChapterProgress(ctx, db.SaveChapterProgressParams(progreso)); err != nil {
		t.Fatal(err)
	}
	if buffs, err := sortieOperationBuffs(ctx, game.DB.Queries, c.ID, etapa, 61001); err != nil || len(buffs) == 0 {
		t.Errorf("%d con el bono gastado: %v, %v; el cliente deja usar el plan", etapa.id, buffs, err)
	}
}
