package game

// Oráculos y pruebas del mapa de campaña:
// lo que el cliente calcula o lee del mapa, con su código portado y citado,
// contra el motor.

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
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

// TestMotor_Mapa_FlotaSubmarina: una salida a 3-4 (submarine_num 1)
// con una flota de submarinos la pone en el mapa (submarine_group_list) en
// la casilla de salida del submarino (grids tipo 16), con
// ammo_submarine + la suma de getShipAmmo de sus naves (getFleetAmmo); la
// flota de superficie, con ammo_total + la mayor. En una batalla en la que el
// submarino apoya (sus naves vienen en las estadísticas de CS_40003), la
// flota cobra el petróleo de fin de sus naves a flote antes de la batalla
// (getShips(false): una hundida no paga) y el submarino suma el de las
// suyas, x GetExtraCostRate; el submarino toma la vida con la que terminó y
// gasta una munición (battlegatescenario.lua Exit, chapterleveldata.lua
// writeBack).
func TestMotor_Mapa_FlotaSubmarina(t *testing.T) {
	ctx := context.Background()
	plantillas := tablaCliente(t, "ship_data_template")
	estadisticas := tablaCliente(t, "ship_data_statistics")
	niveles := tablaCliente(t, "ship_level")
	capitulos := tablaCliente(t, "chapter_template")
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	const laffey = 101171
	sub := submarinoDePrueba(t)
	var flota []uint32
	var submarino uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(laffey)
			if err != nil {
				return err
			}
			flota = append(flota, ship.GetId())
		}
		ship, err := tx.AddShip(sub)
		if err != nil {
			return err
		}
		submarino = ship.GetId()
		return tx.AddResource(ResourceOil, 5000)
	})
	client := clienteFalso(c.ID)
	salida := &protobuf.CS_13101{Id: proto.Uint32(304), Fleet: &protobuf.FLEET_INFO{
		Id:            proto.Uint32(1),
		MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: flota}},
		SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{submarino}}},
	}}
	antes := recursos(t, game, c.ID)[ResourceOil]
	if err := game.handleTracking13101(client, salida); err != nil {
		t.Fatal(err)
	}
	r := primero[*protobuf.SC_13102](t, client, 13102)
	if r.GetResult() != 0 {
		t.Fatalf("salida a 3-4 con submarino rechazada: %d", r.GetResult())
	}
	capitulo := capitulos["304"].(map[string]any)
	if got, want := antes-recursos(t, game, c.ID)[ResourceOil], numero(t, capitulo, "oil"); float64(got) != want {
		t.Errorf("la salida cobró %d de petróleo, el cliente %v", got, want)
	}
	info := r.GetCurrentChapter()
	if len(info.GetSubmarineGroupList()) != 1 {
		t.Fatalf("submarine_group_list con %d flotas, el cliente espera 1", len(info.GetSubmarineGroupList()))
	}
	grupo := info.GetSubmarineGroupList()[0]
	var salidaSub []uint32
	for _, cell := range chapterTemplates[304].grids {
		if cell.kind == gridBornSub {
			salidaSub = append(salidaSub, cell.row, cell.column)
		}
	}
	if len(salidaSub) < 2 || grupo.GetPos().GetRow() != salidaSub[0] || grupo.GetPos().GetColumn() != salidaSub[1] {
		t.Errorf("el submarino entra en %v, la casilla de salida del submarino es %v", grupo.GetPos(), salidaSub)
	}
	if got, want := grupo.GetBullet(), numero(t, capitulo, "ammo_submarine")+numero(t, estadisticas[strconv.Itoa(int(sub))], "ammo"); float64(got) != want {
		t.Errorf("el submarino entra con %d de munición, el cliente %v", got, want)
	}
	if got, want := info.GetMainGroupList()[0].GetBullet(), numero(t, capitulo, "ammo_total")+numero(t, estadisticas[strconv.Itoa(laffey)], "ammo"); float64(got) != want {
		t.Errorf("la flota entra con %d de munición, el cliente %v", got, want)
	}

	// una batalla con apoyo del submarino; la segunda Laffey, hundida antes
	session, err := loadChapter(ctx, game.DB.Queries, c.ID)
	if err != nil || session == nil {
		t.Fatalf("sin capítulo activo: %v", err)
	}
	var enemigo *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			enemigo = cell
			break
		}
	}
	if enemigo == nil {
		t.Fatal("3-4 sin enemigos al entrar")
	}
	session.info.MainGroupList[0].Pos = cellPos(enemigo.GetPos().GetRow(), enemigo.GetPos().GetColumn())
	session.info.MainGroupList[0].ShipList[1].HpRant = proto.Uint32(0)
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: enemigo.ItemId, ShipIdList: flota[:1]}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
		t.Fatalf("CS_40001 rechazado: %d", r.GetResult())
	}
	municion := grupo.GetBullet()
	fin := func(plantilla uint32) float64 {
		return math.Floor(numero(t, plantillas[strconv.Itoa(int(plantilla))], "oil_at_end") * numero(t, niveles["1"], "fight_oil_ratio") / 10000)
	}
	esperado := fin(laffey) + fin(sub) // nivel 1, fuera de modo limpieza (sin tope)
	despuesInicio := recursos(t, game, c.ID)[ResourceOil]
	stats := []*protobuf.STATISTICSINFO{
		{ShipId: proto.Uint32(flota[0]), HpRest: proto.Uint32(10000)},
		{ShipId: proto.Uint32(flota[1]), HpRest: proto.Uint32(0)},
		{ShipId: proto.Uint32(submarino), HpRest: proto.Uint32(4321)},
	}
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: enemigo.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	if got := float64(despuesInicio - recursos(t, game, c.ID)[ResourceOil]); got != esperado {
		t.Errorf("al ganar se cobró %v de petróleo, el cliente descuenta %v (la Laffey a flote y el submarino)", got, esperado)
	}
	session, err = loadChapter(ctx, game.DB.Queries, c.ID)
	if err != nil || session == nil {
		t.Fatalf("sin capítulo activo después de la batalla: %v", err)
	}
	apoyo := session.info.GetSubmarineGroupList()[0]
	if apoyo.GetBullet() != municion-1 {
		t.Errorf("el submarino quedó con %d de munición, el cliente le resta 1 de %d", apoyo.GetBullet(), municion)
	}
	if hp := apoyo.GetShipList()[0].GetHpRant(); hp != 4321 {
		t.Errorf("el submarino quedó con %d de vida, terminó la batalla con 4321", hp)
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

// TestMotor_Mapa_ModoLimpieza_Salida: una salida con loop_flag 1 a un
// capítulo terminado corre sobre su fila de modo limpieza, también al
// volver a cargarla; sin terminarlo, sobre chapter_template y con
// loop_flag 0. En difícil (10101, 1-1 difícil: enemy_refresh [0],
// boss_refresh 0) el jefe está desde el principio y no hay otros enemigos.
func TestMotor_Mapa_ModoLimpieza_Salida(t *testing.T) {
	ctx := context.Background()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	var ids []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		ids = append(ids, ship.GetId())
		return tx.AddResource(ResourceOil, 1000)
	})
	salir := func(loop uint32) (*protobuf.SC_13102, *chapterSession) {
		t.Helper()
		client := clienteFalso(c.ID)
		pedido := &protobuf.CS_13101{Id: proto.Uint32(101), LoopFlag: proto.Uint32(loop), Fleet: &protobuf.FLEET_INFO{
			Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}},
		}}
		if err := game.handleTracking13101(client, pedido); err != nil {
			t.Fatal(err)
		}
		r := primero[*protobuf.SC_13102](t, client, 13102)
		session, err := loadChapter(ctx, game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := game.DB.Queries.DeleteChapterState(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
		return r, session
	}

	r, session := salir(1)
	if r.GetResult() != 0 || r.GetCurrentChapter().GetLoopFlag() != 0 || session.template != chapterTemplates[101] {
		t.Fatalf("1-1 sin terminar con loop_flag 1: resultado %d, loop_flag %d, plantilla de limpieza %v",
			r.GetResult(), r.GetCurrentChapter().GetLoopFlag(), session.template == chapterLoopTemplates[101])
	}
	if err := game.DB.Queries.SaveChapterProgress(ctx, db.SaveChapterProgressParams{CommanderID: c.ID, ChapterID: 101, Progress: 100}); err != nil {
		t.Fatal(err)
	}
	r, session = salir(1)
	if r.GetResult() != 0 || r.GetCurrentChapter().GetLoopFlag() != 1 {
		t.Fatalf("1-1 terminado con loop_flag 1: resultado %d, loop_flag %d", r.GetResult(), r.GetCurrentChapter().GetLoopFlag())
	}
	if session.template != chapterLoopTemplates[101] || session.template.isAmbush {
		t.Errorf("la salida cargada no corre sobre la fila de modo limpieza de 1-1 (sin emboscadas)")
	}
	if _, session = salir(0); session.template != chapterTemplates[101] {
		t.Errorf("una salida normal a 1-1 terminado no corre sobre chapter_template")
	}

	// 1-1 difícil
	contar := func(info *protobuf.CURRENTCHAPTERINFO) (enemigos, jefes int) {
		for _, cell := range info.GetCellList() {
			switch cell.GetItemType() {
			case attachEnemy, attachElite:
				enemigos++
			case attachBoss:
				jefes++
			}
		}
		return
	}
	equipo := []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}}
	if e, j := contar(newChapter(chapterTemplateFor(10101, true), mainFleets(equipo), 0)); e != 0 || j != 1 {
		t.Errorf("1-1 difícil en modo limpieza: %d enemigos y %d jefes al entrar, el cliente espera solo el jefe", e, j)
	}
	if e, j := contar(newChapter(chapterTemplateFor(10101, false), mainFleets(equipo), 0)); e == 0 || j != 0 {
		t.Errorf("1-1 difícil normal: %d enemigos y %d jefes al entrar", e, j)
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

// TestMotor_Mapa_PlanAltaEficiencia (parte C): una salida en modo
// limpieza con el plan (operation_item 61001) responde operation_buff con
// sus buffs, gasta un plan (removeItemById, 1) y el petróleo de la salida
// × GetExtraCostRate (1 + more_oil 100 %); sus batallas cobran el petróleo
// de inicio y de fin × 2 (el de fin, con el tope de limpieza) y la moral ×
// 2 (Entrance: battle_consume_energy × GetExtraCostRate). Sin modo
// limpieza, o sin planes en la bolsa, la salida se rechaza sin cobrar nada.
func TestMotor_Mapa_PlanAltaEficiencia(t *testing.T) {
	ctx := context.Background()
	const plan, laffey = 61001, 101171
	plantillas := tablaCliente(t, "ship_data_template")
	niveles := tablaCliente(t, "ship_level")
	capitulo := tablaCliente(t, "chapter_template")["101"].(map[string]any)
	gameset := tablaCliente(t, "gameset")
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	var ids []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(laffey)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		if err := tx.AddItem(plan, 1); err != nil {
			return err
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	if err := game.DB.Queries.SaveChapterProgress(ctx, db.SaveChapterProgressParams{CommanderID: c.ID, ChapterID: 101, Progress: 100}); err != nil {
		t.Fatal(err)
	}
	planes := func() uint32 {
		filas, err := game.DB.Queries.ListItems(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, fila := range filas {
			if fila.ItemID == plan {
				return fila.Count
			}
		}
		return 0
	}
	var client *connection.Client
	salir := func(loop uint32) *protobuf.SC_13102 {
		t.Helper()
		client = clienteFalso(c.ID)
		pedido := &protobuf.CS_13101{Id: proto.Uint32(101), LoopFlag: proto.Uint32(loop), OperationItem: proto.Uint32(plan), Fleet: &protobuf.FLEET_INFO{
			Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}},
		}}
		if err := game.handleTracking13101(client, pedido); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_13102](t, client, 13102)
	}

	antes := recursos(t, game, c.ID)[ResourceOil]
	if r := salir(0); r.GetResult() == 0 || recursos(t, game, c.ID)[ResourceOil] != antes || planes() != 1 {
		t.Fatalf("salida normal con el plan: resultado %d, petróleo %d de %d, planes %d (el cliente no lo manda: la etapa normal no lo acepta)",
			r.GetResult(), recursos(t, game, c.ID)[ResourceOil], antes, planes())
	}
	r := salir(1)
	if r.GetResult() != 0 {
		t.Fatalf("salida en limpieza con el plan rechazada: %d", r.GetResult())
	}
	if got := fmt.Sprint(r.GetCurrentChapter().GetOperationBuff()); got != "[5 8 9 47 48]" {
		t.Errorf("operation_buff %s, el cliente espera los del plan [5 8 9 47 48]", got)
	}
	if got, want := antes-recursos(t, game, c.ID)[ResourceOil], 2*numero(t, capitulo, "oil"); float64(got) != want {
		t.Errorf("la salida cobró %d de petróleo, el cliente %v (× 2)", got, want)
	}
	if planes() != 0 {
		t.Errorf("quedan %d planes, el cliente gasta 1", planes())
	}

	// una batalla
	session, err := loadChapter(ctx, game.DB.Queries, c.ID)
	if err != nil || session == nil {
		t.Fatalf("sin capítulo activo: %v", err)
	}
	var enemigo *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) && !expeditionTemplates[cell.GetItemId()].isBoss() {
			enemigo = cell
			break
		}
	}
	if enemigo == nil {
		t.Fatal("1-1 en limpieza sin enemigos comunes al entrar")
	}
	session.info.MainGroupList[0].Pos = cellPos(enemigo.GetPos().GetRow(), enemigo.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	moral := func() []uint32 {
		naves, err := shipsByID(ctx, game.DB.Queries, c.ID, ids)
		if err != nil {
			t.Fatal(err)
		}
		return []uint32{naves[ids[0]].Energy, naves[ids[1]].Energy}
	}
	moralAntes := moral()
	antes = recursos(t, game, c.ID)[ResourceOil]
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: enemigo.ItemId, ShipIdList: ids}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
		t.Fatalf("CS_40001 rechazado: %d", r.GetResult())
	}
	inicio := 2 * numero(t, plantillas[strconv.Itoa(laffey)], "oil_at_start")
	finCrudo := 2 * math.Floor(numero(t, plantillas[strconv.Itoa(laffey)], "oil_at_end")*numero(t, niveles["1"], "fight_oil_ratio")/10000)
	tope := 9999.0
	if limite, hay := elementoLua(capitulo["use_oil_limit"], 1); hay {
		tope = limite
	}
	fin := 2 * math.Max(0, math.Min(tope-inicio, finCrudo)) // getFleetCost: math.clamp(tope - inicio, 0, fin), todo × 2
	inicio *= 2
	despuesInicio := recursos(t, game, c.ID)[ResourceOil]
	if got := float64(antes - despuesInicio); got != inicio {
		t.Errorf("al empezar se cobró %v de petróleo, el cliente %v (× 2)", got, inicio)
	}
	porBatalla := 2 * numero(t, gameset["battle_consume_energy"], "key_value")
	for i, m := range moral() {
		if float64(moralAntes[i]-m) != porBatalla {
			t.Errorf("la nave %d perdió %d de moral, el cliente %v (× 2)", i, moralAntes[i]-m, porBatalla)
		}
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range ids {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000)})
	}
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: enemigo.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	if got := float64(despuesInicio - recursos(t, game, c.ID)[ResourceOil]); got != fin {
		t.Errorf("al ganar se cobró %v de petróleo, el cliente %v (× 2, con el tope de limpieza %v)", got, fin, tope)
	}

	// sin planes en la bolsa
	if err := game.DB.Queries.DeleteChapterState(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	antes = recursos(t, game, c.ID)[ResourceOil]
	if r := salir(1); r.GetResult() == 0 || recursos(t, game, c.ID)[ResourceOil] != antes {
		t.Errorf("salida con el plan sin tenerlo: resultado %d, petróleo %d de %d", r.GetResult(), recursos(t, game, c.ID)[ResourceOil], antes)
	}
}

// TestOraculo_Mapa_VentanaDelEvento: el cliente no sale a una etapa
// de un mapa de evento (Map:isActivity, expedition_data_by_map type 3, 4, 5
// u 8) que no es del Archivo (isRemaster) fuera de inActTime (act_id 0, o
// su actividad abierta: chapterleveldata.lua). Para cada etapa, con el tipo
// de mapa y el act_id de las tablas del cliente y las actividades abiertas
// del servidor (las que lista), el motor rechaza las mismas; y una salida a
// una de ellas se rechaza sin cobrar.
func TestOraculo_Mapa_VentanaDelEvento(t *testing.T) {
	capitulos := tablaCliente(t, "chapter_template")
	mapas := tablaCliente(t, "expedition_data_by_map")
	ahora := time.Now()
	// la prueba necesita etapas de evento abiertas y cerradas: si hoy no hay
	// ningún evento abierto, abre el de la primera etapa de evento
	var primera uint32
	algunaAbierta := false
	for _, id := range clavesNumericas(capitulos) {
		if chapterTemplates[uint32(id)] == nil || isRemasterChapter(uint32(id)) {
			continue
		}
		fila := capitulos[strconv.Itoa(id)].(map[string]any)
		tipo := numero(t, mapas[strconv.Itoa(int(numero(t, fila, "map")))], "type")
		act := uint32(numero(t, fila, "act_id"))
		if !slices.Contains([]float64{3, 4, 5, 8}, tipo) || act == 0 {
			continue
		}
		if _, abierta := openActivity(act, ahora); abierta {
			algunaAbierta = true
			break
		}
		if _, existe := activityConfigs[act]; existe && primera == 0 {
			primera = act
		}
	}
	if !algunaAbierta && primera != 0 {
		vieja := activityConfigs[primera]
		abierta := vieja
		abierta.Time = gamedata.Window{Always: true}
		activityConfigs[primera] = abierta
		t.Cleanup(func() { activityConfigs[primera] = vieja })
	}
	var cerrada uint32
	abiertas, cerradas := 0, 0
	for _, id := range clavesNumericas(capitulos) {
		template := chapterTemplates[uint32(id)]
		if template == nil {
			continue
		}
		fila := capitulos[strconv.Itoa(id)].(map[string]any)
		tipo := numero(t, mapas[strconv.Itoa(int(numero(t, fila, "map")))], "type")
		act := numero(t, fila, "act_id")
		want := false
		if slices.Contains([]float64{3, 4, 5, 8}, tipo) && !isRemasterChapter(uint32(id)) && act != 0 {
			_, abierta := openActivity(uint32(act), ahora)
			want = !abierta
			if abierta {
				abiertas++
			} else {
				cerradas++
				if cerrada == 0 {
					cerrada = uint32(id)
				}
			}
		}
		if got := eventStageClosed(template, ahora); got != want {
			t.Errorf("%d (mapa tipo %v, act_id %v): cerrada %v, el cliente %v", id, tipo, act, got, want)
		}
	}
	if abiertas == 0 || cerradas == 0 {
		t.Fatalf("etapas de evento: %d abiertas y %d cerradas; la prueba necesita de las dos", abiertas, cerradas)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	var ids []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		ids = append(ids, ship.GetId())
		return tx.AddResource(ResourceOil, 1000)
	})
	antes := recursos(t, game, c.ID)[ResourceOil]
	client := clienteFalso(c.ID)
	if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(cerrada), Fleet: &protobuf.FLEET_INFO{
		Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}},
	}}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_13102](t, client, 13102); r.GetResult() == 0 || recursos(t, game, c.ID)[ResourceOil] != antes {
		t.Errorf("salida a %d (evento cerrado): resultado %d, petróleo %d de %d", cerrada, r.GetResult(), recursos(t, game, c.ID)[ResourceOil], antes)
	}
}

// TestMotor_Mapa_SalidaConNaveEnComision: con una nave de la flota en
// una comisión el servidor oficial responde 3010 (trackingcommand.lua:
// "levelScene_tracking_error_3001") y no cobra nada; sin ella, sale.
func TestMotor_Mapa_SalidaConNaveEnComision(t *testing.T) {
	ctx := context.Background()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, fecha(2026, 12, 2, 12, 0))
	var ids []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		return tx.AddResource(ResourceOil, 1000)
	})
	if err := game.DB.Queries.AddCommission(ctx, db.AddCommissionParams{CommanderID: c.ID, CollectionID: 1}); err != nil {
		t.Fatal(err)
	}
	if err := game.DB.Queries.AddCommissionShip(ctx, db.AddCommissionShipParams{CommanderID: c.ID, CollectionID: 1, Pos: 1, ShipID: ids[1]}); err != nil {
		t.Fatal(err)
	}
	salir := func(naves []uint32) uint32 {
		t.Helper()
		client := clienteFalso(c.ID)
		if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(101), Fleet: &protobuf.FLEET_INFO{
			Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: naves}},
		}}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_13102](t, client, 13102).GetResult()
	}
	antes := recursos(t, game, c.ID)[ResourceOil]
	if r := salir(ids); r != 3010 || recursos(t, game, c.ID)[ResourceOil] != antes {
		t.Errorf("salida con una nave en comisión: resultado %d (el oficial 3010), petróleo %d de %d", r, recursos(t, game, c.ID)[ResourceOil], antes)
	}
	if r := salir(ids[:1]); r != 0 {
		t.Errorf("salida sin la nave en comisión: resultado %d", r)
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
