//go:build !core

package game

import (
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_BatallasDelJefeDeEvento: Spring Festive Fiasco (5178, r05). Las
// etapas normales (SYSTEM_ACT_BOSS 8) dan contribución con cada victoria y
// los premios de las 15 del día o de las canjeadas con un ticket (cmd 1); el
// EX (9) cobra su ticket al empezar y da contribución por rango; el desafío
// (15) manda su puntaje (SC_26033) y cuenta la misión "Custom Challenge". El
// servidor contestaba SC_40004 vacío (auditoría estática B).
func TestMotor_BatallasDelJefeDeEvento(t *testing.T) {
	rot := rotacionCon(t, 5178)
	if rot == "" {
		t.Skip("ninguna rotación abre 5178")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	page := activityConfigs[5178]
	config, ok := actBossConfigs()[page.ConfigID]
	if !ok || len(config.NormalStages) != 3 {
		t.Fatalf("activity_event_worldboss %d: %+v", page.ConfigID, config)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	var flota []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for range 3 {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			flota = append(flota, ship.GetId())
		}
		if err := tx.AddResource(config.Ticket, 2); err != nil {
			return err
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	pelear := func(system, etapa, score uint32) (*protobuf.SC_40004, []enviado) {
		t.Helper()
		client := clienteFalso(c.ID)
		if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(system), Data: proto.Uint32(etapa), ShipIdList: flota}); err != nil {
			t.Fatal(err)
		}
		if r := primero[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
			return &protobuf.SC_40004{Result: proto.Uint32(r.GetResult())}, nil
		}
		var stats []*protobuf.STATISTICSINFO
		for _, id := range flota {
			stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000), DamageCaused: proto.Uint32(1000)})
		}
		client = clienteFalso(c.ID)
		if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(system), Data: proto.Uint32(etapa), Score: proto.Uint32(score), Statistics: stats}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_40004](t, client, 40004), enviados(t, client)
	}
	cuanto := func(r *protobuf.SC_40004, kind, id uint32) uint32 {
		for _, d := range r.GetDropInfo() {
			if d.GetType() == kind && d.GetId() == id {
				return d.GetNumber()
			}
		}
		return 0
	}
	facil := config.NormalStages[0]
	r, _ := pelear(systemActBoss, facil, scoreS)
	if r.GetResult() != 0 || len(r.GetShipExpList()) != 3 {
		t.Fatalf("Easy: resultado %d, EXP de %d naves", r.GetResult(), len(r.GetShipExpList()))
	}
	if got := cuanto(r, dropTypeResource, config.DamageResource); got != 30 {
		t.Errorf("Easy dio %d de contribución, la wiki dice 30", got)
	}
	if cuanto(r, dropTypeResource, ResourceGold) == 0 {
		t.Errorf("Easy sin las monedas del premio del día: %v", r.GetDropInfo())
	}
	// un ticket por una victoria con premio extra
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.buyActBossBonus(page, facil, time.Now()) })
	lists, _ := activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	tomadas, extra := actBossBonusToday(lists[page.ID], time.Now())
	if tomadas[facil] != 1 || extra[facil] != 1 {
		t.Fatalf("después de un premio y un canje: tomadas %v, extra %v", tomadas, extra)
	}
	pelear(systemActBoss, facil, scoreS)
	lists, _ = activityKeyValues(t.Context(), game.DB.Queries, c.ID)
	if tomadas, extra = actBossBonusToday(lists[page.ID], time.Now()); tomadas[facil] != 1 || extra[facil] != 0 {
		t.Errorf("la victoria tenía que gastar primero el canjeado: tomadas %v, extra %v", tomadas, extra)
	}
	// sin premios del día: solo la contribución
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, page.ID, actBossBonusTaken, facil, config.dropNum(facil))
	})
	r, _ = pelear(systemActBoss, facil, scoreS)
	if cuanto(r, dropTypeResource, ResourceGold) != 0 || cuanto(r, dropTypeResource, config.DamageResource) != 30 {
		t.Errorf("sin premios del día: %v", r.GetDropInfo())
	}
	// el EX cobra su ticket (queda 1 de 2: uno se canjeó)
	r, _ = pelear(systemHPShareActBoss, config.ExExpedition, scoreS)
	if r.GetResult() != 0 || cuanto(r, dropTypeResource, config.DamageResource) != 320 {
		t.Fatalf("EX: resultado %d, premios %v", r.GetResult(), r.GetDropInfo())
	}
	if r, _ := pelear(systemHPShareActBoss, config.ExExpedition, scoreS); r.GetResult() == 0 {
		t.Error("el EX empezó sin tickets")
	}
	// el desafío: puntaje y misión
	r, msgs := pelear(systemActBossSP, config.ExExpedition+1, scoreS)
	if r.GetResult() != 0 {
		t.Fatalf("desafío: %d", r.GetResult())
	}
	puntaje := false
	for _, m := range msgs {
		if p, ok := m.Msg.(*protobuf.SC_26033); ok && p.GetPoint() == 3000 {
			puntaje = true
		}
	}
	if !puntaje {
		t.Error("el desafío no mandó SC_26033 con el daño hecho")
	}
}

// TestMotor_ValleyHospital_EtapasYPistas: Letters from Valley Hospital (5871,
// tipo 123, r08) pelea sus etapas con SYSTEM_BOSS_SINGLE_VARIABLE (17). El
// servidor las mandaba al handleFinishStage genérico: SC_40004 vacío, sin
// PT, sin etapa ganada, sin gastar el Tenko Group Badge y sin contar las
// pistas (las 105 tareas ocultas sub_type 9006 de 5877), así que el libro de
// pistas no se abría nunca. Ahora:
//   - CS_40001 guarda los objetivos de investigación (data2) y rechaza los
//     que la etapa no ofrece, repetidos o de más (strategy_id, strategy_num);
//   - la victoria da el PT de la etapa (481) con +5 % por objetivo y 300 más
//     con un badge (extra_param 1) en la ESP, guarda la etapa en data2_list,
//     gasta el badge (data1 - 1) y cuenta cada tarea 9006 de la etapa cuyos
//     objetivos tuvo la batalla, que después se cobra (CS_20205).
//
// El sistema va como 17 literal para que la prueba compile y falle sin el
// arreglo.
func TestMotor_ValleyHospital_EtapasYPistas(t *testing.T) {
	const (
		pagina  = 5871
		tareas  = 5877
		paginaP = 5873 // la página del PT (activity_event_pt 5873: pt 481)
		sistema = 17   // SYSTEM_BOSS_SINGLE_VARIABLE
		badge   = 65561
		pt      = 481
	)
	rot := rotacionCon(t, pagina)
	if rot == "" {
		t.Skip("ninguna rotación abre 5871")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	ctx := t.Context()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	var flota []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for _, plantilla := range []uint32{101171, 101171, 101171} {
			ship, err := tx.AddShip(plantilla)
			if err != nil {
				return err
			}
			flota = append(flota, ship.GetId())
		}
		if err := tx.AddResource(ResourceOil, 5000); err != nil {
			return err
		}
		// dos Tenko Group Badges (virtual_type 101: data1 de la página)
		return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, badge, 2)})
	})
	expedicion := func(enemigo uint32) uint32 { return bossSingleEnemies()[enemigo].ExpeditionID }
	empezar := func(enemigo uint32, objetivos []uint32) uint32 {
		t.Helper()
		client := clienteFalso(c.ID)
		if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(sistema), Data: proto.Uint32(expedicion(enemigo)), Data2: objetivos, ShipIdList: flota}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_40002](t, client, 40002).GetResult()
	}
	pelear := func(enemigo uint32, objetivos []uint32, score, extra uint32) *protobuf.SC_40004 {
		t.Helper()
		if r := empezar(enemigo, objetivos); r != 0 {
			t.Fatalf("CS_40001 de %d con %v: result %d", enemigo, objetivos, r)
		}
		var stats []*protobuf.STATISTICSINFO
		for _, id := range flota {
			stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000)})
		}
		client := clienteFalso(c.ID)
		if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(sistema), Data: proto.Uint32(expedicion(enemigo)),
			Score: proto.Uint32(score), Statistics: stats, ExtraParam: proto.Uint32(extra)}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_40004](t, client, 40004)
	}
	ptDe := func(r *protobuf.SC_40004) uint32 {
		total := uint32(0)
		for _, drop := range r.GetDropInfo() {
			if drop.GetType() == dropTypeResource && drop.GetId() == pt {
				total += drop.GetNumber()
			}
		}
		return total
	}
	pagina5871 := func() *protobuf.ACTIVITYINFO {
		t.Helper()
		commander, err := game.DB.GetCommander(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		lista, err := game.activityList(ctx, commander)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range lista.GetActivityList() {
			if info.GetId() == pagina {
				return info
			}
		}
		t.Fatal("5871 no está en SC_11200")
		return nil
	}
	progreso := func() map[uint32]uint32 {
		t.Helper()
		activities, err := game.activityTaskLists(ctx, game.DB.Queries, c.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		tareasDe := map[uint32]uint32{}
		for _, activity := range activities {
			if activity.id != tareas {
				continue
			}
			for _, task := range activity.tasks {
				tareasDe[task.taskID] = task.progress
			}
		}
		return tareasDe
	}
	ptPagina := func() uint32 {
		t.Helper()
		state, err := activityState(ctx, game.DB.Queries, c.ID, activityConfigs[paginaP])
		if err != nil {
			t.Fatal(err)
		}
		return state.Data1
	}
	if got := pagina5871().GetData1(); got != 2 {
		t.Fatalf("badges al empezar: %d, se dieron 2", got)
	}
	ptAntes := ptPagina()

	// objetivos que la etapa no ofrece, de más o repetidos (T1 de día: 2001,
	// strategy_num 2): rechazados
	for _, malos := range [][]uint32{{201301, 201302, 201303}, {201319}, {201301, 201301}} {
		if r := empezar(2001, malos); r == 0 {
			t.Errorf("CS_40001 de 2001 con %v aceptado", malos)
		}
	}

	// T1 de día con Regular Patrols y Visitor Restrictions: 30 + 10 %
	r := pelear(2001, []uint32{201301, 201304}, scoreS, 0)
	if r.GetResult() != 0 || len(r.GetShipExpList()) != len(flota) {
		t.Fatalf("T1 de día: result %d, EXP de %d naves", r.GetResult(), len(r.GetShipExpList()))
	}
	if got := ptDe(r); got != 33 {
		t.Errorf("PT de T1 de día con 2 objetivos: %d, se esperaba 33 (%v)", got, r.GetDropInfo())
	}
	if pasadas := pagina5871().GetData2List(); !slices.Contains(pasadas, expedicion(2001)) {
		t.Errorf("data2_list sin 1901001: %v", pasadas)
	}
	p := progreso()
	for tarea, esperado := range map[uint32]uint32{
		21501: 1, // cualquier etapa
		21516: 1, // T1 con Regular Patrols y Visitor Restrictions
		21576: 1, // T1 con Regular Patrols
		21600: 1, // cualquier etapa de día
		21519: 0, // T1 con Regular Patrols, Strange Noises y Nurse Station: no
		21504: 0, // atardecer o noche: no
		21507: 0, // ESP: no
	} {
		if p[tarea] != esperado {
			t.Errorf("tarea %d: progreso %d, se esperaba %d", tarea, p[tarea], esperado)
		}
	}

	// ESP con los cuatro objetivos del despacho del doctor y un badge:
	// 150 + 20 % + 300
	r = pelear(2013, []uint32{201301, 201302, 201303, 201319}, scoreS, 1)
	if got := ptDe(r); r.GetResult() != 0 || got != 480 {
		t.Errorf("ESP con badge: result %d, PT %d, se esperaba 480", r.GetResult(), got)
	}
	if got := pagina5871().GetData1(); got != 1 {
		t.Errorf("badges después de usar uno: %d", got)
	}
	// ESP sin objetivos ni badge: 150, el badge queda
	r = pelear(2013, nil, scoreA, 0)
	if got := ptDe(r); got != 150 {
		t.Errorf("ESP sin objetivos: PT %d, se esperaba 150", got)
	}
	// una derrota con badge: nada, y el badge queda
	r = pelear(2013, []uint32{201301}, scoreC, 1)
	if r.GetResult() != 0 || len(r.GetDropInfo()) != 0 {
		t.Errorf("derrota en ESP: result %d, premios %v", r.GetResult(), r.GetDropInfo())
	}
	if got := pagina5871().GetData1(); got != 1 {
		t.Errorf("badges después de una derrota: %d", got)
	}
	p = progreso()
	for tarea, esperado := range map[uint32]uint32{
		21501: 3, // tres victorias
		21504: 2, // atardecer, noche o ESP
		21507: 2, // ESP
		21510: 1, // ESP con el despacho del doctor
		21513: 0, // ESP con el subsuelo: no
		21516: 1,
	} {
		if p[tarea] != esperado {
			t.Errorf("tarea %d: progreso %d, se esperaba %d", tarea, p[tarea], esperado)
		}
	}
	if got := ptPagina() - ptAntes; got != 33+480+150 {
		t.Errorf("PT de la página 5873: +%d, se esperaba %d", got, 33+480+150)
	}

	// la pista se cobra (ClueMapScene: CS_20205), la siguiente todavía no
	cobrar := func(tarea uint32) uint32 {
		t.Helper()
		client := clienteFalso(c.ID)
		if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(tareas), TaskIds: []uint32{tarea}}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_20206](t, client, 20206).GetResult()
	}
	if r := cobrar(21501); r != 0 {
		t.Errorf("cobrar la pista 21501 (2 victorias): result %d", r)
	}
	if r := cobrar(21502); r == 0 {
		t.Error("se cobró la pista 21502 (5 victorias) con 3")
	}
}
