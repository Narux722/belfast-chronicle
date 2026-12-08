package game

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOraculo_Sirena_RaicesDeLaHistoria: las misiones de
// historia que solo dan eventos raíz (eventos de "mapas" que
// world_chapter_random no tiene, que ningún efecto pone ni ninguna misión
// nombra) son las cinco que el motor pone, cada una con la misión que la
// precede. Y ninguna otra misión de historia depende de un evento raíz que
// el motor ignore: o la encadena un next_task o la da una raíz conocida.
func TestOraculo_Sirena_RaicesDeLaHistoria(t *testing.T) {
	esperadas := map[uint32][2]uint32{ // misión: {raíz, la misión que la precede (0: la espera otra)}
		2010: {20900, 2004},
		2110: {21900, 2105},
		2210: {22900, 2205},
		2310: {23600, 2305},
		2150: {21000, 0},
	}
	if got := slices.Sorted(maps.Keys(worldStoryRoots())); !slices.Equal(got, slices.Sorted(maps.Keys(esperadas))) {
		t.Fatalf("misiones con raíz: %v, se esperaban %v", got, slices.Sorted(maps.Keys(esperadas)))
	}
	for task, e := range esperadas {
		root := worldStoryRoots()[task]
		if root.event != e[0] || root.after != e[1] {
			t.Errorf("misión %d: raíz %d tras %d, se esperaba %d tras %d", task, root.event, root.after, e[0], e[1])
		}
	}
	if chain := worldStoryRoots()[2150].chain; !slices.Contains(chain, 21010) || !slices.Contains(chain, 21020) {
		t.Errorf("la cadena de 21000 tiene que incluir 21010 y 21020: %v", chain)
	}

	// las misiones de historia que da cada evento huérfano de un "mapa" que no existe
	encadenadas := map[uint32]bool{}
	for _, config := range worldTasks {
		for _, id := range config.NextTask {
			encadenadas[id] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(worldEvents)) {
		family := id / 100
		if family < 200 || family >= 1000 || worldSpawnedEvents[id] || worldTaskEvents[id] {
			continue
		}
		if _, ok := worldRandomMaps[family]; ok {
			continue
		}
		for _, task := range storyTasksGiven(storyChain(id, nil)) {
			if _, ok := worldStoryRoots()[task]; !ok && !encadenadas[task] {
				t.Errorf("la misión de historia %d solo la da el evento huérfano %d, que el motor no pone", task, id)
			}
		}
	}
}

// mundoDePrueba guarda un mundo activado en el mapa activo mapID, con las
// misiones dadas.
func mundoDePrueba(t *testing.T, game *Game, commanderID, mapID uint32, tasks ...worldTask) {
	t.Helper()
	_, _, err := game.commit(context.Background(), commanderID, func(tx *Tx) error {
		state, err := tx.worldState(time.Now())
		if err != nil {
			return err
		}
		state.MapID = mapID
		state.EnterMapID = mapID
		state.ActivateTime = uint32(time.Now().Unix())
		state.Count.Activations = 1
		state.Count.Progress = 25
		state.Tasks = tasks
		return tx.saveWorldState(state)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// eventosEn son los eventos de un mapa guardado del comandante.
func eventosEn(t *testing.T, game *Game, commanderID, randomID uint32) []uint32 {
	t.Helper()
	m, err := loadWorldMap(context.Background(), game.DB.Queries, commanderID, randomID)
	if err != nil {
		t.Fatal(err)
	}
	if m == nil {
		return nil
	}
	var ids []uint32
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// TestMotor_Sirena_HistoriaSigueTrasElCapitulo: entregar "Chapter
// 1-6 Outpost" (2004) pone 20900 en el mapa activo y se lo avisa al juego
// (SC_33105); sus efectos automáticos dan la 2010 (1-SP). Antes la historia
// terminaba ahí. Con la 2004 sin entregar, o la 2010 ya dada, no se pone.
func TestMotor_Sirena_HistoriaSigueTrasElCapitulo(t *testing.T) {
	const zona = 32 // el fin del 1-6 deja la flota en la zona 32
	if _, ok := worldRandomMaps[zona]; !ok {
		t.Fatal("sin el mapa 32 en world_chapter_random")
	}
	now := time.Now()

	t.Run("al entregar la 2004", func(t *testing.T) {
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, now)
		mundoDePrueba(t, game, c.ID, zona, worldTask{ID: 2004, AcceptTime: 1, Progress: 1})
		client := clienteFalso(c.ID)
		if err := game.handleWorldSubmitTask(client, &protobuf.CS_33207{TaskId: proto.Uint32(2004)}); err != nil {
			t.Fatal(err)
		}
		if r := primero[*protobuf.SC_33208](t, client, 33208); r.GetResult() != 0 {
			t.Fatalf("entregar la 2004: result %d", r.GetResult())
		}
		if got := eventosEn(t, game, c.ID, zona); !slices.Contains(got, 20900) {
			t.Fatalf("el mapa 32 no tiene 20900 tras entregar la 2004: %v", got)
		}
		push := primero[*protobuf.SC_33105](t, client, 33105)
		if push == nil || len(push.GetPosList()) == 0 {
			t.Fatal("sin SC_33105 con la casilla de 20900")
		}
		// otra vez el estado del mundo (CS_33000): no lo duplica
		if err := game.handleWorldState(clienteFalso(c.ID), &protobuf.CS_33000{}); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, id := range eventosEn(t, game, c.ID, zona) {
			if id == 20900 {
				n++
			}
		}
		if n != 1 {
			t.Errorf("20900 está %d veces en el mapa 32", n)
		}
		// el juego corre los efectos automáticos de la casilla uno por uno
		// (OpReqEvent) hasta que 20900 termina: las dos historias, la 2010, las
		// 3101-3103 y las marcas del mapa (en un mapa recién hecho, antes los
		// del controlador de la zona, que está en la misma casilla)
		celda := push.GetPosList()[0]
		for i := 0; i < 80 && slices.Contains(eventosEn(t, game, c.ID, zona), 20900); i++ {
			op := clienteFalso(c.ID)
			if err := game.handleWorldMapOp(op, &protobuf.CS_33103{
				Act:     proto.Uint32(worldReqEvent),
				GroupId: proto.Uint32(0),
				PosList: []*protobuf.CHAPTERCELLPOS_P33{{Row: proto.Uint32(celda.GetPos().GetRow()), Column: proto.Uint32(celda.GetPos().GetColumn())}},
			}); err != nil {
				t.Fatal(err)
			}
			if r := primero[*protobuf.SC_33104](t, op, 33104); r.GetResult() != 0 {
				t.Fatalf("operación %d en la casilla de 20900: result %d", i+1, r.GetResult())
			}
		}
		_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
			state, err := tx.worldState(time.Now())
			if err != nil {
				return err
			}
			if task := state.task(2010); task == nil || !task.alive() {
				t.Errorf("la 2010 (1-SP) no quedó en curso: %+v", task)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := eventosEn(t, game, c.ID, zona); slices.Contains(got, 20900) {
			t.Errorf("20900 sigue en el mapa con todos sus efectos corridos: %v", got)
		}
	})

	t.Run("con la 2004 en curso", func(t *testing.T) {
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, now)
		mundoDePrueba(t, game, c.ID, zona, worldTask{ID: 2004, AcceptTime: 1})
		if err := game.handleWorldState(clienteFalso(c.ID), &protobuf.CS_33000{}); err != nil {
			t.Fatal(err)
		}
		if got := eventosEn(t, game, c.ID, zona); slices.Contains(got, 20900) {
			t.Errorf("20900 puesto con la 2004 sin entregar: %v", got)
		}
	})

	t.Run("con la 2010 ya dada", func(t *testing.T) {
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, now)
		mundoDePrueba(t, game, c.ID, zona, worldTask{ID: 2004, AcceptTime: 1, SubmitTime: 2, Progress: 1}, worldTask{ID: 2010, AcceptTime: 3})
		if err := game.handleWorldState(clienteFalso(c.ID), &protobuf.CS_33000{}); err != nil {
			t.Fatal(err)
		}
		if got := eventosEn(t, game, c.ID, zona); slices.Contains(got, 20900) {
			t.Errorf("20900 puesto con la 2010 ya dada: %v", got)
		}
	})

	t.Run("un mundo trabado de antes", func(t *testing.T) {
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, now)
		mundoDePrueba(t, game, c.ID, zona, worldTask{ID: 2004, AcceptTime: 1, SubmitTime: 2, Progress: 1})
		if err := game.handleWorldState(clienteFalso(c.ID), &protobuf.CS_33000{}); err != nil {
			t.Fatal(err)
		}
		if got := eventosEn(t, game, c.ID, zona); !slices.Contains(got, 20900) {
			t.Errorf("el mundo trabado tras la 2004 no recibe 20900 al entrar: %v", got)
		}
	})
}

// TestMotor_Sirena_ExpansionDeFlotasEnLiverpool: con "Chapter 2-1
// Assemble!" (2100) en curso, que espera la 2150, el motor pone 21000 en
// Liverpool (su following_random 2); mientras su cadena (21010, 21020) sigue
// en el mapa no lo vuelve a poner.
func TestMotor_Sirena_ExpansionDeFlotasEnLiverpool(t *testing.T) {
	const liverpool = 2
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	mundoDePrueba(t, game, c.ID, liverpool,
		worldTask{ID: 2010, AcceptTime: 1, SubmitTime: 2, Progress: 1},
		worldTask{ID: 2100, AcceptTime: 3})
	if err := game.handleWorldState(clienteFalso(c.ID), &protobuf.CS_33000{}); err != nil {
		t.Fatal(err)
	}
	if got := eventosEn(t, game, c.ID, liverpool); !slices.Contains(got, 21000) {
		t.Fatalf("Liverpool sin 21000 con la 2100 en curso: %v", got)
	}
	// 21000 ya corrió y dejó 21010: no se vuelve a poner
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		m, err := tx.worldMap(state, liverpool)
		if err != nil {
			return err
		}
		m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachEvent && a.ID == 21000 })
		m.addAttachment(newWorldEvent(21010, 7, 5))
		return tx.saveWorldMap(m)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := game.handleWorldState(clienteFalso(c.ID), &protobuf.CS_33000{}); err != nil {
		t.Fatal(err)
	}
	if got := eventosEn(t, game, c.ID, liverpool); slices.Contains(got, 21000) {
		t.Errorf("21000 vuelto a poner con 21010 en el mapa: %v", got)
	}
}

// TestOraculo_Sirena_EtapasDeLaHistoria: las etapas de los mapas de
// historia salen de las tablas: el evento de entrada de cada etapa después
// de la primera, con los disparadores que dispara la anterior y que nadie
// consume.
func TestOraculo_Sirena_EtapasDeLaHistoria(t *testing.T) {
	esperadas := map[uint32][]uint32{
		20201: {202000}, // el tutorial: el escáner antes de NY City
		20601: {206000}, // 1-5
		20701: {207000}, // 1-6, tres etapas más
		20702: {207001},
		20703: {207002},
		21101: {211000}, // 2-2
		21501: {215000}, // 2-6: los peones, después el jefe (215020) abre el epílogo
		21502: {215020},
		22501: {225000}, // 3-6: 225020 del jefe final no abre nada
		23501: {235000}, // 4-6
		26402: {264000}, // 5-5
	}
	stages := worldStoryStages()
	for id, gates := range esperadas {
		if got := stages[id]; !slices.Equal(got, gates) {
			t.Errorf("etapa %d: disparadores %v, se esperaban %v", id, got, gates)
		}
	}
	for _, first := range []uint32{20200, 20600, 20700, 21100} {
		if _, ok := stages[first]; ok {
			t.Errorf("la primera etapa %d no espera nada", first)
		}
	}
	// los centros de investigación sin disparadores no tienen etapas
	for _, id := range []uint32{82611, 82612, 86600, 86615} {
		if _, ok := stages[id]; ok {
			t.Errorf("%d no es una etapa", id)
		}
	}
	// las 23 etapas de los 18 mapas con disparadores
	if len(stages) != 23 {
		t.Errorf("%d etapas en los mapas de historia, se esperaban 23", len(stages))
	}
}

// TestMotor_Sirena_EtapasSeAbrenConLosPeones: el mapa 206 (1-5) empieza
// con su primera etapa (20600) y sin la segunda (20601); la segunda llega en
// la operación en que el último peón de la primera dispara 206000, en el
// pos_list de esa respuesta, y no antes.
func TestMotor_Sirena_EtapasSeAbrenConLosPeones(t *testing.T) {
	const mapa = 206
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	mundoDePrueba(t, game, c.ID, mapa)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		m, err := tx.worldMap(state, mapa)
		if err != nil {
			return err
		}
		ids := eventosDe(m)
		if !slices.Contains(ids, 20600) || slices.Contains(ids, 20601) {
			t.Fatalf("el mapa 206 nuevo: %v (se esperaba 20600 sin 20601)", ids)
		}
		op := &worldOp{tx: tx, now: now, state: state, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		// la entrada 20600 ya corrió (el juego la corre sola al entrar) y
		// puso sus peones; queda uno con su disparador pendiente: no abre
		m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachEvent && a.ID == 20600 })
		m.addAttachment(newWorldEvent(20610, 8, 3))
		op.happened.Triggers = []uint32{206000}
		op.releaseStoryStages()
		if slices.Contains(eventosDe(m), 20601) {
			t.Fatal("20601 abierto con un peón que todavía dispara 206000")
		}
		// el último peón ya disparó: abre, y su casilla va en la respuesta
		m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID == 20610 })
		op.releaseStoryStages()
		if !slices.Contains(eventosDe(m), 20601) {
			t.Fatal("20601 no se abrió con el último 206000")
		}
		if len(op.cells) == 0 {
			t.Error("la casilla de 20601 no se marcó para el pos_list")
		}
		// un mapa hecho antes de las etapas (todas puestas, algunas ya
		// jugadas): no se vuelve a abrir nada
		viejo := *m
		viejo.Generation = worldMapGeneration
		viejo.Attachments = slices.DeleteFunc(slices.Clone(m.Attachments), func(a *worldAttachment) bool { return a.ID == 20601 })
		opViejo := &worldOp{tx: tx, now: now, state: state, m: &viejo, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		opViejo.happened.Triggers = []uint32{206000}
		opViejo.releaseStoryStages()
		if slices.Contains(eventosDe(&viejo), 20601) {
			t.Error("20601 vuelto a abrir en un mapa hecho antes de las etapas")
		}
		// otra vez: no lo duplica
		op.releaseStoryStages()
		n := 0
		for _, id := range eventosDe(m) {
			if id == 20601 {
				n++
			}
		}
		if n != 1 {
			t.Errorf("20601 está %d veces", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestMotor_Sirena_TutorialEsperaAlEscaner: en el tutorial (mapa 202)
// el nodo 20252, que está desde el principio, dispara 202000 como los nodos
// del escáner 20250 y 20251, que llegan recién al vencer al peón 20230. La
// etapa de NY City (20201) espera a esos: con 20230 en el mapa no se abre
// aunque 20252 ya haya disparado (el bot lo mostró: la flota se iba a NY
// City sin pasar por el escáner).
func TestMotor_Sirena_TutorialEsperaAlEscaner(t *testing.T) {
	const mapa = 202
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	mundoDePrueba(t, game, c.ID, mapa)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		m, err := tx.worldMap(state, mapa)
		if err != nil {
			return err
		}
		ids := eventosDe(m)
		if !slices.Contains(ids, 20230) || !slices.Contains(ids, 20252) || slices.Contains(ids, 20201) {
			t.Fatalf("el mapa 202 nuevo: %v (se esperaban 20230 y 20252, sin 20201)", ids)
		}
		quitar := func(id uint32) {
			m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachEvent && a.ID == id })
		}
		op := &worldOp{tx: tx, now: now, state: state, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		op.happened.Triggers = []uint32{202000}
		quitar(20252) // el nodo de recursos ya disparó
		op.releaseStoryStages()
		if slices.Contains(eventosDe(m), 20201) {
			t.Fatal("20201 abierto con el peón 20230 sin vencer (el escáner todavía no llegó)")
		}
		quitar(20230) // vencido: llegaron y dispararon los nodos del escáner
		op.releaseStoryStages()
		if !slices.Contains(eventosDe(m), 20201) {
			t.Fatal("20201 no se abrió con todo el escáner hecho")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestMotor_Sirena_TutorialEntraEnSuBolsillo: en el tutorial (mapa
// 202) las flotas llegan junto a su entrada 20200 (7, 2), dentro del
// bolsillo de abajo a la izquierda donde está 20220 (4, 1); antes llegaban
// a (0, 10), del otro lado de los muros, y el tutorial no se podía jugar.
func TestMotor_Sirena_TutorialEntraEnSuBolsillo(t *testing.T) {
	random := worldRandomMaps[202]
	m := generateWorldMap(202, random.Templates[0][0], 1)
	cells := worldStartCells(m, 2)
	if len(cells) != 2 {
		t.Fatalf("casillas de llegada: %v", cells)
	}
	for _, cell := range cells {
		if cell[0] < 3 || cell[1] > 2 {
			t.Errorf("una flota llega a %v, fuera del bolsillo de la entrada (filas 3-7, columnas 0-2)", cell)
		}
	}
	// un mapa de historia con la entrada en (0, 0) sigue con la regla de antes
	if _, ok := storyArrival(generateWorldMap(206, worldRandomMaps[206].Templates[0][0], 1)); ok {
		t.Error("el mapa 206 (entrada en (0, 0)) no tiene casilla de llegada propia")
	}
}

func eventosDe(m *worldMap) []uint32 {
	var ids []uint32
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// TestMotor_Sirena_ReinicioConservaHistoria: el reinicio mensual
// conserva las misiones de historia, en curso (2603, capítulo 5) y
// entregadas (2004); sigue conservando las de investigación (3101) y
// tirando las diarias (210000).
func TestMotor_Sirena_ReinicioConservaHistoria(t *testing.T) {
	state := &worldState{MapID: 32, Tasks: []worldTask{
		{ID: 2004, AcceptTime: 1, SubmitTime: 2, Progress: 1},
		{ID: 2603, AcceptTime: 3},
		{ID: 3101, AcceptTime: 4},
		{ID: 210000, AcceptTime: 5},
	}}
	state.Count.Progress = 150
	next := state.reset(time.Now())
	var ids []uint32
	for _, task := range next.Tasks {
		ids = append(ids, task.ID)
	}
	for _, want := range []uint32{2004, 2603, 3101} {
		if !slices.Contains(ids, want) {
			t.Errorf("el reinicio tiró la misión %d: quedan %v", want, ids)
		}
	}
	if slices.Contains(ids, 210000) {
		t.Errorf("el reinicio conservó la diaria 210000: %v", ids)
	}
	if task := next.task(2603); task == nil || !task.alive() {
		t.Errorf("la 2603 no sigue en curso: %+v", task)
	}
}

// TestMotor_Sirena_ReemplazosNoVanDeEntrada: los eventos que trae un
// reemplazo (39, 51) o una elección (38) no se ponen de entrada: el cartel
// "después" de Memphis (26013) no está en el mapa 260 recién hecho, ni el
// destino 5102 de 39 [5100, 5102] cuenta como evento de entrada.
func TestMotor_Sirena_ReemplazosNoVanDeEntrada(t *testing.T) {
	for _, id := range []uint32{26013, 5102} {
		if !worldSpawnedEvents[id] {
			t.Errorf("%d no figura entre los eventos que se ponen después", id)
		}
	}
	random, ok := worldRandomMaps[260]
	if !ok || len(random.Templates) == 0 {
		t.Fatal("sin el mapa 260")
	}
	m := generateWorldMap(260, random.Templates[0][0], 1)
	if ids := eventosDe(m); slices.Contains(ids, 26013) {
		t.Errorf("26013 puesto de entrada en el mapa 260: %v", ids)
	}
}

// TestMotor_Sirena_PuertosSinMisiones: un puerto oficial no ofrece
// misiones (task_list vacío desde 2022-01: los pools de world_port_data eran
// las 37 diarias y se vaciaron). Cada misión de investigación (server_type
// 2) la da algún evento con su efecto tipo 5, así que ninguna queda sin
// camino: las de cada capítulo, los eventos de cierre (20900 da 3101).
func TestMotor_Sirena_PuertosSinMisiones(t *testing.T) {
	state := &worldState{MapID: 1}
	state.Count.Progress = 300
	for _, port := range []uint32{1, 2, 3, 4} {
		if got := state.portTasks(port); len(got) != 0 {
			t.Errorf("el puerto %d ofrece %v", port, got)
		}
	}
	dadas := map[uint32]bool{}
	for _, ev := range worldEvents {
		for _, id := range ev.Effect {
			if effect := worldEffects[id]; effect.EffectType == worldEffectAcceptTask {
				if p := paramUints(effectParams(effect)); len(p) > 0 {
					dadas[p[0]] = true
				}
			}
		}
	}
	for id, config := range worldTasks {
		if config.ServerType == worldTaskServerPort && !dadas[id] {
			t.Errorf("la misión de investigación %d no la da ningún evento", id)
		}
	}
	if !slices.Contains(storyChain(20900, nil), 20900) || !dadas[3101] {
		t.Error("3101 tiene que salir del cierre del capítulo 1 (20900)")
	}
}

// TestMotor_Minijuegos_SinEquipoQueElClienteNoTiene:
// el premio final de un minijuego no da el equipo 2 del marcador [3, 2, 1]
// (sin fila en equip_data_template: el depósito del juego dejaba de cargar).
func TestMotor_Minijuegos_SinEquipoQueElClienteNoTiene(t *testing.T) {
	if _, ok := equipTemplates[2]; ok {
		t.Skip("el equipo 2 tiene plantilla en estos datos")
	}
	hub, ok := miniGameHub[54]
	if !ok || hub.Reward == 0 {
		t.Fatal("sin el hub 54 (actividad 5202) con premio")
	}
	for _, drop := range clientHoldableDrops(hub.ultimate) {
		if drop[0] == dropTypeEquip && drop[1] == 2 {
			t.Fatalf("el premio final del hub 54 sigue dando el equipo 2: %v", hub.ultimate)
		}
	}
	if got := clientHoldableDrops([][]uint32{{dropTypeEquip, 2, 1}, {1, 1, 100}}); len(got) != 1 || got[0][0] != 1 {
		t.Errorf("filtro: %v", got)
	}
}

// TestOraculo_Sirena_PracticasEnforcer: las prácticas Enforcer empiezan con
// los eventos de su familia que ningún efecto trae, uno por entrada de su
// grilla (los muros, en todas sus casillas), como manda la tabla del cliente;
// antes tenían enemigos y cajas al azar. X250 no está al empezar.
func TestOraculo_Sirena_PracticasEnforcer(t *testing.T) {
	esperado := map[uint32][]uint32{
		44000: {7022000, 7022001, 7022002, 7022100, 7022110, 7022200, 7022210, 7022300, 7022305, 7022310, 7022315, 7022320, 7022325, 7022330, 7022335, 7022340, 7022500},
		44001: {7023000, 7023001, 7023002, 7023003, 7023004, 7023100, 7023101, 7023102, 7023110, 7023200, 7023210, 7023220, 7023300, 7023500},
		44002: {7024000, 7024001, 7024002, 7024003, 7024100, 7024101, 7024102, 7024110, 7024200, 7024210, 7024220, 7024300, 7024500},
	}
	for mapa, ids := range esperado {
		random, ok := worldRandomMaps[mapa]
		if !ok || len(random.Templates) == 0 {
			t.Fatalf("mapa %d sin plantilla", mapa)
		}
		m := generateWorldMap(mapa, random.Templates[0][0], 1)
		cuenta := map[uint32]int{}
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent {
				cuenta[a.ID]++
			}
		}
		got := slices.Sorted(maps.Keys(cuenta))
		if !slices.Equal(got, ids) {
			t.Errorf("mapa %d: eventos %v, se esperaban %v", mapa, got, ids)
		}
		if m.Generation < worldStoryGeneration {
			t.Errorf("mapa %d: generación %d, se esperaba la de X250 retenido", mapa, m.Generation)
		}
	}
	m := generateWorldMap(44000, worldRandomMaps[44000].Templates[0][0], 1)
	cuenta := map[uint32]int{}
	for _, a := range m.Attachments {
		cuenta[a.ID]++
	}
	if cuenta[7022100] != 2 || cuenta[7022340] != 4 || cuenta[7022002] != 4 {
		t.Errorf("44000: flotas %d (2), encierro %d (4), muro 7022002 %d (4)", cuenta[7022100], cuenta[7022340], cuenta[7022002])
	}
}

// TestMotor_Sirena_PracticasEnforcerSegundaEtapa: X250 llega a (0,0) cuando
// cae el último dispositivo, una sola vez: con un dispositivo en pie no
// llega, y después de que X250 levanta el encierro no vuelve.
func TestMotor_Sirena_PracticasEnforcerSegundaEtapa(t *testing.T) {
	random := worldRandomMaps[44000]
	nuevo := func() *worldMap { return generateWorldMap(44000, random.Templates[0][0], 1) }
	correr := func(m *worldMap) {
		op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		op.happened.Triggers = []uint32{7000300}
		op.releaseStoryStages()
	}
	sacar := func(m *worldMap, ids ...uint32) {
		m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return slices.Contains(ids, a.ID) })
	}
	tiene := func(m *worldMap) bool {
		return slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID == 7022250 && a.Row == 0 && a.Column == 0 })
	}
	m := nuevo()
	sacar(m, 7022200)
	correr(m)
	if tiene(m) {
		t.Error("X250 llegó con el dispositivo 7022210 en pie")
	}
	sacar(m, 7022210)
	correr(m)
	if !tiene(m) {
		t.Fatal("X250 no llegó a (0,0) con los dos dispositivos caídos")
	}
	sacar(m, 7022250, 7022340)
	correr(m)
	if tiene(m) {
		t.Error("X250 volvió después de levantar el encierro")
	}
}

// TestMotor_Sirena_CartelesBajoSuministros: los carteles de NY City (20271 a
// 20273, muro con solo el marcador 410121) dejan su casilla a un evento de su
// familia que llega ahí (los suministros 20274 a 20276); un cartel solo se
// queda. Un mapa guardado con los dos se arregla al cargarlo.
func TestMotor_Sirena_CartelesBajoSuministros(t *testing.T) {
	for _, id := range []uint32{20271, 20272, 20273} {
		if !worldSign(id) {
			t.Errorf("%d no es un cartel según la tabla", id)
		}
	}
	for _, id := range []uint32{20274, 20275, 20276} {
		if worldSign(id) {
			t.Errorf("%d (suministros) se toma como cartel", id)
		}
	}
	m := &worldMap{RandomID: 1}
	m.addAttachment(newWorldEvent(20271, 3, 6))
	m.addAttachment(newWorldEvent(20274, 3, 6))
	m.addAttachment(newWorldEvent(20272, 2, 8))
	if !dropCoveredSigns(m) {
		t.Fatal("no sacó el cartel cubierto")
	}
	var ids []uint32
	for _, a := range m.Attachments {
		ids = append(ids, a.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []uint32{20272, 20274}) {
		t.Errorf("quedaron %v, se esperaban el cartel solo 20272 y los suministros 20274", ids)
	}
	if dropCoveredSigns(m) {
		t.Error("una segunda pasada cambió algo")
	}
}

// TestOraculo_Sirena_ReemplazosDeClima: los dispositivos de clima y niebla
// son reemplazos de la tabla del cliente (5137: 39 [5100, 5102]; 5215: 51
// [[5200, 5203], [5207, 5203]]), y el motor los aplica aunque su evento no
// sea de fortaleza ni del Arbiter: la fuente con infección 1 sale del mapa.
func TestOraculo_Sirena_ReemplazosDeClima(t *testing.T) {
	if e := worldEffects[5137]; e.EffectType != worldEffectReplace || fmt.Sprint(paramUints(effectParams(e))) != "[5100 5102]" {
		t.Fatalf("5137: tipo %d %s, se esperaba 39 [5100 5102]", e.EffectType, e.Params)
	}
	if e := worldEffects[5215]; e.EffectType != worldEffectReplaceMany {
		t.Fatalf("5215: tipo %d, se esperaba 51", e.EffectType)
	}
	for _, caso := range []struct {
		efecto uint32
		fuente uint32
		queda  uint32
	}{{5137, 5100, 5102}, {5215, 5200, 5203}, {5215, 5207, 5203}} {
		m := &worldMap{RandomID: 22}
		m.addAttachment(newWorldEvent(caso.fuente, 1, 1))
		op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		dispositivo := newWorldEvent(5101, 2, 2)
		if err := op.runEffect(dispositivo, caso.efecto, 0); err != nil {
			t.Fatal(err)
		}
		if got := eventosDe(m); !slices.Equal(got, []uint32{caso.queda}) {
			t.Errorf("efecto %d sobre %d: quedan %v, se esperaba %d", caso.efecto, caso.fuente, got, caso.queda)
		}
	}
}

// TestMotor_Sirena_ClimaReparadoAlCargar: un mapa guardado con la fuente del
// clima y su dispositivo ya destruido (así quedaron los mapas 22 y 33) se
// arregla al cargarlo; sin el dispositivo destruido no se toca.
func TestMotor_Sirena_ClimaReparadoAlCargar(t *testing.T) {
	m := &worldMap{RandomID: 22}
	m.addAttachment(newWorldEvent(5100, 4, 4))
	m.addAttachment(newWorldEvent(5103, 6, 6))
	if !repairWeatherSources(m) || !slices.Equal(slices.Sorted(slices.Values(eventosDe(m))), []uint32{5102, 5103}) {
		t.Errorf("con 5103: quedan %v, se esperaban 5102 y 5103", eventosDe(m))
	}
	n := &worldMap{RandomID: 33}
	n.addAttachment(newWorldEvent(5100, 4, 4))
	n.addAttachment(newWorldEvent(5101, 6, 6))
	if repairWeatherSources(n) {
		t.Errorf("sin dispositivo usado cambió el mapa: %v", eventosDe(n))
	}
}

// TestOraculo_Sirena_IslasComoEscenografia: cada efecto 47 de la tabla es de
// una casilla y nombra al evento que lo corre (610 en 510), y al correrlo la
// isla queda como escenografía (adjunto tipo 10) en su casilla, que el juego
// dibuja; antes la isla se iba y quedaban solo sus tapones invisibles.
func TestOraculo_Sirena_IslasComoEscenografia(t *testing.T) {
	duenos := map[uint32]uint32{}
	for id, ev := range worldEvents {
		for _, e := range ev.Effect {
			duenos[e] = id
		}
	}
	n := 0
	for id, e := range worldEffects {
		if e.EffectType != worldEffectScenery {
			continue
		}
		n++
		if want := fmt.Sprintf("[[[0],[0],%d]]", duenos[id]); strings.ReplaceAll(string(e.Params), " ", "") != want {
			t.Errorf("efecto %d: %s, se esperaba %s", id, e.Params, want)
		}
	}
	if n == 0 {
		t.Fatal("sin efectos 47 en la tabla")
	}
	m := &worldMap{RandomID: 22}
	isla := newWorldEvent(510, 3, 3)
	m.addAttachment(isla)
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(isla, 610, 0); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool {
		return a.Type == worldAttachArtifact && a.ID == 510 && a.Row == 3 && a.Column == 3
	}) {
		t.Errorf("la isla 510 no quedó como escenografía en (3,3): %v", m.Attachments)
	}
}

// TestMotor_Sirena_TerrenoEnTodoEvento: el efecto 23 pone terreno (land_list)
// también desde eventos que no son de fortaleza ni del Arbiter, y entiende el
// formato plano [fila, columna, tipo, ...] de casilla absoluta.
func TestMotor_Sirena_TerrenoEnTodoEvento(t *testing.T) {
	duenos := map[uint32]uint32{}
	for id, ev := range worldEvents {
		for _, e := range ev.Effect {
			duenos[e] = id
		}
	}
	var anidado, plano uint32
	for _, id := range slices.Sorted(maps.Keys(worldEffects)) {
		e := worldEffects[id]
		if e.EffectType != worldEffectTerrain || worldScripted(duenos[id]) {
			continue
		}
		params := effectParams(e)
		if len(params) == 0 {
			continue
		}
		var entry []json.RawMessage
		if json.Unmarshal(params[0], &entry) != nil || len(entry) < 3 || rawUint(entry[2]) == 0 {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(string(entry[0])), "[") {
			if anidado == 0 {
				anidado = id
			}
		} else if plano == 0 {
			plano = id
		}
	}
	if anidado == 0 || plano == 0 {
		t.Fatalf("sin efectos 23 de prueba: anidado %d, plano %d", anidado, plano)
	}
	// anidado: desde cualquier casilla de una plantilla en la que caiga
	probar := func(efecto uint32, fila, columna func(*worldTemplate) [][2]uint32) bool {
		for _, tid := range slices.Sorted(maps.Keys(worldTemplates)) {
			template := worldTemplates[tid]
			for _, cell := range fila(template) {
				m := &worldMap{TemplateID: tid}
				op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
				ev := newWorldEvent(duenos[efecto], cell[0], cell[1])
				if err := op.runEffect(ev, efecto, 0); err != nil {
					t.Fatal(err)
				}
				if slices.ContainsFunc(m.Lands, func(l worldLand) bool { return l.Type != 0 }) {
					return true
				}
			}
		}
		return false
	}
	celdas := func(template *worldTemplate) [][2]uint32 {
		var out [][2]uint32
		for _, c := range template.Grids {
			out = append(out, [2]uint32{c.Row, c.Column})
			if len(out) == 40 {
				break
			}
		}
		return out
	}
	if !probar(anidado, celdas, nil) {
		t.Errorf("el efecto anidado %d (evento %d) no puso terreno", anidado, duenos[anidado])
	}
	if !probar(plano, func(*worldTemplate) [][2]uint32 { return [][2]uint32{{0, 0}} }, nil) {
		t.Errorf("el efecto plano %d (evento %d) no puso terreno en ninguna plantilla", plano, duenos[plano])
	}
}

// TestMotor_Sirena_SecuenciaDeEfectos: el efecto 53 antepone su secuencia a
// los efectos que le quedan al evento (el Siren Scanning Facility: 1445 =
// 53 [1446, 1447, 1448]); antes se descartaba.
func TestMotor_Sirena_SecuenciaDeEfectos(t *testing.T) {
	e := worldEffects[1445]
	if e.EffectType != worldEffectSequence || fmt.Sprint(paramUints(effectParams(e))) != "[1446 1447 1448]" {
		t.Fatalf("1445: tipo %d %s, se esperaba 53 [1446 1447 1448]", e.EffectType, e.Params)
	}
	m := &worldMap{RandomID: 22}
	ev := newWorldEvent(1401, 1, 1)
	ev.Effects = []uint32{9999}
	m.addAttachment(ev)
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(ev, 1445, 0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ev.Effects, []uint32{1446, 1447, 1448, 9999}) {
		t.Errorf("efectos que quedan: %v, se esperaba [1446 1447 1448 9999]", ev.Effects)
	}
}

// TestMotor_Sirena_UnaCopiaPorMencion: un evento que aparece por un efecto
// va una vez por cada mención, en una casilla de la unión de sus entradas:
// 5133 = 10 [5101] trae una sola torre de clima (su grilla tiene 4 franjas)
// y 5140 = 10 [5104, 5104] dos nodos (anillo de 4 entradas). Antes salía una
// copia por entrada: hasta 4 torres y 8 nodos.
func TestMotor_Sirena_UnaCopiaPorMencion(t *testing.T) {
	tid := worldRandomMaps[22].Templates[0][0]
	template := worldTemplates[tid]
	var filas, columnas uint32
	for _, c := range template.Grids {
		filas, columnas = max(filas, c.Row), max(columnas, c.Column)
	}
	for _, caso := range []struct {
		efecto, evento uint32
		copias         int
	}{{5133, 5101, 1}, {5140, 5104, 2}} {
		m := &worldMap{RandomID: 22, TemplateID: tid}
		op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		origen := newWorldEvent(5100, filas/2, columnas/2)
		m.addAttachment(origen)
		if err := op.runEffect(origen, caso.efecto, 0); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, a := range m.Attachments {
			if a.ID == caso.evento {
				n++
			}
		}
		if n != caso.copias {
			t.Errorf("efecto %d: %d copias de %d, se esperaban %d", caso.efecto, n, caso.evento, caso.copias)
		}
	}
}

// TestMotor_Sirena_ZonaQueEmpiezaDeNuevo: una zona que se borra al salir para
// empezar de nuevo no vuelve igual: cada vez cuenta y cambia la semilla (un
// mapa que nunca empezó de nuevo conserva la suya).
func TestMotor_Sirena_ZonaQueEmpiezaDeNuevo(t *testing.T) {
	state := &worldState{}
	if state.remakeSalt(22) != 0 {
		t.Fatal("un mapa que nunca empezó de nuevo cambia de semilla")
	}
	tid := worldRandomMaps[22].Templates[0][0]
	seed := worldSeed(1, 1, 22)
	antes := generateWorldMap(22, tid, seed^state.remakeSalt(22))
	state.countRemake(22)
	despues := generateWorldMap(22, tid, seed^state.remakeSalt(22))
	lugares := func(m *worldMap) string { return fmt.Sprint(m.Attachments) }
	if lugares(antes) == lugares(despues) {
		t.Error("la zona empezó de nuevo igual que antes")
	}
}

// TestMotor_Sirena_AvisoDeMapaRehecho: un mapa guardado que se rehace por un
// generador más nuevo avisa una vez (SC_33107.is_reset 1, el gametip
// world_map_version); el pedido siguiente ya no.
func TestMotor_Sirena_AvisoDeMapaRehecho(t *testing.T) {
	game := nuevoJuego(t)
	now := time.Now()
	c := nuevoComandante(t, game.DB, now)
	mundoDePrueba(t, game, c.ID, 1)
	tid := worldRandomMaps[22].Templates[0][0]
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		state.Maps = append(state.Maps, worldMapID{RandomID: 22, TemplateID: tid})
		if err := tx.saveWorldState(state); err != nil {
			return err
		}
		return tx.saveWorldMap(&worldMap{RandomID: 22, TemplateID: tid, Generation: 1})
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint32{1, 0} {
		client := clienteFalso(c.ID)
		if err := game.handleWorldMapReq(client, &protobuf.CS_33106{Id: proto.Uint32(22)}); err != nil {
			t.Fatal(err)
		}
		if got := primero[*protobuf.SC_33107](t, client, 33107).GetIsReset(); got != want {
			t.Errorf("pedido %d: is_reset %d, se esperaba %d", i+1, got, want)
		}
	}
}

// TestMotor_Sirena_SafeZoneLimpiaDeNuevo: una Safe Zone ya asegurada que
// vuelve a quedar sin infección recibe su evento de cierre (familia + 401,
// el que pone la marca de limpia) y solo con esa marca empieza de nuevo al
// salir, como el NeedClear del cliente; antes el servidor la rearmaba por su
// cuenta y cobraba una entrada que el juego no mostraba.
func TestMotor_Sirena_SafeZoneLimpiaDeNuevo(t *testing.T) {
	var zona uint32
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] == worldZoneSafe && len(worldRandomMaps[id].Templates) > 0 {
			zona = id
			break
		}
	}
	if zona == 0 {
		t.Fatal("sin Safe Zone en las tablas")
	}
	tid := worldRandomMaps[zona].Templates[0][0]
	cierre := worldFamilyEvent(tid, worldControllerSafeClosed)
	if cierre == 0 {
		t.Fatalf("la plantilla %d no tiene evento de cierre", tid)
	}
	correr := func(asegurada bool) *worldMap {
		m := &worldMap{RandomID: zona, TemplateID: tid}
		state := &worldState{}
		if asegurada {
			state.CleanChapters = []uint32{zona}
		}
		op := &worldOp{state: state, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		op.reclearSafeZone()
		return m
	}
	if m := correr(true); !slices.Contains(eventosDe(m), cierre) {
		t.Errorf("Safe Zone asegurada y limpia sin su cierre %d: %v", cierre, eventosDe(m))
	}
	if m := correr(false); len(eventosDe(m)) != 0 {
		t.Errorf("Safe Zone sin asegurar recibió eventos: %v", eventosDe(m))
	}
	if (&worldMap{RandomID: zona, TemplateID: tid}).needClear() {
		t.Error("Safe Zone limpia sin la marca empieza de nuevo (el cliente no lo haría)")
	}
	if !(&worldMap{RandomID: zona, TemplateID: tid, Clear: true}).needClear() {
		t.Error("Safe Zone con la marca de limpia no empieza de nuevo")
	}
}

// TestMotor_Sirena_CargasAlCambiarDeMapa: las flotas sueltan sus cargas
// (Energy Matrix) al dejar un mapa, como el cliente; antes la carga quedaba
// en el servidor y trababa el redespliegue.
func TestMotor_Sirena_CargasAlCambiarDeMapa(t *testing.T) {
	game := nuevoJuego(t)
	now := time.Now()
	c := nuevoComandante(t, game.DB, now)
	mundoDePrueba(t, game, c.ID, 1)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		state.Fleets = []*worldFleet{{ID: 1, Carries: []uint32{1}}}
		m, err := tx.worldMap(state, 1)
		if err != nil || m == nil {
			t.Fatalf("mapa 1: %v", err)
		}
		op := &worldOp{tx: tx, now: now, state: state, m: m, fleet: state.Fleets[0], reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		if err := op.switchMap(2, 0, nil, false); err != nil {
			t.Fatalf("switchMap: %v", err)
		}
		if len(state.Fleets[0].Carries) != 0 {
			t.Errorf("la flota sigue con cargas al cambiar de mapa: %v", state.Fleets[0].Carries)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestMotor_Sirena_ArchivosDeZona: los 72 archivos de zona tienen su zona en
// los datos (uno por mapa) y su spawner existe en la tabla del cliente; al
// generar su zona aparece el del archivo 1 de la carpeta 1 (110000).
func TestMotor_Sirena_ArchivosDeZona(t *testing.T) {
	total := 0
	for mapa, ids := range worldRecordSpawners() {
		for _, id := range ids {
			total++
			if _, ok := worldEvents[id]; !ok {
				t.Errorf("mapa %d: spawner %d no está en world_event_data", mapa, id)
			}
		}
	}
	if total != 72 {
		t.Fatalf("%d archivos con zona, se esperaban 72", total)
	}
	var mapa uint32
	for id, ids := range worldRecordSpawners() {
		if slices.Contains(ids, 110000) {
			mapa = id
		}
	}
	random := worldRandomMaps[mapa]
	m := generateWorldMap(mapa, random.Templates[0][0], 1)
	placeRecordSpawners(m, worldRand(1))
	if !slices.Contains(eventosDe(m), 110000) {
		t.Errorf("la zona %d no tiene el spawner 110000: %v", mapa, eventosDe(m))
	}
}

// TestMotor_Sirena_TiendaDeVales: la tienda de canje de Operación Sirena
// (géneros "world" y "world_collection_task") vende con CS_16001: cobra los
// vales, cuenta la compra en out_shop_buy_list y respeta el límite; el
// logger da su ítem de mundo y acepta su misión de archivo, y no se vende
// otro mientras esa misión siga viva. Antes se rechazaba todo ("genre not
// sold"). El reinicio mensual repone los "world" y conserva los loggers.
func TestMotor_Sirena_TiendaDeVales(t *testing.T) {
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	mundoDePrueba(t, game, c.ID, 1)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		return tx.AddResource(worldResource, 5000)
	})
	if err != nil {
		t.Fatal(err)
	}
	comprar := func(id, n uint32) uint32 {
		t.Helper()
		client := clienteFalso(c.ID)
		if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(n)}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_16002](t, client, 16002).GetResult()
	}
	estado := func() *worldState {
		t.Helper()
		var state *worldState
		_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) (err error) {
			state, err = tx.worldState(now)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	if r := comprar(100003, 3); r != 0 { // R5 logger, límite 3
		t.Fatalf("comprar 3 del 100003: result %d", r)
	}
	if r := comprar(100003, 1); r == 0 {
		t.Error("el 100003 pasó su límite de 3")
	}
	s := estado()
	if s.outShopBought(100003) != 3 || s.Items == nil {
		t.Errorf("compras %d (3), ítems %v", s.outShopBought(100003), s.Items)
	}
	if r := comprar(100100, 1); r != 0 { // logger X1: misión 10000
		t.Fatalf("comprar el logger X1: result %d", r)
	}
	s = estado()
	if task := s.task(10000); task == nil || !task.alive() {
		t.Fatalf("el logger no dio su misión 10000: %v", task)
	}
	if r := comprar(100101, 1); r == 0 {
		t.Error("se vendió otro logger con una misión de archivo viva")
	}
	gastado := uint32(3*80 + 800)
	var vales uint32
	_, _, err = game.commit(context.Background(), c.ID, func(tx *Tx) error {
		rows, err := tx.ListResources(tx.ctx, c.ID)
		for _, row := range rows {
			if row.ResourceID == worldResource {
				vales = row.Amount
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if vales != 5000-gastado {
		t.Errorf("vales: %d, se esperaban %d", vales, 5000-gastado)
	}
	next := s.reset(now)
	if next.outShopBought(100003) != 0 || next.outShopBought(100100) != 1 {
		t.Errorf("tras el reinicio: 100003 %d (0), logger %d (1)", next.outShopBought(100003), next.outShopBought(100100))
	}
}

// TestMotor_Sirena_ZonasDeArchivo: cada plantilla de las File Zones
// empieza con su familia (200000-200040 → 301-305, 200100-200140 →
// 311-315, 200200 → 321): los muros y los generadores de flotas, sin el
// relleno al azar ni las paredes X100; vencer una flota da el disparador de
// las misiones de archivo. Y entregar una misión de archivo da su archivo.
func TestMotor_Sirena_ZonasDeArchivo(t *testing.T) {
	esperadas := map[uint32]uint32{200000: 301, 200040: 305, 200100: 311, 200140: 315, 200200: 321}
	for tid, familia := range esperadas {
		random := uint32(20020 + (tid-200000)/100)
		if got := worldFileZoneFamily(random, tid); got != familia {
			t.Errorf("plantilla %d: familia %d, se esperaba %d", tid, got, familia)
			continue
		}
		m := generateWorldMap(random, tid, 7)
		ids := eventosDe(m)
		if !slices.Contains(ids, familia*1000+10) && familia != 321 {
			t.Errorf("plantilla %d sin el generador %d: %v", tid, familia*1000+10, ids)
		}
		for _, id := range ids {
			if id/1000 != familia {
				t.Errorf("plantilla %d con un evento ajeno %d (relleno)", tid, id)
			}
			if id%1000 == 100 || id == 321010 {
				t.Errorf("plantilla %d con %d, que no va al empezar", tid, id)
			}
		}
	}
	m := generateWorldMap(20022, 200200, 7)
	for _, id := range []uint32{321050, 321051, 321052} {
		if !slices.Contains(eventosDe(m), id) {
			t.Errorf("la 321 sin su flota %d (el disparador 2501002)", id)
		}
	}
	// la misión 10000 ("File Mission 141-1") da el archivo 14101
	if got := worldMissionFiles()[10000]; !slices.Equal(got, []uint32{14101}) {
		t.Errorf("archivos de la 10000: %v, se esperaba [14101]", got)
	}
	dobles := 0
	for _, files := range worldMissionFiles() {
		if len(files) == 2 {
			dobles++
		}
	}
	if len(worldMissionFiles()) != 90 || dobles == 0 {
		t.Errorf("%d misiones con archivo (90), %d con dos", len(worldMissionFiles()), dobles)
	}
	state := &worldState{}
	if drops := state.grantMissionFiles(10000); len(drops) != 1 || drops[0].GetType() != dropTypeWorldCollection || !slices.Contains(state.Count.Collections, 14101) {
		t.Errorf("entregar la 10000: %v, colección %v", drops, state.Count.Collections)
	}
}

// TestMotor_Sirena_ZonaAbisal: una zona abisal empieza con su disposición
// de las tablas (paredes, dispositivos de bloqueo, escáneres de esquina) en
// sus casillas, no abierta; y desde la casilla de llegada la flota alcanza
// el dispositivo de bloqueo (13,6) y los dos escáneres.
func TestMotor_Sirena_ZonaAbisal(t *testing.T) {
	var zona, tid uint32
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] == worldZoneAbyssal && len(worldRandomMaps[id].Templates) > 0 {
			zona, tid = id, worldRandomMaps[id].Templates[0][0]
			break
		}
	}
	if zona == 0 {
		t.Fatal("sin zona abisal en las tablas")
	}
	m := generateWorldMap(zona, tid, 3)
	ids := eventosDe(m)
	for _, id := range []uint32{4100000, 4100102, 4100104, 4100105, 4100200, 4100211, 4100220, 4100221} {
		if !slices.Contains(ids, id) {
			t.Errorf("plantilla %d sin %d: %v", tid, id, ids)
		}
	}
	for _, id := range ids {
		if n := id % 1000; id/1000 == 4100 && n >= 51 && n <= 99 {
			t.Errorf("un Enforcer %d puesto de entrada", id)
		}
	}
	inicio := worldStartCells(m, 1)
	if len(inicio) == 0 {
		t.Fatal("sin casilla de llegada")
	}
	cerrado := 0
	for _, destino := range [][2]uint32{{14, 0}, {14, 12}} {
		if camino := m.findPath(inicio[0], destino, nil, nil); len(camino) == 0 {
			cerrado++
		}
	}
	if cerrado != 2 {
		t.Errorf("las esquinas tienen que empezar cerradas por sus paredes (%d de 2)", cerrado)
	}
	// los efectos automáticos de 4100211 al llegar la flota: sacan el anillo
	// del centro y la niebla Sirena del camino
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	for _, a := range slices.Clone(m.Attachments) {
		if a.ID != 4100211 {
			continue
		}
		for _, efecto := range []uint32{41002112, 41002113} {
			if err := op.runEffect(a, efecto, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, destino := range [][2]uint32{{13, 6}, {14, 0}, {14, 12}} {
		if camino := m.findPath(inicio[0], destino, nil, nil); len(camino) == 0 {
			t.Errorf("desde %v no se llega a %v", inicio[0], destino)
		}
	}
}

// TestMotor_Sirena_SalidaReiniciaMapas: salir por la salida de un mapa
// (OpReqJumpOut) olvida los mapas de su reset_map: el propio y, en las
// instalaciones de dos mapas (840/841), los dos; el mapa al que se llega
// queda.
func TestMotor_Sirena_SalidaReiniciaMapas(t *testing.T) {
	if r, ok := worldTemplateResets[8400]; !ok || !slices.Equal(r.ResetMap, []uint32{840, 841}) {
		t.Fatalf("world_chapter_template_reset 8400: %v", r)
	}
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state := &worldState{Maps: []worldMapID{{RandomID: 840}, {RandomID: 841}, {RandomID: 1}}}
		otro := &worldMap{RandomID: 841, TemplateID: 8410}
		if err := tx.saveWorldMap(otro); err != nil {
			return err
		}
		op := &worldOp{tx: tx, state: state, m: &worldMap{RandomID: 1}, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		if err := op.resetJumpedMaps(840, []uint32{840, 841}); err != nil {
			return err
		}
		if !slices.Contains(op.cleared, 840) {
			t.Errorf("el mapa dejado 840 no empieza de nuevo: %v", op.cleared)
		}
		if got := len(state.Maps); got != 1 || state.Maps[0].RandomID != 1 {
			t.Errorf("mapas que quedan: %v (solo el 1)", state.Maps)
		}
		guardado, err := tx.worldMap(state, 841)
		if err != nil {
			return err
		}
		if guardado != nil && guardado.TemplateID == 8410 && len(guardado.Attachments) == 0 && guardado.Generation == 0 {
			t.Error("el 841 guardado sigue en la base")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestMotor_Sirena_EfectosYCondicionesNuevos: el efecto 15 saca del mapa
// todo el terreno de un tipo, el 34 pone un buff en la flota que actúa, y
// las condiciones completerandom/activerandom del 35 eligen la Safe Zone
// cuando la zona está asegurada (o la Safe Zone ya existe).
func TestMotor_Sirena_EfectosYCondicionesNuevos(t *testing.T) {
	m := &worldMap{RandomID: 22, Lands: []worldLand{{Row: 1, Column: 1, Type: 1}, {Row: 2, Column: 2, Type: 4}, {Row: 3, Column: 3, Type: 1}}}
	ev := newWorldEvent(1, 0, 0)
	m.addAttachment(ev)
	flota := &worldFleet{ID: 7}
	op := &worldOp{state: &worldState{Fleets: []*worldFleet{flota}}, m: m, fleet: flota, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(ev, 823801, 0); err != nil { // 15 [1]: las corrientes
		t.Fatal(err)
	}
	if len(m.Lands) != 1 || m.Lands[0].Type != 4 || len(op.lands) != 2 {
		t.Errorf("tras el 15 [1]: terreno %v, celdas avisadas %v", m.Lands, op.lands)
	}
	if err := op.runEffect(ev, 800032, 0); err != nil { // 34 [307]
		t.Fatal(err)
	}
	if !slices.ContainsFunc(flota.Buffs, func(b worldBuff) bool { return b.ID == 307 }) || !slices.Contains(op.groups, 7) {
		t.Errorf("tras el 34 [307]: buffs %v, flotas avisadas %v", flota.Buffs, op.groups)
	}
	cond := json.RawMessage(`["completerandom", 22]`)
	if op.condition(cond, ev) {
		t.Error("completerandom 22 con la 22 sin asegurar")
	}
	op.state.CleanChapters = []uint32{22}
	if !op.condition(cond, ev) {
		t.Error("completerandom 22 con la 22 asegurada")
	}
	act := json.RawMessage(`["activerandom", 1066]`)
	if op.condition(act, ev) {
		t.Error("activerandom 1066 sin la Safe Zone")
	}
	op.state.Maps = []worldMapID{{RandomID: 1066}}
	if !op.condition(act, ev) {
		t.Error("activerandom 1066 con la Safe Zone")
	}
}

// TestMotor_Sirena_FlotaActivaYVisionEnNiebla: la flota elegida con
// OpReqSwitchFleet va primera en group_list (el cliente la toma como activa
// al cargar), y en una casilla con niebla la visión es la fuerza de la
// niebla, no la inicial.
func TestMotor_Sirena_FlotaActivaYVisionEnNiebla(t *testing.T) {
	flotas := []*worldFleet{{ID: 1}, {ID: 2}, {ID: 3, Submarine: true}}
	got := activeFirst(flotas, 2)
	if got[0].ID != 2 || got[1].ID != 1 || got[2].ID != 3 || len(got) != 3 {
		t.Errorf("orden con la 2 activa: %d %d %d", got[0].ID, got[1].ID, got[2].ID)
	}
	if got := activeFirst(flotas, 3); got[0].ID != 1 {
		t.Errorf("un submarino no va primero: %d", got[0].ID)
	}
	tid := worldRandomMaps[22].Templates[0][0]
	m := &worldMap{RandomID: 22, TemplateID: tid, Lands: []worldLand{{Row: 5, Column: 5, Type: worldTerrainFog, Distance: 1}}}
	discoverAround(m, 5, 5)
	if len(m.Discovered) > 5 {
		t.Errorf("en niebla de fuerza 1 se descubrieron %d casillas (hasta 5)", len(m.Discovered))
	}
}

// TestMotor_Sirena_OrdenDeSubmarinos: la orden de submarino da a la flota
// su munición (la suma de la de cada submarino, GetTotalAmmo) y la guarda
// como bullet_max; el costo baja con el descuento de las habilidades
// (World.CalcCDTimeCost con un solo floor); al cambiar de zona con el apoyo
// prendido, los submarinos vuelven reparados y con la munición llena.
func TestMotor_Sirena_OrdenDeSubmarinos(t *testing.T) {
	if got := worldCDCostDiscount([2]uint32{40, 0}, 0, 0, 1200); got != 35 {
		t.Errorf("40 con 12 %%: %d, se esperaban 35", got)
	}
	if got := worldCDCostDiscount([2]uint32{100, 1000}, 0, 500, 1000); got != 45 {
		t.Errorf("100 a mitad del enfriamiento con 10 %%: %d, se esperaban 45", got)
	}
	var sub uint32
	for _, id := range slices.Sorted(maps.Keys(shipStatistics)) {
		if shipTeams[shipTemplateOf(id).Type] == teamSubmarine && shipStatistics[id].Ammo > 0 && ownableShips[id].GroupType != 0 {
			sub = id
			break
		}
	}
	if sub == 0 {
		t.Fatal("sin submarino en las tablas")
	}
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		info, err := tx.AddShip(sub)
		if err != nil {
			return err
		}
		flota := &worldFleet{ID: 9, Submarine: true, Ships: []worldShip{{ID: info.GetId(), HPRant: 5000}}}
		state := &worldState{Fleets: []*worldFleet{flota}, Stamina: worldStamina{Power: 200}}
		tid := worldRandomMaps[22].Templates[0][0]
		op := &worldOp{tx: tx, now: now, state: state, m: &worldMap{RandomID: 22, TemplateID: tid}, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		if err := op.submarine(); err != nil {
			return err
		}
		if want := shipStatistics[sub].Ammo; flota.BulletMax < want || flota.Bullet != flota.BulletMax {
			t.Errorf("munición %d/%d, se esperaba al menos %d", flota.Bullet, flota.BulletMax, want)
		}
		if flota.Ships[0].HPRant != fullHP {
			t.Errorf("el submarino no quedó reparado: %d", flota.Ships[0].HPRant)
		}
		flota.Bullet, flota.Ships[0].HPRant = 0, 3000
		op.resetSubmarine()
		if flota.Bullet != flota.BulletMax || flota.Ships[0].HPRant != fullHP {
			t.Errorf("al cambiar de zona: munición %d/%d, vida %d", flota.Bullet, flota.BulletMax, flota.Ships[0].HPRant)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestMotor_Sirena_KitsPorValor: la vida que cura un kit por valor
// (201-204) se divide por la durabilidad de getProperties: con mejora,
// afinidad, reformas y equipo; con equipo que suma vida, el divisor es
// mayor que la base y crecimiento solos.
func TestMotor_Sirena_KitsPorValor(t *testing.T) {
	var equipo uint32
	for _, id := range slices.Sorted(maps.Keys(equipEvasions)) {
		if equipEvasions[id].durability > 0 {
			equipo = id
			break
		}
	}
	if equipo == 0 {
		t.Fatal("ningún equipo con durabilidad en las tablas")
	}
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		info, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		sin, err := tx.worldShipDurability(info.GetId())
		if err != nil {
			return err
		}
		base := guildShipAttr(db.GuildOperationShip{TemplateID: 101171, Level: 1}, 1)
		if sin < base {
			t.Errorf("durabilidad %v menor que la base %v", sin, base)
		}
		if err := tx.Queries.SetShipEquipment(tx.ctx, db.SetShipEquipmentParams{ShipID: info.GetId(), Pos: 1, EquipID: equipo}); err != nil {
			return err
		}
		con, err := tx.worldShipDurability(info.GetId())
		if err != nil {
			return err
		}
		if con != sin+equipEvasions[equipo].durability {
			t.Errorf("con el equipo %d: %v, se esperaba %v + %v", equipo, con, sin, equipEvasions[equipo].durability)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestMotor_Sirena_DataLogger: el Data Logger (102, usage_world_clean)
// cobra los premios de zona pendientes (flag 0) pero no da las zonas por
// aseguradas: clean_chapter no cambia (antes se las agregaba y figuraban
// como Secured).
func TestMotor_Sirena_DataLogger(t *testing.T) {
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	mundoDePrueba(t, game, c.ID, 1)
	var award uint32
	for id := range worldEventCompletes {
		award = id
		break
	}
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		state.ChapterAwards = []worldChapterAward{{ID: 22, Award: award, Flag: 1}}
		state.addItem(102, 1)
		return tx.saveWorldState(state)
	})
	if err != nil {
		t.Fatal(err)
	}
	client := clienteFalso(c.ID)
	if err := game.handleWorldItemUse(client, &protobuf.CS_33301{Id: proto.Uint32(102), Count: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_33302](t, client, 33302); r.GetResult() != 0 {
		t.Fatalf("usar el Data Logger: result %d", r.GetResult())
	}
	_, _, err = game.commit(context.Background(), c.ID, func(tx *Tx) error {
		state, err := tx.worldState(now)
		if err != nil {
			return err
		}
		if state.ChapterAwards[0].Flag != 0 {
			t.Errorf("el premio de zona sigue sin cobrar: %v", state.ChapterAwards)
		}
		if len(state.CleanChapters) != 0 {
			t.Errorf("el Data Logger aseguró zonas: %v", state.CleanChapters)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestMotor_Sirena_SeAbrenSolos: lo comprado con open_directly (los 21
// usage_drop que venden los puertos) llega abierto: un logger R5 da
// coordenadas, no el logger; lo que no lo tiene llega tal cual.
func TestMotor_Sirena_SeAbrenSolos(t *testing.T) {
	if n := len(worldOpenDirectly()); n != 21 {
		t.Errorf("%d ítems con open_directly, se esperaban 21", n)
	}
	got := openDirectly([]*protobuf.DROPINFO{dropInfo(dropTypeWorldItem, 2005, 2), dropInfo(dropTypeWorldItem, 102, 1)})
	for _, drop := range got {
		if drop.GetId() == 2005 {
			t.Errorf("el logger 2005 llegó sin abrir: %v", got)
		}
	}
	if !slices.ContainsFunc(got, func(d *protobuf.DROPINFO) bool { return d.GetId() == 102 }) {
		t.Errorf("el Data Logger (sin open_directly) se perdió: %v", got)
	}
	if !slices.ContainsFunc(got, func(d *protobuf.DROPINFO) bool {
		return d.GetType() == dropTypeWorldItem && worldItems[d.GetId()].Usage == "usage_world_map"
	}) {
		t.Errorf("el logger no dio coordenadas: %v", got)
	}
}

// TestMotor_Sirena_ExpDeGatos: una batalla de Sirena ganada da a cada gato
// de la flota exp_commander_world de la corrosión de la zona (1 a 4, la
// corrección por mapa de la wiki CN); antes no daba nada.
func TestMotor_Sirena_ExpDeGatos(t *testing.T) {
	var template uint32
	for id := range meowfficerTemplates {
		template = id
		break
	}
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		gato, err := tx.CreateMeowfficer(tx.ctx, db.CreateMeowfficerParams{CommanderID: c.ID, TemplateID: template})
		if err != nil {
			return err
		}
		flota := &worldFleet{ID: 1, Commanders: []worldPos{{Pos: 1, ID: gato.ID}}}
		exps, err := tx.worldBattleCatExp([]*worldFleet{flota}, 210000, 5)
		if err != nil {
			return err
		}
		if len(exps) != 1 || exps[0].GetCommanderId() != gato.ID || exps[0].GetExp() < 3 {
			t.Errorf("EXP de gatos en corrosión 5: %v (3 al menos)", exps)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestMotor_Sirena_ValidacionesDelCliente: el servidor rechaza lo que el
// cliente no manda: Regroup and Rest antes de 8 h de la anterior, Recon con
// el mapa ya reconocido, la orden de submarino con el apoyo prendido y
// munición, y el muelle de un puerto de otro bando.
func TestMotor_Sirena_ValidacionesDelCliente(t *testing.T) {
	now := time.Now()
	state := &worldState{Count: worldCountInfo{Progress: 200}}
	op := &worldOp{now: now, state: state, m: &worldMap{RandomID: 22}}
	if !op.maintenanceReady() {
		t.Error("Regroup and Rest sin uno anterior")
	}
	state.setCD(worldReqMaintenance, now.Add(-time.Hour))
	if op.maintenanceReady() {
		t.Error("Regroup and Rest una hora después del anterior")
	}
	state.setCD(worldReqMaintenance, now.Add(-9*time.Hour))
	if !op.maintenanceReady() {
		t.Error("Regroup and Rest nueve horas después del anterior")
	}
	sub := &worldFleet{ID: 5, Submarine: true, Bullet: 2}
	state.Submarine = true
	if !op.submarineSupplied(sub) {
		t.Error("submarinos apoyando con munición")
	}
	state.Camp = 1
	state.MapID = 1
	state.Maps = []worldMapID{{RandomID: 1, TemplateID: worldRandomMaps[1].Templates[0][0]}}
	if !state.ownCampPort() {
		t.Error("NY City es del bando 1")
	}
	state.Camp = 2
	if state.ownCampPort() {
		t.Error("NY City no es del bando 2")
	}
}

// TestMotor_Sirena_BotinComoLoMuestraElCliente: el botín de batalla se
// queda con lo que award_display_world muestra para la corrosión (los
// promovidos que no muestran la pieza T4 ni loggers no los dan; alguno, como
// 294115, muestra un logger y lo puede dar). Todos los promovidos, en orden.
func TestMotor_Sirena_BotinComoLoMuestraElCliente(t *testing.T) {
	ids := slices.Sorted(maps.Keys(worldExpeditions))
	promovidos := 0
	for _, id := range ids {
		if worldEnemyKind(id, 5) != worldEnemyPromoted {
			continue
		}
		promovidos++
		shown := map[[2]uint32]bool{}
		for _, raw := range worldExpeditions[id].AwardDisplayWorld {
			var entry []json.RawMessage
			var items [][]uint32
			if json.Unmarshal(raw, &entry) != nil || len(entry) < 2 || rawUint(entry[0]) != 5 || json.Unmarshal(entry[1], &items) != nil {
				continue
			}
			for _, item := range items {
				if len(item) >= 2 {
					shown[[2]uint32{item[0], item[1]}] = true
				}
			}
		}
		if len(shown) == 0 {
			continue
		}
		for semilla := range uint64(10) {
			for _, drop := range worldDisplayedLoot(worldBattleLoot(worldRand(semilla), id, 5), id, 5) {
				if !shown[[2]uint32{drop.GetType(), drop.GetId()}] {
					t.Fatalf("el promovido %d dio %d/%d, que el cliente no muestra", id, drop.GetType(), drop.GetId())
				}
			}
		}
	}
	if promovidos == 0 {
		t.Fatal("sin peón promovido en las tablas")
	}
}

// TestMotor_Sirena_MarcasDePuerto: un puerto del propio bando cuya tienda
// se renovó desde la última visita (o que nunca se abrió) va en port_list y
// en new_flag_port_list; uno con la oferta vigente, no.
func TestMotor_Sirena_MarcasDePuerto(t *testing.T) {
	future := uint32(serverNow().Add(time.Hour).Unix())
	state := &worldState{Camp: 1, MapID: 1, Ports: []*worldPortState{{PortID: 1, NextRefresh: future}}}
	marks, fresh := state.portMarkLists()
	if slices.Contains(fresh, 1) || slices.Contains(marks, 1) {
		t.Errorf("NY City con la oferta vigente marcada: %v %v", marks, fresh)
	}
	if len(worldPortPools) > 1 && !slices.ContainsFunc(fresh, func(id uint32) bool { return id != 1 && worldPorts[id].PortCamp == 1 }) {
		t.Errorf("los puertos nunca abiertos sin marca nueva: %v", fresh)
	}
	state.Ports[0].NextRefresh = 1
	if marks, fresh := state.portMarkLists(); !slices.Contains(fresh, 1) || !slices.Contains(marks, 1) {
		t.Errorf("NY City renovada sin marcas: %v %v", marks, fresh)
	}
}

// TestMotor_Sirena_MisionesMetaConEmisor: las misiones META 305 ("Log the
// coordinates of 1 META ship") y 308 ("Complete 1 port mission in Operation
// Siren") cuentan con sus eventos: invocar un jefe y entregar una diaria de
// Sirena (antes nadie los emitía y quedaban en 0).
func TestMotor_Sirena_MisionesMetaConEmisor(t *testing.T) {
	vistas := map[uint32]bool{}
	for _, config := range metaTaskConfigs() {
		for _, sub := range []uint32{metaSubLogCoordinate, metaSubPortMission} {
			if config.SubType == sub {
				vistas[sub] = true
				if n := metaTaskFinishes(config, TaskEvent{SubType: sub, Count: 1}, db.Ship{}); n == 0 {
					t.Errorf("la misión META de sub_type %d no cuenta su evento", sub)
				}
			}
		}
	}
	if !vistas[metaSubLogCoordinate] || !vistas[metaSubPortMission] {
		t.Errorf("faltan misiones 305/308 en task_meta_data_template: %v", vistas)
	}
	diarias := 0
	for _, entry := range worldTaskSettings.dailyPool {
		if worldTasks[entry.task].ServerType == worldTaskServerDaily {
			diarias++
		}
	}
	if diarias != len(worldTaskSettings.dailyPool) || diarias == 0 {
		t.Errorf("las diarias del pool tienen que ser server_type 3: %d de %d", diarias, len(worldTaskSettings.dailyPool))
	}
}

// TestMotor_Sirena_MetaRepetidaEnConstruccion: una META construida cuando
// ya se tiene una de su grupo no queda en el muelle: da sus cristales; y
// con la poseída en su última activación, los 10 Crystal Fragments
// (common_item), como Player.metaShip2Res.
func TestMotor_Sirena_MetaRepetidaEnConstruccion(t *testing.T) {
	var primera, ultima uint32
	for _, id := range slices.Sorted(maps.Keys(metaBreakouts)) {
		group := id / 10
		if _, ok := metaTransforms[group]; !ok || len(metaTransforms[group].CommonItem) == 0 {
			continue
		}
		if primera == 0 && metaBreakouts[id].BreakoutID != 0 {
			primera = id
		}
		if primera != 0 && id/10 == primera/10 && metaBreakouts[id].BreakoutID == 0 {
			ultima = id
			break
		}
	}
	if primera == 0 || ultima == 0 {
		t.Fatal("sin META con cadena de activación en las tablas")
	}
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		if _, err := tx.collectBuiltShip(primera); err != nil {
			return err
		}
		if _, err := tx.collectBuiltShip(primera); err != nil {
			return err
		}
		ships, err := tx.ListShipsByCommander(tx.ctx, c.ID)
		if err != nil {
			return err
		}
		n := 0
		for _, ship := range ships {
			if ship.TemplateID/10 == primera/10 {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d copias de la META en el muelle tras construir dos (1)", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// con la poseída en su última plantilla: el common_item
	c2 := nuevoComandante(t, game.DB, now)
	_, _, err = game.commit(context.Background(), c2.ID, func(tx *Tx) error {
		if _, err := tx.AddShip(ultima); err != nil {
			return err
		}
		drop, dup, err := tx.metaDuplicateDrop(ultima)
		if err != nil {
			return err
		}
		common := metaTransforms[ultima/10].CommonItem[0]
		if !dup || drop.GetId() != common[1] || drop.GetNumber() != common[2] {
			t.Errorf("copia con la activación máxima: %v, se esperaba %v", drop, common)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestMotor_Sirena_VictoriasDeProyeccion: las batallas ganadas con una nave
// de investigación suman a su contador de la proyección tipo 3
// (ship_count_list); las de otras naves no.
func TestMotor_Sirena_VictoriasDeProyeccion(t *testing.T) {
	var research uint32
	for _, id := range slices.Sorted(maps.Keys(ownableShips)) {
		if ownableShips[id].blueprint {
			research = id
			break
		}
	}
	now := time.Now()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, now)
	var ids []uint32
	_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
		for _, tid := range []uint32{research, 101171} {
			info, err := tx.AddShip(tid)
			if err != nil {
				return err
			}
			ids = append(ids, info.GetId())
		}
		tx.event(TaskEvent{SubType: metaSubWinWithShip, Count: 1, Fleet: ids}, TaskEvent{SubType: metaSubSirenWin, Count: 1, Fleet: ids})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wins, err := phantomWins(context.Background(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if wins[ids[0]] != 1 || wins[ids[1]] != 0 {
		t.Errorf("victorias: investigación %d (1: una por batalla con eventos de los dos tipos), otra %d (0)", wins[ids[0]], wins[ids[1]])
	}
}

// TestMotor_Sirena_FortalezasDeLasTablas: cada plantilla de fortaleza encaja
// con una familia de disposición de las tablas (6102-6107); la fortaleza
// generada tiene el nodo final y los 4 nodos Sirena en las casillas de su
// familia (variantes 1 a 4) y su contenido (lo que no es nodo) puesto.
func TestMotor_Sirena_FortalezasDeLasTablas(t *testing.T) {
	plantillas, encajan := 0, 0
	var zona, tid uint32
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] != worldZoneStronghold {
			continue
		}
		for _, entry := range worldRandomMaps[id].Templates {
			plantillas++
			if family, _ := strongholdLayout(entry[0], worldTemplates[entry[0]]); family != 0 {
				encajan++
				if zona == 0 {
					zona, tid = id, entry[0]
				}
			}
		}
	}
	if plantillas == 0 || encajan != plantillas {
		t.Fatalf("%d de %d plantillas de fortaleza encajan con una familia de las tablas", encajan, plantillas)
	}
	family, sites := strongholdLayout(tid, worldTemplates[tid])
	m := generateWorldMap(zona, tid, 5)
	if m.Stronghold == nil || m.Stronghold.Final != sites[0] || len(m.Stronghold.Nodes) != 4 {
		t.Fatalf("fortaleza %d: %+v, se esperaba el final en %v", tid, m.Stronghold, sites[0])
	}
	for i, node := range m.Stronghold.Nodes {
		if node.Root != sites[i+1] || node.Structure != strongholdNodes[i] {
			t.Errorf("nodo %d: %v/%d, se esperaba %v/%d", i+1, node.Root, node.Structure, sites[i+1], strongholdNodes[i])
		}
	}
	contenido := 0
	for _, id := range eventosDe(m) {
		if id/10000 == 603 || id/10000 == 604 {
			contenido++
		}
	}
	if contenido == 0 {
		t.Errorf("la fortaleza %d (familia %d) sin su contenido: %v", tid, family, eventosDe(m))
	}
}

// TestMotor_Sirena_LogrosConClase: los logros "Retrieve sources from
// enhanced fleets" y "Repel Promoted 'Pawn' fleet ambushes" tienen clase
// (antes ninguno avanzaba); la emboscada cuenta con su último efecto (el
// premio tras la batalla), la alarma con el primero; y solo cuentan las
// zonas Explorable y Safe.
func TestMotor_Sirena_LogrosConClase(t *testing.T) {
	sinClase := 0
	for id, config := range worldTargets {
		for _, condition := range config.Condition {
			if worldTriggers[condition[0]].kind == worldTriggerNone {
				sinClase++
				t.Logf("logro %d sin clase", id)
			}
		}
	}
	for _, id := range []uint32{worldSourcesTarget, worldAmbushTarget} {
		for _, condition := range worldTargets[id].Condition {
			if worldTriggers[condition[0]].kind != worldTriggerEvent {
				t.Errorf("el logro %d no tiene clase de evento", id)
			}
		}
	}
	if got := worldCountedEffect(6102, worldEvents[6102].Effect); got != worldEvents[6102].Effect[len(worldEvents[6102].Effect)-1] {
		t.Errorf("la emboscada cuenta con %d, se esperaba su último efecto", got)
	}
	if got := worldCountedEffect(6103, worldEvents[6103].Effect); got != worldEvents[6103].Effect[0] {
		t.Errorf("la alarma cuenta con %d, se esperaba su primer efecto", got)
	}
	if worldAchievementZone(20020) || worldAchievementZone(202) || !worldAchievementZone(22) || !worldAchievementZone(1022) {
		t.Error("las zonas que cuentan son las Explorable y las Safe")
	}
	if sinClase > 0 {
		t.Logf("%d condiciones sin clase (las que no son de exploración)", sinClase)
	}
}

// casillaCon5x5 es una casilla de la plantilla con su 5×5 caminable (sin
// ninguna, la prueba se saltea).
func casillaCon5x5(t *testing.T, template *worldTemplate) [2]uint32 {
	t.Helper()
	for _, cell := range template.Grids {
		ok := true
		for dr := int32(-2); dr <= 2 && ok; dr++ {
			for dc := int32(-2); dc <= 2 && ok; dc++ {
				r, c := int32(cell.Row)+dr, int32(cell.Column)+dc
				ok = r >= 0 && c >= 0 && template.isWalkable(uint32(r), uint32(c))
			}
		}
		if ok {
			return [2]uint32{cell.Row, cell.Column}
		}
	}
	t.Skip("la plantilla no tiene un 5×5 caminable")
	return [2]uint32{}
}

// TestMotor_Sirena_Trampas: el efecto 28 pone trampas alrededor del evento
// (el 5×5 de fuego del contenedor de las Obscured, 10023007), pisarlas deja
// su anomalía en la flota (una capa más, sus rondas y movimientos), el fuego
// quema por paso un 5 % de la vida actual por capa (wiki JP: 状態異常), las
// rondas y los movimientos la gastan, un Maelstrom deja perder el turno
// (mover a la propia casilla), una trampa de un solo uso desaparece y el 46
// las saca del rectángulo.
func TestMotor_Sirena_Trampas(t *testing.T) {
	oficial(t)

	tid := worldRandomMaps[22].Templates[0][0]
	template := worldTemplates[tid]
	centro := casillaCon5x5(t, template)
	m := &worldMap{RandomID: 22, TemplateID: tid}
	ev := newWorldEvent(1, centro[0], centro[1])
	m.addAttachment(ev)
	flota := &worldFleet{ID: 7, Row: centro[0], Column: centro[1], Ships: []worldShip{{ID: 1, HPRant: 10000}, {ID: 2, HPRant: 1}}}
	op := &worldOp{state: &worldState{Fleets: []*worldFleet{flota}}, m: m, fleet: flota, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	if err := op.runEffect(ev, 10023007, 0); err != nil { // 28: el 5×5 de la trampa 1005 (fuego, buff 315)
		t.Fatal(err)
	}
	trampas := 0
	for _, a := range m.Attachments {
		if a.Type == worldAttachTrap && a.ID == 1005 {
			trampas++
		}
	}
	if trampas < 24 {
		t.Fatalf("el 28 puso %d trampas de fuego (el 5×5 menos la casilla del medio, o entero)", trampas)
	}
	// dos pasos dentro del fuego: capa 1 y 5 %, capa 2 y 10 % de lo que queda
	destino := [2]uint32{centro[0], centro[1] + 2}
	if err := op.move(destino[0], destino[1]); err != nil {
		t.Fatal(err)
	}
	fuego := slices.IndexFunc(flota.Buffs, func(b worldBuff) bool { return b.ID == 315 })
	if fuego < 0 || flota.Buffs[fuego].Stack != 2 || flota.Buffs[fuego].Round != 2 {
		t.Fatalf("buffs tras dos pasos en el fuego: %+v", flota.Buffs)
	}
	if got := flota.Ships[0].HPRant; got != 8550 {
		t.Errorf("vida tras dos pasos: %d (10000 → 9500 → 8550)", got)
	}
	if flota.Ships[1].HPRant != 1 {
		t.Errorf("una nave en 1 no baja: %d", flota.Ships[1].HPRant)
	}
	if !slices.Contains(op.groups, 7) || !slices.Contains(op.ships, 1) {
		t.Errorf("flotas avisadas %v, naves avisadas %v", op.groups, op.ships)
	}
	// las rondas lo gastan: 2 rondas
	for range 2 {
		if err := op.round(); err != nil {
			t.Fatal(err)
		}
	}
	if fleetTrapFloors(flota, worldTrapFire) != 0 {
		t.Errorf("el fuego sigue tras sus 2 rondas: %+v", flota.Buffs)
	}
	// el 46 del Obscured limpio saca las trampas 1005-1007 del mapa
	if err := op.runEffect(ev, 10000352, 0); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool {
		return a.Type == worldAttachTrap && a.Row <= 20 && a.Column <= 20
	}) {
		t.Error("quedan trampas en el rectángulo del 46")
	}
	m.Attachments = slices.DeleteFunc(m.Attachments, func(a *worldAttachment) bool { return a.Type == worldAttachTrap })
	// Maelstrom (1007 en la casilla del evento): pisarlo y perder el turno
	if err := op.runEffect(ev, 10023010, 0); err != nil { // 28 [[[0], [0], 1007]]
		t.Fatal(err)
	}
	if err := op.move(centro[0], centro[1]); err != nil {
		t.Fatal(err)
	}
	if fleetTrapFloors(flota, worldTrapVortex) != 1 {
		t.Fatalf("sin Maelstrom tras pisarlo: %+v", flota.Buffs)
	}
	ronda := op.state.Round
	if err := op.move(centro[0], centro[1]); err != nil {
		t.Fatalf("movimiento fallido por el Maelstrom rechazado: %v", err)
	}
	if op.state.Round != ronda+1 || fleetTrapFloors(flota, worldTrapVortex) != 0 {
		t.Errorf("turno perdido: ronda %d (antes %d), buffs %+v", op.state.Round, ronda, flota.Buffs)
	}
	if err := op.move(centro[0], centro[1]); err == nil {
		t.Error("mover a la propia casilla sin Maelstrom se aceptó")
	}
	// EMP de un solo uso (1014, obstáculo 1): deja su buff y desaparece
	if err := op.runEffect(ev, 224500, 0); err != nil { // 28 [[[0], [0], 1014]]
		t.Fatal(err)
	}
	if trapAllows(1014, worldObstacleLeave) || !trapAllows(1014, worldObstacleArrive) {
		t.Error("obstáculo 1: se llega, no se sale")
	}
	flota.Row, flota.Column = centro[0], centro[1]+1
	if err := op.move(centro[0], centro[1]); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(flota.Buffs, func(b worldBuff) bool { return b.ID == 324 }) {
		t.Errorf("sin el EMP 324: %+v", flota.Buffs)
	}
	if m.attachment(centro[0], centro[1], worldAttachTrap, 1014) != nil {
		t.Error("la trampa de un solo uso sigue")
	}
}

// TestMotor_Sirena_RefuerzosDeObscured: en una Obscured con Rally Points
// llega una oleada de las tablas (1000011-1000013, una de cada una) cada 5
// turnos, y otra al destruir un Rally Point, que vuelve a empezar la cuenta
// (wiki JP 秘密海域).
func TestMotor_Sirena_RefuerzosDeObscured(t *testing.T) {
	oficial(t)

	tid := worldRandomMaps[20003].Templates[0][0]
	m := &worldMap{RandomID: 20003, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(3))
	if obscuredRallies(m) < 2 {
		t.Fatalf("R3 con %d Rally Points", obscuredRallies(m))
	}
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	refuerzos := func() int {
		n := 0
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent && a.ID >= 1000011 && a.ID <= 1000013 {
				n++
			}
		}
		return n
	}
	op.reinforceRallyDown() // la primera cuenta de Rally Points
	for i := 1; i <= 4; i++ {
		if err := op.round(); err != nil {
			t.Fatal(err)
		}
	}
	if refuerzos() != 0 {
		t.Fatalf("refuerzos antes del quinto turno: %d", refuerzos())
	}
	if err := op.round(); err != nil {
		t.Fatal(err)
	}
	if refuerzos() != 3 || m.ReinforceRounds != 0 {
		t.Fatalf("tras 5 turnos: %d refuerzos (3), cuenta %d", refuerzos(), m.ReinforceRounds)
	}
	op.round()
	op.round()
	// un Rally Point destruido: oleada y la cuenta vuelve a 0
	i := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool { return worldEvents[a.ID].Name == worldRallyName })
	m.removeAttachment(m.Attachments[i])
	op.reinforceRallyDown()
	if refuerzos() < 4 || m.ReinforceRounds != 0 {
		t.Errorf("tras destruir un Rally Point: %d refuerzos, cuenta %d", refuerzos(), m.ReinforceRounds)
	}
}

// TestMotor_Sirena_ObscuredPorAreas: cada Obscured tiene 1, 4 o 9 áreas
// según su plantilla (9×9, 15×15, 21×21; wiki JP) con los Rally Points de las
// wikis (1, 1, 2, 2, 3, 3 por corrosión) y un artilugio en cada área libre;
// el controlador de su tamaño arma 100000 y 100003.
func TestMotor_Sirena_ObscuredPorAreas(t *testing.T) {
	esperados := map[uint32]int{20001: 1, 20002: 1, 20003: 2, 20004: 2, 20005: 3, 20006: 3}
	for id, rallies := range esperados {
		for _, tids := range worldRandomMaps[id].Templates[:min(3, len(worldRandomMaps[id].Templates))] {
			tid := tids[0]
			template := worldTemplates[tid]
			m := &worldMap{RandomID: id, TemplateID: tid}
			placeObscuredZone(m, template, worldRand(uint64(tid)))
			if got := int(obscuredRallies(m)); got != rallies {
				t.Errorf("%d/%d: %d Rally Points, la wiki dice %d", id, tid, got, rallies)
			}
			areas := len(obscuredAreas(template))
			contenido := 0
			for _, a := range m.Attachments {
				if a.Type == worldAttachEvent && esContenidoDeArea(a.ID) {
					contenido++
				}
			}
			if contenido != areas-rallies {
				t.Errorf("%d/%d: %d áreas con contenido en %d áreas con %d Rally Points", id, tid, contenido, areas, rallies)
			}
			if !m.armed(100000) || !m.armed(100003) {
				t.Errorf("%d/%d: disparadores armados %v", id, tid, m.Armed)
			}
		}
	}
}

// TestMotor_Sirena_DisparadoresDeObscured: el Rally Point de viento pide su
// dispositivo (25 [100012] → 1000202, que aparece en otra área); el primer
// Rally Point destruido pone 1000030 (arma 100004) y el segundo 1000031, que
// trae una flota Mk. II DEFMOD (la élite de la wiki JP).
func TestMotor_Sirena_DisparadoresDeObscured(t *testing.T) {
	oficial(t)
	tid := worldRandomMaps[20005].Templates[0][0]
	m := &worldMap{RandomID: 20005, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(5))
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	var rally *worldAttachment
	for _, a := range m.Attachments {
		if a.Type == worldAttachEvent && worldEvents[a.ID].Name == worldRallyName {
			rally = a
			break
		}
	}
	if rally == nil {
		t.Fatal("sin Rally Point")
	}
	viento := newWorldEvent(1000200, rally.Row, rally.Column)
	if err := op.runEffect(viento, 10002013, 0); err != nil { // 25 [100012]
		t.Fatal(err)
	}
	if !m.hasEvent(1000202) || m.armed(100012) {
		t.Errorf("tras 25 [100012]: dispositivo %v, armados %v", m.hasEvent(1000202), m.Armed)
	}
	if err := op.runEffect(rally, 10000320, 0); err != nil { // 21 [100003, 100004, 100005]
		t.Fatal(err)
	}
	if !m.armed(100004) || m.armed(100003) {
		t.Fatalf("tras el primer Rally Point: armados %v", m.Armed)
	}
	if err := op.runEffect(rally, 10000320, 0); err != nil {
		t.Fatal(err)
	}
	elite := slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID >= 1000021 && a.ID <= 1000025 })
	if !elite || m.armed(100004) {
		t.Errorf("tras el segundo Rally Point: élite %v, armados %v", elite, m.Armed)
	}
	// la oleada promovida: una de cada tres
	for range 3 {
		op.reinforce()
	}
	if !slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID >= 1000015 && a.ID <= 1000017 }) {
		t.Error("sin oleada promovida tras 3 oleadas")
	}
}


// TestMotor_Sirena_HieloDeUnPaso: el hielo lleva a la flota también cuando
// entra a él con un movimiento de una sola casilla (la dirección es la que
// trae desde su casilla). El hielo deja llegar y salir pero no pasar
// (WorldMapCell.TerrainObstacleConfig), así que en un campo de hielo casi
// todos los movimientos son de un paso: sin esto la flota quedaba parada en
// cada casilla y el rompecabezas no funcionaba como tal.
func TestMotor_Sirena_HieloDeUnPaso(t *testing.T) {
	tid := worldRandomMaps[22].Templates[0][0]
	template := worldTemplates[tid]
	var a [2]uint32
	encontrada := false
	for _, cell := range template.Grids {
		libres := true
		for n := uint32(0); n < 4; n++ {
			libres = libres && cell.Column+n < 30 && template.isWalkable(cell.Row, cell.Column+n)
		}
		if libres {
			a, encontrada = [2]uint32{cell.Row, cell.Column}, true
			break
		}
	}
	if !encontrada {
		t.Skip("sin cuatro casillas seguidas")
	}
	b, c, d := [2]uint32{a[0], a[1] + 1}, [2]uint32{a[0], a[1] + 2}, [2]uint32{a[0], a[1] + 3}
	m := &worldMap{RandomID: 22, TemplateID: tid, Lands: []worldLand{
		{Row: b[0], Column: b[1], Type: worldTerrainIce},
		{Row: c[0], Column: c[1], Type: worldTerrainIce},
	}}
	// un paso de a a b: desliza por b y c y queda en d, la primera sin hielo
	got := m.slide(a, [][2]uint32{b}, nil, nil)
	if len(got) != 3 || got[1] != c || got[2] != d {
		t.Errorf("un paso sobre hielo desde %v: camino %v, tenía que seguir por %v hasta %v", a, got, c, d)
	}
	// con algo que no se puede pasar en c, frena en b
	m.addAttachment(&worldAttachment{Row: c[0], Column: c[1], Type: worldAttachEnemy, ID: 1, Data: 1})
	got = m.slide(a, [][2]uint32{b}, nil, nil)
	if len(got) != 2 || got[1] != c {
		t.Errorf("hielo con un enemigo en %v: camino %v, tenía que frenar sobre él", c, got)
	}
	// el camino de varios pasos sigue igual: la dirección es la del último paso
	m.Attachments = nil
	got = m.slide([2]uint32{a[0], a[1]}, [][2]uint32{a, b}, nil, nil)
	if len(got) != 4 || got[3] != d {
		t.Errorf("dos pasos hasta el hielo: camino %v, tenía que terminar en %v", got, d)
	}
}

// TestMotor_Sirena_CorrienteFrenaEnElEnemigo: una corriente que lleva a una
// casilla con enemigo deja la flota sobre él aunque esa casilla también
// tenga corriente (reporte de juego: el enemigo quedaba inalcanzable porque
// el deslizamiento lo pasaba por encima).
func TestMotor_Sirena_CorrienteFrenaEnElEnemigo(t *testing.T) {
	tid := worldRandomMaps[22].Templates[0][0]
	template := worldTemplates[tid]
	var a [2]uint32
	encontrada := false
	for _, cell := range template.Grids {
		if cell.Column+2 < 30 && template.isWalkable(cell.Row, cell.Column) && template.isWalkable(cell.Row, cell.Column+1) && template.isWalkable(cell.Row, cell.Column+2) {
			a, encontrada = [2]uint32{cell.Row, cell.Column}, true
			break
		}
	}
	if !encontrada {
		t.Skip("sin tres casillas seguidas")
	}
	b, c := [2]uint32{a[0], a[1] + 1}, [2]uint32{a[0], a[1] + 2}
	m := &worldMap{RandomID: 22, TemplateID: tid, Lands: []worldLand{
		{Row: a[0], Column: a[1], Type: worldTerrainStream, DirColumn: 1, Distance: 1},
		{Row: b[0], Column: b[1], Type: worldTerrainStream, DirColumn: 1, Distance: 1},
	}}
	m.addAttachment(&worldAttachment{Row: b[0], Column: b[1], Type: worldAttachEnemy, ID: 1, Data: 1})
	got := m.slide(a, [][2]uint32{a}, nil, nil)
	if len(got) != 2 || got[1] != b {
		t.Errorf("deslizamiento %v: tenía que frenar en el enemigo %v (no seguir a %v)", got, b, c)
	}
	// sin enemigo, la corriente sigue
	m.Attachments = nil
	if got := m.slide(a, [][2]uint32{a}, nil, nil); len(got) < 3 {
		t.Errorf("sin enemigo la corriente no siguió: %v", got)
	}
}

// esContenidoDeArea: un dispositivo, un artilugio de área o de borde, o la
// baliza.
func esContenidoDeArea(id uint32) bool {
	for _, d := range obscuredDevices {
		if d == id {
			return true
		}
	}
	return (slices.Contains(obscuredDraw, id) && !slices.Contains(obscuredWeatherRallies, id)) || slices.Contains(obscuredEdge, id) || id == obscuredGuideBeacon
}

// TestMotor_Sirena_ObscuredSorteoDeLasTablas: el armado de las tablas
// (controladores 1000001-1000003 y eventos de área 10000401-403) en 300
// zonas de cada tamaño: la mediana tiene 2 Rally Points, 1 artilugio de borde
// y un dispositivo (si salió un Rally Point con clima) o un artilugio de
// área; la grande 3 Rally Points, tantos dispositivos como Rally Points con
// clima, 3 - esos artilugios de área, 2 de borde y la baliza; ninguna tiene
// 1002100; los Rally Points que faltan son los simples (1000090).
func TestMotor_Sirena_ObscuredSorteoDeLasTablas(t *testing.T) {
	for _, id := range []uint32{20003, 20005} {
		tid := worldRandomMaps[id].Templates[0][0]
		template := worldTemplates[tid]
		grande := len(obscuredAreas(template)) >= 9
		for semilla := range uint64(300) {
			m := &worldMap{RandomID: id, TemplateID: tid}
			placeObscuredZone(m, template, worldRand(semilla))
			var clima, simples, dispositivos, areaG, borde, baliza int
			for _, a := range m.Attachments {
				if a.Type != worldAttachEvent {
					continue
				}
				switch {
				case a.ID == 1002100:
					t.Fatalf("%d semilla %d: 1002100, que ningún sorteo trae", id, semilla)
				case slices.Contains(obscuredWeatherRallies, a.ID):
					clima++
				case a.ID == obscuredPlainRally:
					simples++
				case slices.Contains(obscuredDraw, a.ID):
					areaG++
				case slices.Contains(obscuredEdge, a.ID):
					borde++
				case a.ID == obscuredGuideBeacon:
					baliza++
				default:
					for _, d := range obscuredDevices {
						if d == a.ID {
							dispositivos++
						}
					}
				}
			}
			if dispositivos != clima {
				t.Fatalf("%d semilla %d: %d dispositivos para %d Rally Points con clima", id, semilla, dispositivos, clima)
			}
			if grande {
				if clima+simples != 3 || areaG != 3-clima || borde != 2 || baliza != 1 {
					t.Fatalf("grande, semilla %d: clima %d simples %d área %d borde %d baliza %d", semilla, clima, simples, areaG, borde, baliza)
				}
			} else if clima+simples != 2 || clima+areaG != 1 || borde != 1 || baliza != 0 {
				t.Fatalf("mediana, semilla %d: clima %d simples %d área %d borde %d baliza %d", semilla, clima, simples, areaG, borde, baliza)
			}
		}
	}
}

// TestMotor_Sirena_EliteSoloEnLasGrandes: el segundo Rally Point destruido
// trae la élite DEFMOD solo en una zona grande, y ahí la cuenta de 5 turnos
// sigue (wiki JP); en una mediana no hay élite.
func TestMotor_Sirena_EliteSoloEnLasGrandes(t *testing.T) {
	oficial(t)
	for _, caso := range []struct {
		id    uint32
		elite bool
	}{{20003, false}, {20005, true}} {
		tid := worldRandomMaps[caso.id].Templates[0][0]
		m := &worldMap{RandomID: caso.id, TemplateID: tid}
		placeObscuredZone(m, worldTemplates[tid], worldRand(7))
		op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
		var rally *worldAttachment
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent && worldEvents[a.ID].Name == worldRallyName {
				rally = a
				break
			}
		}
		for range 2 {
			if err := op.runEffect(rally, 10000320, 0); err != nil { // 21 [100003, 100004, 100005]
				t.Fatal(err)
			}
		}
		elite := slices.ContainsFunc(m.Attachments, func(a *worldAttachment) bool { return a.ID >= 1000021 && a.ID <= 1000025 })
		if elite != caso.elite {
			t.Errorf("zona %d: élite %v (%v)", caso.id, elite, caso.elite)
		}
	}
	// la grande: con el segundo Rally Point caído la cuenta no vuelve a 0
	tid := worldRandomMaps[20005].Templates[0][0]
	m := &worldMap{RandomID: 20005, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(7))
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	m.Rallies = obscuredRallies(m)
	quitar := func() {
		i := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool { return worldEvents[a.ID].Name == worldRallyName })
		m.removeAttachment(m.Attachments[i])
	}
	quitar()
	m.ReinforceRounds = 3
	op.reinforceRallyDown()
	if m.ReinforceRounds != 0 {
		t.Errorf("el primero: cuenta %d (0)", m.ReinforceRounds)
	}
	m.ReinforceRounds = 3
	quitar()
	op.reinforceRallyDown()
	if m.ReinforceRounds != 3 {
		t.Errorf("el segundo en una grande: cuenta %d (3, sigue)", m.ReinforceRounds)
	}
}

// TestMotor_Sirena_OleadaPromovida: con la fase 100001 armada (cayó el primer
// Rally Point) la oleada es la promovida (1000014); antes, la común.
func TestMotor_Sirena_OleadaPromovida(t *testing.T) {
	oficial(t)
	tid := worldRandomMaps[20005].Templates[0][0]
	m := &worldMap{RandomID: 20005, TemplateID: tid}
	placeObscuredZone(m, worldTemplates[tid], worldRand(3))
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	cuenta := func(desde, hasta uint32) int {
		n := 0
		for _, a := range m.Attachments {
			if a.ID >= desde && a.ID <= hasta {
				n++
			}
		}
		return n
	}
	op.reinforce()
	if cuenta(1000015, 1000017) != 0 || cuenta(1000011, 1000013) == 0 {
		t.Errorf("antes de la fase 100001: promovidas %d, comunes %d", cuenta(1000015, 1000017), cuenta(1000011, 1000013))
	}
	m.arm(worldPhasePromoted)
	comunes := cuenta(1000011, 1000013)
	op.reinforce()
	if cuenta(1000015, 1000017) == 0 || cuenta(1000011, 1000013) != comunes {
		t.Errorf("con la fase 100001: promovidas %d, comunes %d → %d", cuenta(1000015, 1000017), comunes, cuenta(1000011, 1000013))
	}
}

// TestMotor_Sirena_RestosTresDeCinco: los restos a la deriva (5900 arma 1020)
// se hunden al recoger el tercero (5903 saca los otros dos), no antes.
func TestMotor_Sirena_RestosTresDeCinco(t *testing.T) {
	tid := worldRandomMaps[20003].Templates[0][0]
	m := &worldMap{RandomID: 20003, TemplateID: tid}
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	m.arm(1020)
	var nodos []*worldAttachment
	for i := range 5 {
		id := uint32(5901)
		if i == 4 {
			id = 5902
		}
		a := newWorldEvent(id, uint32(1+i), 1)
		m.addAttachment(a)
		nodos = append(nodos, a)
	}
	recoger := func(a *worldAttachment) {
		if err := op.runEffect(a, 5904, 0); err != nil { // 21 [1020]
			t.Fatal(err)
		}
		m.removeAttachment(a)
	}
	recoger(nodos[0])
	recoger(nodos[1])
	quedan := func() int {
		n := 0
		for _, a := range m.Attachments {
			if a.ID == 5901 || a.ID == 5902 {
				n++
			}
		}
		return n
	}
	if quedan() != 3 || !m.armed(1020) {
		t.Fatalf("tras dos: quedan %d (3), armado %v", quedan(), m.armed(1020))
	}
	recoger(nodos[2])
	if quedan() != 0 || m.armed(1020) {
		t.Errorf("tras el tercero: quedan %d (0), armado %v", quedan(), m.armed(1020))
	}
}

// TestMotor_Sirena_DispositivoDeComunicaciones: el segundo, el cuarto y el
// quinto movimiento con el dispositivo armado lo pasan a 5702, 5703 y 5704
// (los eventos 5706-5708 de las tablas); después se apaga.
func TestMotor_Sirena_DispositivoDeComunicaciones(t *testing.T) {
	oficial(t)
	tid := worldRandomMaps[20003].Templates[0][0]
	m := &worldMap{RandomID: 20003, TemplateID: tid}
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
	m.addAttachment(newWorldEvent(worldCommDevice, 3, 3))
	for _, t := range worldCommTriggers {
		m.arm(t)
	}
	estado := func() uint32 {
		for _, a := range m.Attachments {
			if a.ID >= 5701 && a.ID <= 5705 {
				return a.ID
			}
		}
		return 0
	}
	quiero := []uint32{5701, 5702, 5702, 5703, 5704}
	for i, w := range quiero {
		op.commMove()
		if got := estado(); got != w {
			t.Errorf("movimiento %d: dispositivo %d (%d)", i+1, got, w)
		}
	}
	if slices.ContainsFunc(worldCommTriggers, m.armed) {
		t.Errorf("tras el quinto siguen armados %v", m.Armed)
	}
}

// TestMotor_Sirena_FortalezaNodosAliados: en cada plantilla de
// fortaleza los dos nodos aliados están desde el comienzo en X020/X021, las
// flotas entran repartidas entre ellos, la única retoma llega a la 2.ª o 3.ª
// captura contra uno de ellos (Obstructor o Navigator) y, si no se la vence,
// retoma el nodo en 1 a 5 turnos.
func TestMotor_Sirena_FortalezaNodosAliados(t *testing.T) {
	probadas := 0
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] != worldZoneStronghold {
			continue
		}
		for _, entry := range worldRandomMaps[id].Templates {
			tid := entry[0]
			family, _ := strongholdLayout(tid, worldTemplates[tid])
			if family == 0 {
				continue
			}
			m := generateWorldMap(id, tid, uint64(tid))
			sh := m.Stronghold
			if len(sh.Allied) != 2 || sh.RetakeAt < 2 || sh.RetakeAt > 3 {
				t.Fatalf("%d: aliados %v, retoma a la captura %d", tid, sh.Allied, sh.RetakeAt)
			}
			for i, node := range sh.Allied {
				cell, _ := eventCell(family*1000 + 20 + uint32(i))
				if node.Root != cell || !m.hasEvent(node.Structure+structureFlagship-10) {
					t.Errorf("%d: nodo aliado %d en %v (X02%d en %v), marcador %v", tid, i, node.Root, i, cell, m.hasEvent(node.Structure+structureFlagship-10))
				}
			}
			cells := strongholdStartCells(m, 4)
			if len(cells) != 4 || chebyshev(cells[0], sh.Allied[0].Root) > chebyshev(cells[0], sh.Allied[1].Root) || chebyshev(cells[1], sh.Allied[1].Root) > chebyshev(cells[1], sh.Allied[0].Root) {
				t.Errorf("%d: entrada %v con aliados en %v y %v", tid, cells, sh.Allied[0].Root, sh.Allied[1].Root)
			}
			probadas++
		}
	}
	if probadas == 0 {
		t.Fatal("ninguna fortaleza con familia")
	}
	// la retoma, en una
	var zona, tid uint32
	for _, id := range slices.Sorted(maps.Keys(worldZones)) {
		if worldZones[id] == worldZoneStronghold {
			zona, tid = id, worldRandomMaps[id].Templates[0][0]
			break
		}
	}
	m := generateWorldMap(zona, tid, 9)
	sh := m.Stronghold
	op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(4)}
	retomas := func() int {
		n := 0
		for _, a := range m.Attachments {
			if a.Type == worldAttachEvent && (a.ID%1000 == 410 || a.ID%1000 == 411) && (a.ID/1000 == 6020 || a.ID/1000 == 6021) {
				n++
			}
		}
		return n
	}
	sh.RetakeAt = 2
	op.alliedRetakeDue(1)
	if retomas() != 0 || sh.Retake != nil {
		t.Fatal("retoma con una captura")
	}
	op.alliedRetakeDue(2)
	if retomas() != 1 || sh.Retake == nil || !sh.Retake.Allied || sh.Retake.Turns < 1 || sh.Retake.Turns > 5 {
		t.Fatalf("a la 2.ª captura: %d flotas, %+v", retomas(), sh.Retake)
	}
	node := sh.Allied[sh.Retake.Node]
	turnos := sh.Retake.Turns
	for range turnos - 1 {
		op.alliedRetakeRound()
	}
	if m.hasEvent(node.Structure + structureRetake) {
		t.Fatal("retomado antes de tiempo")
	}
	op.alliedRetakeRound()
	if !m.hasEvent(node.Structure+structureRetake) || sh.Retake != nil {
		t.Errorf("tras %d turnos: retoma %v, %+v", turnos, m.hasEvent(node.Structure+structureRetake), sh.Retake)
	}
	op.alliedRetakeDue(3)
	if sh.Retake != nil || sh.Retakes != 1 {
		t.Errorf("una segunda retoma: %+v (%d)", sh.Retake, sh.Retakes)
	}
}
