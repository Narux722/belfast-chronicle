package game

// Oráculos y pruebas de los encuentros del mapa.

import (
	"context"
	"math"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// tasaEmboscadaCliente es Chapter:getAmbushRate portado de
// chapterleveldata.lua sobre la fila del cliente.
func tasaEmboscadaCliente(fila map[string]any, reconocimiento, reduccion float64, pasos, row, column int) float64 {
	ratio, _ := fila["investigation_ratio"].(float64)
	term := ratio / (ratio + reconocimiento) / 4
	extraCasilla, extraEtapa := 0.0, 0.0
	for _, e := range listaLua(fila["ambush_ratio_extra"]) {
		v := listaLua(e)
		switch len(v) {
		case 1:
			extraEtapa = v[0].(float64) / 10000
		case 3:
			if int(v[0].(float64)) == row && int(v[1].(float64)) == column {
				extraCasilla = v[2].(float64) / 10000
			}
		}
	}
	extra := extraCasilla + extraEtapa
	tasa := 0.05 + term*math.Max(float64(pasos-1), 0) + extra
	if extra == 0 {
		tasa -= reduccion
	}
	return math.Min(math.Max(tasa, 0), 1)
}

// TestOraculo_Mapa_TasaEmboscada: la tasa de cada casilla de cada
// etapa con encuentros es la de getAmbushRate del cliente, con distintos
// reconocimientos, pasos y reducción del equipo (1-1: solo (4,3), segura).
func TestOraculo_Mapa_TasaEmboscada(t *testing.T) {
	capitulos := tablaCliente(t, "chapter_template")
	revisadas := 0
	for _, id := range clavesNumericas(capitulos) {
		template := chapterTemplates[uint32(id)]
		fila := capitulos[strconv.Itoa(id)].(map[string]any)
		if template == nil || !template.isAmbush {
			continue
		}
		session := &chapterSession{template: template}
		for _, grid := range template.grids {
			for _, recon := range []float64{0, 40, 160} {
				for _, pasos := range []int{0, 1, 3, 8} {
					for _, reduccion := range []float64{0, 0.05} {
						got := session.ambushRate(groupRecon{afloat: recon, ambushReduce: reduccion}, uint32(pasos), grid.row, grid.column)
						want := tasaEmboscadaCliente(fila, recon, reduccion, pasos, int(grid.row), int(grid.column))
						if math.Abs(got-want) > 1e-9 {
							t.Fatalf("%d (%d,%d) recon %v pasos %d red %v: %v, el cliente %v", id, grid.row, grid.column, recon, pasos, reduccion, got, want)
						}
					}
				}
			}
		}
		revisadas++
	}
	if revisadas < 100 {
		t.Errorf("solo %d etapas con emboscadas", revisadas)
	}
	s := &chapterSession{template: chapterTemplates[101]}
	if s.ambushRate(groupRecon{}, 0, 4, 3) != 1 || s.ambushRate(groupRecon{}, 5, 4, 4) != 0 {
		t.Errorf("1-1: (4,3) %v (segura), (4,4) %v (nunca)", s.ambushRate(groupRecon{}, 0, 4, 3), s.ambushRate(groupRecon{}, 5, 4, 4))
	}
}

// TestOraculo_Mapa_HabilidadDelGato: lo que un gato suma a un
// atributo es getAbilitysAddition del cliente: sus habilidades al nivel
// (updateAbilitys) por las tasas de commander_attribute_template, en la
// fórmula de commander_form; a la evasión no suma (no tiene tasa).
func TestOraculo_Mapa_HabilidadDelGato(t *testing.T) {
	gameset := tablaCliente(t, "gameset")
	atributos := tablaCliente(t, "commander_attribute_template")
	datos := tablaCliente(t, "commander_data_template")
	g := func(k string) float64 { return numero(t, gameset[k], "key_value") }
	revisados := 0
	for _, id := range clavesNumericas(datos) {
		fila := datos[strconv.Itoa(id)].(map[string]any)
		for _, nivel := range []uint32{1, 15, 30} {
			cat := db.Meowfficer{TemplateID: uint32(id), Level: nivel}
			var habilidades [3]float64
			for i, campo := range []string{"command_value", "tactic_value", "support_value"} {
				v := numero(t, fila, campo)
				habilidades[i] = math.Floor(v + v*float64(nivel-1)*g("commander_grow_form_a")/g("commander_grow_form_b"))
			}
			for _, attr := range []string{"air", "dodge"} {
				suma := 0.0
				for i, aid := range []string{"101", "102", "103"} {
					if r, ok := atributos[aid].(map[string]any)["rate_"+attr].(float64); ok && r/10000 > 0 {
						suma += habilidades[i] * r / 10000
					}
				}
				want := math.Round((g("commander_form_a")-g("commander_form_b")/(suma+g("commander_form_c")))*g("commander_form_n")*1000) / 1000
				if got := meowfficerAbilityAddition(cat, attr); math.Abs(got-want) > 1e-9 {
					t.Fatalf("gato %d nivel %d %s: %v, el cliente %v", id, nivel, attr, got, want)
				}
				if attr == "dodge" && want != 0 {
					t.Errorf("gato %d: la evasión suma %v por habilidades", id, want)
				}
			}
		}
		revisados++
		if revisados > 40 {
			break
		}
	}
}

// TestOraculo_Mapa_Reconocimiento: la aviación de un portaaviones de
// nivel 100 con un avión y un gato es Ship:getProperties: floor(floor(ficha
// a su nivel) × (1 + la habilidad del gato / 100)) + la aviación del avión,
// con las tablas del cliente.
func TestOraculo_Mapa_Reconocimiento(t *testing.T) {
	estadisticas := tablaCliente(t, "ship_data_statistics")
	equipos := tablaCliente(t, "equip_data_statistics")
	var portaaviones uint32
	for _, id := range clavesNumericas(estadisticas) {
		fila := estadisticas[strconv.Itoa(id)].(map[string]any)
		if tipo, _ := fila["type"].(float64); tipo == 7 {
			if _, ok := ownableShips[uint32(id)]; ok {
				portaaviones = uint32(id)
				break
			}
		}
	}
	var avion uint32
	var aviacion float64
	for _, id := range clavesNumericas(equipos) {
		fila := equipos[strconv.Itoa(id)].(map[string]any)
		if a, _ := fila["attribute_1"].(string); a == "air" {
			v, ok := fila["value_1"].(float64)
			if texto, esTexto := fila["value_1"].(string); esTexto { // tonumber
				n, err := strconv.ParseFloat(texto, 64)
				v, ok = n, err == nil
			}
			if ok && v > 0 {
				avion, aviacion = uint32(id), v
				break
			}
		}
	}
	if portaaviones == 0 || avion == 0 {
		t.Fatal("sin portaaviones o sin avión con aviación")
	}
	fila := estadisticas[strconv.Itoa(int(portaaviones))].(map[string]any)
	attrs, growth := listaLua(fila["attrs"]), listaLua(fila["attrs_growth"])
	base := attrs[4].(float64) + 99*growth[4].(float64)/1000
	cat := db.Meowfficer{TemplateID: 0, Level: 30}
	for id := range meowfficerTemplates {
		cat.TemplateID = id
		break
	}
	habilidad := meowfficerAbilityAddition(cat, "air")
	want := math.Floor(math.Floor(base)*(1+habilidad/100)) + aviacion
	s := reconShip{ship: db.Ship{TemplateID: portaaviones, Level: 100}, slots: []uint32{avion, 0, 0, 0, 0}}
	if got := shipReconProperty(s, []db.Meowfficer{cat}, nil, reconAir); math.Abs(got-want) > 1e-9 {
		t.Errorf("aviación de %d nivel 100 con %d y un gato: %v, el cliente %v", portaaviones, avion, got, want)
	}
}

// TestMotor_Mapa_EvasionConTecnologia: la evasión de una nave para
// la emboscada (getDodgeSums, getProperties) es la de antes (shipDodge) más,
// con la nave en su estrella máxima, la tecnología de flota de su tipo.
func TestMotor_Mapa_EvasionConTecnologia(t *testing.T) {
	var maxima, otra uint32
	for id, template := range ownableShips {
		if template.Type != 1 || template.StarMax == 0 {
			continue
		}
		if template.Star >= template.StarMax && (maxima == 0 || id < maxima) {
			maxima = id
		}
		if template.Star < template.StarMax && (otra == 0 || id < otra) {
			otra = id
		}
	}
	tech := map[uint32]map[uint32]uint32{shipTypeDestroyer: {techAttrDodge: 7}}
	for _, caso := range []struct {
		plantilla uint32
		suma      float64
	}{{maxima, 7}, {otra, 0}} {
		ship := db.Ship{TemplateID: caso.plantilla, Level: 80, Intimacy: 6000}
		s := reconShip{ship: ship, slots: make([]uint32, shipEquipSlots)}
		antes := shipDodge(ship, s.slots, nil, attrBonus{})
		if got := shipReconProperty(s, nil, tech, reconDodge); got != antes+caso.suma {
			t.Errorf("%d: evasión %v, antes %v (+%v de tecnología)", caso.plantilla, got, antes, caso.suma)
		}
	}
}

// salidaConFlota sale a la etapa con las naves (plantillas) y devuelve el
// juego, el comandante y la sesión guardada.
func salidaConFlota(t *testing.T, etapa uint32, plantillas []uint32) (*Game, uint32, []uint32) {
	t.Helper()
	game, cid, flota := salidaDePrueba(t, etapa, plantillas, 0)
	return game, cid, flota
}

// TestMotor_Mapa_SinEncuentrosConReconocimiento: con una flota cuyo
// reconocimiento (todas sus naves) llega a avoid_require no hay encuentros
// en la salida (GetWillActiveAmbush); por debajo, sí; en limpieza, nunca.
func TestMotor_Mapa_SinEncuentrosConReconocimiento(t *testing.T) {
	ctx := context.Background()
	game, cid, flota := salidaConFlota(t, 304, []uint32{101171})
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	odds, err := game.readEncounterOdds(ctx, cid, session, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !odds.active || odds.recon.all <= 0 || odds.recon.all >= float64(session.template.avoidRequire) {
		t.Fatalf("una Laffey de nivel 1 en 3-4 (avoid_require %d): activos %v, reconocimiento %v", session.template.avoidRequire, odds.active, odds.recon)
	}
	// la misma nave en nivel 120 con afecto alto alcanza el umbral
	ship, _ := shipsByID(ctx, game.DB.Queries, cid, flota)
	s := reconShip{ship: ship[flota[0]], slots: make([]uint32, shipEquipSlots)}
	low := shipReconProperty(s, nil, nil, reconAir) + shipReconProperty(s, nil, nil, reconDodge)
	s.ship.Level = 120
	high := shipReconProperty(s, nil, nil, reconAir) + shipReconProperty(s, nil, nil, reconDodge)
	if high <= low {
		t.Errorf("aviación + evasión a nivel 120 (%v) no supera la de nivel 1 (%v)", high, low)
	}
	session.template = &chapterTemplate{}
	*session.template = *chapterTemplates[304]
	session.template.avoidRequire = uint32(odds.recon.all)
	if odds, _ := game.readEncounterOdds(ctx, cid, session, 1); odds.active {
		t.Error("con el reconocimiento en avoid_require hubo encuentros")
	}
	session.template.avoidRequire = chapterTemplates[304].avoidRequire
	session.info.LoopFlag = proto.Uint32(1)
	if odds, _ := game.readEncounterOdds(ctx, cid, session, 1); odds.active {
		t.Error("en limpieza hubo encuentros")
	}
}

// TestMotor_Mapa_AtaqueAereo: con ambush_event_ratio el encuentro es
// la caja 3001 (BoxAirStrike) en su peso; OpBox le saca a cada nave a flote
// lo de la capa (5 %, el effect_id de la caja 3001) sin hundirla, y el movimiento con
// encuentro deja step_count en 0 (NeedClearStep).
func TestMotor_Mapa_AtaqueAereo(t *testing.T) {
	ctx := context.Background()
	game, cid, flota := salidaConFlota(t, 304, []uint32{101171, 101171})
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	cierto := &chapterTemplate{}
	*cierto = *session.template
	cierto.airStrikes = [][2]uint32{{3001, 10000}}
	cierto.ambushRatios = []ambushRatio{{anyCell: true, ratio: 10000}}
	session.template = cierto
	group := session.info.MainGroupList[0]
	group.StepCount = proto.Uint32(4)
	for _, cell := range session.info.CellList { // los enemigos al azar pueden cerrar el paso
		if isEnemyCell(cell) {
			setCell(cell, attachNone, 0, cellFlagActive)
		}
	}
	var destino [2]uint32
	for _, grid := range cierto.grids {
		if grid.kind == 0 && grid.walkable && session.encounterCell(grid.row, grid.column) != nil && session.findPath(group.GetPos().GetRow(), group.GetPos().GetColumn(), grid.row, grid.column) != nil {
			destino = [2]uint32{grid.row, grid.column}
			break
		}
	}
	r := session.move(1, destino[0], destino[1], encounterOdds{active: true})
	if len(r.GetMapUpdate()) != 1 || r.GetMapUpdate()[0].GetItemType() != attachBox || r.GetMapUpdate()[0].GetItemId() != 3001 {
		t.Fatalf("encuentro: %v", r.GetMapUpdate())
	}
	if group.GetStepCount() != 0 {
		t.Errorf("step_count %d tras el encuentro (el cliente lo pone en 0)", group.GetStepCount())
	}
	session.template = chapterTemplates[304]
	group.ShipList[0].HpRant = proto.Uint32(5000)
	group.ShipList[1].HpRant = proto.Uint32(500)
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	box := operacion(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opBox), GroupId: proto.Uint32(1)})
	if box.GetResult() != 0 || len(box.GetShipUpdate()) != 2 {
		t.Fatalf("abrir el ataque aéreo: result %d, %v", box.GetResult(), box.GetShipUpdate())
	}
	vidas := map[uint32]uint32{}
	for _, s := range box.GetShipUpdate() {
		vidas[s.GetId()] = s.GetHpRant()
	}
	// 5 % de la vida máxima (map_strikes.json, el effect_id 5 de la caja 3001)
	if vidas[flota[0]] != 4500 || vidas[flota[1]] != 1 {
		t.Errorf("tras el ataque aéreo: %v (4500 y 1: nunca hunde)", vidas)
	}
}
