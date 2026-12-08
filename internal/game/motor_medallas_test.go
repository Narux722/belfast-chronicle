package game

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// Las medallas del cliente que el servidor cuenta de lo que hace el
// comandante (medal_template).
const (
	medallaVictorias = 10011 // Naval Service Medal
	medallaDiarias   = 10021 // Naval Devotion Medal
	medallaNavesMapa = 10031 // Seaborne Explorer Medal
	medallaAfinidad  = 10051 // Rose Vows Award
)

// progresoMedalla es el progreso que el juego recibiría de un nivel de medalla.
func progresoMedalla(t *testing.T, game *Game, commanderID, id uint32) uint32 {
	t.Helper()
	state, err := loadTrophyState(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	return state.info(id).GetProgress()
}

// TestOraculo_Medallas_Tipos: las cuatro medallas generales tienen en el
// cliente el tipo de objetivo y el objetivo que el servidor cuenta. De
// count_inherit, un campo que ningún script del cliente lee, solo se
// comprueba que no contradiga las reglas de las wikis: nombra el nivel
// siguiente en las de misiones diarias y naves de mapa y es 0 en las de EXP
// de facción; también es 0 en las de victorias y afinidad, que conservan su
// cuenta, así que la regla no sale de ese campo.
func TestOraculo_Medallas_Tipos(t *testing.T) {
	cliente := tablaCliente(t, "medal_template")
	fila := func(id string) map[string]any {
		row, _ := cliente[id].(map[string]any)
		if row == nil {
			t.Fatalf("medal_template %s: no está en el cliente", id)
		}
		return row
	}
	numero := func(v any) float64 {
		switch n := v.(type) {
		case float64:
			return n
		case string:
			var f float64
			for _, c := range n {
				if c < '0' || c > '9' {
					return -1
				}
				f = f*10 + float64(c-'0')
			}
			return f
		}
		return -1
	}
	for id, quiero := range map[string][3]float64{
		"10011": {medalTargetSortieWins, 0, 2000},
		"10021": {medalTargetDailyTasks, 0, 100},
		"10031": {medalTargetStageShips, 5, 1},
		"10051": {medalTargetAffinity, 10000, 10},
	} {
		row := fila(id)
		if numero(row["target_type"]) != quiero[0] || numero(row["target_id"]) != quiero[1] || numero(row["target_num"]) != quiero[2] {
			t.Errorf("medal_template %s: tipo %v, objetivo %v, cantidad %v; quería %v", id, row["target_type"], row["target_id"], row["target_num"], quiero)
		}
	}
	if numero(fila("10021")["count_inherit"]) != 10022 || numero(fila("10031")["count_inherit"]) != 10032 {
		t.Error("las medallas de misiones diarias y de naves de mapa heredan la cuenta al nivel siguiente")
	}
	for _, id := range []string{"100631", "100632", "100731", "100931"} {
		if row := fila(id); numero(row["target_type"]) != medalTargetNationExp || numero(row["count_inherit"]) != 0 {
			t.Errorf("medal_template %s: tipo %v, count_inherit %v", id, row["target_type"], row["count_inherit"])
		}
	}
	if numero(fila("10011")["count_inherit"]) != 0 || numero(fila("10051")["count_inherit"]) != 0 {
		t.Error("count_inherit dejó de ser 0 en las medallas de victorias y de afinidad: revisar qué dice el campo")
	}
	// el servidor las encontró todas
	vistas := map[uint32]bool{}
	for _, medal := range countedMedals() {
		vistas[medal.id] = true
	}
	for _, id := range []uint32{medallaVictorias, medallaDiarias, medallaNavesMapa, medallaAfinidad} {
		if !vistas[id] {
			t.Errorf("la medalla %d no está entre las que el servidor cuenta: %v", id, countedMedals())
		}
	}
	// las SSR son la rareza 5 de las naves
	if got := countedMedals(); len(got) == 0 {
		t.Fatal("sin medallas")
	}
}

// TestMotor_Medallas_Contadas: las victorias de las salidas, las misiones
// diarias cobradas (no las de un evento) y las naves SSR que suelta un mapa
// (no las de otra rareza) hacen avanzar su medalla, y el juego recibe el
// progreso (SC_17002).
func TestMotor_Medallas_Contadas(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())

	ssr, rara := uint32(0), uint32(0)
	for id, template := range shipTemplates {
		if _, ok := ownableShips[id]; !ok {
			continue
		}
		switch {
		case template.Rarity == 5 && (ssr == 0 || id < ssr):
			ssr = id
		case template.Rarity == 3 && (rara == 0 || id < rara):
			rara = id
		}
	}
	if ssr == 0 || rara == 0 {
		t.Fatal("sin naves de rareza 5 y 3 en los datos")
	}
	nave := func(id uint32) []*protobuf.DROPINFO {
		return []*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeShip), Id: proto.Uint32(id), Number: proto.Uint32(1)}}
	}

	_, pushes := enTx(t, game, commander.ID, func(tx *Tx) error {
		tx.event(sortieEvents(systemScenario, true)...)
		tx.event(sortieEvents(systemScenario, true)...)
		tx.event(sortieEvents(systemRoutine, false)...)                         // perdida: no es una victoria
		tx.event(TaskEvent{SubType: TaskSubWin, Count: 1})                      // Operation Siren: no es una salida
		tx.event(taskClaimEvents(7203)...)                                      // una misión diaria
		tx.event(taskClaimEvents(7201)...)                                      // otra
		tx.event(TaskEvent{SubType: TaskSubClaimTask, Target: 31013, Count: 1}) // una de evento: no cuenta para la medalla
		tx.event(stageShipEvents(nave(ssr), nave(rara))...)
		return nil
	})
	for id, quiero := range map[uint32]uint32{medallaVictorias: 2, medallaDiarias: 2, medallaNavesMapa: 1} {
		if got := progresoMedalla(t, game, commander.ID, id); got != quiero {
			t.Errorf("medalla %d: %d, quería %d", id, got, quiero)
		}
	}
	avisadas := map[uint32]uint32{}
	for _, push := range pushes {
		if msg, ok := push.(*protobuf.SC_17002); ok {
			for _, info := range msg.GetProgressList() {
				avisadas[info.GetId()] = info.GetProgress()
			}
		}
	}
	if avisadas[medallaVictorias] != 2 || avisadas[medallaDiarias] != 2 || avisadas[medallaNavesMapa] != 1 {
		t.Errorf("SC_17002: %v", avisadas)
	}
	// las tres medallas que cambiaron van en un solo aviso
	avisos := 0
	for _, push := range pushes {
		if _, ok := push.(*protobuf.SC_17002); ok {
			avisos++
		}
	}
	if avisos != 1 {
		t.Errorf("%d SC_17002 por un pedido, quería 1", avisos)
	}
}

// TestMotor_Medallas_ExpDeCualquierEstrella: la EXP de una batalla lleva la
// facción de la nave tenga las estrellas que tenga (una plantilla que no es
// la de 1 estrella, una reforma), y el archivo conoce la facción de un grupo
// aunque no tenga plantilla de 1 estrella.
func TestMotor_Medallas_ExpDeCualquierEstrella(t *testing.T) {
	oficial(t)
	var otra uint32 // una plantilla del Royal Navy que no es la primera estrella
	for _, id := range slices.Sorted(maps.Keys(ownableShips)) {
		if id%10 != 1 && ownableShips[id].Nationality == 2 {
			otra = id
			break
		}
	}
	if otra == 0 {
		t.Fatal("sin plantillas del Royal Navy de más de una estrella")
	}
	if _, primera := shipTemplates[otra]; primera {
		t.Fatalf("la plantilla %d es una primera estrella", otra)
	}
	nave := db.Ship{ID: 7, TemplateID: otra, Level: 10, MaxLevel: 70, Energy: 150}
	stats := []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(7)}}
	got := settleBattleShips(stats, map[uint32]db.Ship{7: nave}, func(db.Ship) uint32 { return 120 }, true, 7, 7)
	if len(got.events) != 1 || got.events[0].SubType != TaskSubSortieExp || got.events[0].Count != 120 || got.events[0].Nation != 2 {
		t.Fatalf("evento de EXP de la plantilla %d: %+v", otra, got.events)
	}
	// el archivo da la facción de cada grupo: la del Archivo del juego
	cliente := tablaCliente(t, "ship_data_group")
	vistos := 0
	for _, fila := range cliente {
		row, _ := fila.(map[string]any)
		grupo, _ := row["group_type"].(float64)
		nacion, _ := row["nationality"].(float64)
		if row == nil || grupo == 0 {
			continue
		}
		vistos++
		if got := groupNationalities()[uint32(grupo)]; float64(got) != nacion {
			t.Fatalf("grupo %v: facción %d en el servidor, %v en el cliente", grupo, got, nacion)
		}
	}
	if vistos < 500 {
		t.Fatalf("solo %d grupos en ship_data_group", vistos)
	}
}

// navesDeNacion son grupos del archivo de una nacionalidad, en orden.
func navesDeNacion(t *testing.T, nacionalidad uint32, cuantos int) []uint32 {
	t.Helper()
	var grupos []uint32
	for grupo := uint32(10000); grupo < 100000 && len(grupos) < cuantos; grupo++ {
		if archiveGroups[grupo] && groupNationalities()[grupo] == nacionalidad {
			grupos = append(grupos, grupo)
		}
	}
	if len(grupos) < cuantos {
		t.Fatalf("solo %d grupos de la nacionalidad %d", len(grupos), nacionalidad)
	}
	return grupos
}

// TestMotor_Medallas_Archivo: la afinidad 100 y las medallas de facción
// salen del archivo: cada nave una vez, con su mejor nivel y afinidad,
// aunque el comandante ya no la tenga.
func TestMotor_Medallas_Archivo(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	var nacion nationTrophy
	for _, n := range nationTrophies {
		if n.nationality == 2 { // Royal Navy: la nave inicial de la prueba es de otra
			nacion = n
		}
	}
	if nacion.level120 == 0 || nacion.intimacy == 0 || nacion.level == 0 {
		t.Fatalf("sin medalla de facción para la nacionalidad 2: %+v", nacion)
	}
	grupos := navesDeNacion(t, 2, 3)
	// tres naves en el archivo (ninguna en el astillero): dos con afinidad
	// 100 o más, dos en el nivel de la medalla
	for i, entrada := range []struct{ afinidad, nivel uint32 }{{10000, nacion.level}, {15000, nacion.level + 5}, {9999, 1}} {
		if _, err := game.DB.AddShipGroup(ctx, db.AddShipGroupParams{CommanderID: commander.ID, GroupID: grupos[i], IntimacyMax: entrada.afinidad, LvMax: entrada.nivel, Star: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := refreshTrophies(ctx, game.DB.Queries, commander.ID); err != nil {
		t.Fatal(err)
	}
	if got := progresoMedalla(t, game, commander.ID, medallaAfinidad); got != 2 {
		t.Errorf("naves con afinidad 100: %d, quería 2", got)
	}
	if got := progresoMedalla(t, game, commander.ID, nacion.level120); got != 2 {
		t.Errorf("naves de la facción en nivel %d: %d, quería 2", nacion.level, got)
	}
	if got := progresoMedalla(t, game, commander.ID, nacion.intimacy); got != 10000+15000+9999 {
		t.Errorf("afinidad de la facción: %d", got)
	}
}

// TestMotor_Medallas_ExpPorNivel: la EXP de batalla de las naves de una
// facción va a la medalla del nivel que se está ganando, y el nivel
// siguiente empieza de cero cuando el anterior se cobra.
func TestMotor_Medallas_ExpPorNivel(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	niveles := nationExpMedals()[2]
	if len(niveles) < 2 {
		t.Fatalf("la medalla de facción de la nacionalidad 2 tiene %d niveles", len(niveles))
	}
	ganar := func(exp uint32) {
		t.Helper()
		enTx(t, game, commander.ID, func(tx *Tx) error {
			tx.event(TaskEvent{SubType: TaskSubSortieExp, Count: exp, Nation: 2})
			tx.event(TaskEvent{SubType: TaskSubSortieExp, Count: 7, Nation: 3}) // otra facción
			return nil
		})
	}
	ganar(1000)
	ganar(500)
	if got := progresoMedalla(t, game, commander.ID, niveles[0][1]); got != 1500 {
		t.Fatalf("EXP del primer nivel: %d, quería 1500", got)
	}
	if got := progresoMedalla(t, game, commander.ID, niveles[1][1]); got != 0 {
		t.Fatalf("el segundo nivel ya tiene EXP sin haber cobrado el primero: %d", got)
	}
	// cobrado el primer nivel, la EXP nueva es del segundo
	if _, err := game.DB.ClaimTrophy(ctx, db.ClaimTrophyParams{CommanderID: commander.ID, TrophyID: niveles[0][0], ClaimedAt: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	ganar(300)
	if got := progresoMedalla(t, game, commander.ID, niveles[0][1]); got != 1500 {
		t.Errorf("EXP del primer nivel después de cobrarlo: %d, quería 1500", got)
	}
	if got := progresoMedalla(t, game, commander.ID, niveles[1][1]); got != 300 {
		t.Errorf("EXP del segundo nivel: %d, quería 300", got)
	}
}
