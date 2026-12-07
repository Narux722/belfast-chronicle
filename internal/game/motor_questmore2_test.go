package game

// Las misiones de las rotaciones que quedaban en 0 (el campamento de
// Uncharted Summer, Reverse Pac-Man, equipo y vueltas de h04, la tarea oculta
// de una lista 18) y las Shinobi Teachings que quedaron en la bolsa.

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// progresoEmpujado es el progreso que un SC_20002 o un SC_20202 de lo que el
// cliente tiene para mandar da para la misión (false si no está).
func progresoEmpujado(t *testing.T, cliente *connection.Client, tarea uint32) (uint32, bool) {
	t.Helper()
	for _, e := range enviados(t, cliente) {
		switch msg := e.Msg.(type) {
		case *protobuf.SC_20002:
			for _, info := range msg.GetInfo() {
				if info.GetId() == tarea {
					return info.GetProgress(), true
				}
			}
		case *protobuf.SC_20202:
			for _, lista := range msg.GetInfo() {
				for _, info := range lista.GetTasks() {
					if info.GetId() == tarea {
						return info.GetProgress(), true
					}
				}
			}
		}
	}
	return 0, false
}

// TestMotor_PacmanMisiones: "Recruit N companions" (434) son los papeles
// contratados y "Clear any N stages" (436), los niveles de la lista pasados;
// pasar un nivel los empuja.
func TestMotor_PacmanMisiones(t *testing.T) {
	pagina := abrirActividad(t, 51131, activityTypeReversePacman)
	abrirTareas(t, 51133)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	enTx(t, game, c.ID, func(tx *Tx) error {
		for papel, afecto := range map[uint32]uint32{1: 5, 2: 1} {
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, pagina.ID, pacmanFavorabilityList, papel, afecto); err != nil {
				return err
			}
		}
		for nivel, tiempo := range map[uint32]uint32{1: 30, 3: 40, 21: 50} {
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, pagina.ID, pacmanStageList, nivel, tiempo); err != nil {
				return err
			}
		}
		return nil
	})
	for tarea, want := range map[uint32]uint32{27601: 2, 27580: 1, 27581: 1, 27582: 0, 27605: 3} {
		if got := progresoDe(t, game, c.ID, tarea); got != want {
			t.Errorf("misión %d: %d, se esperaba %d", tarea, got, want)
		}
	}
	cliente := clienteFalso(c.ID)
	if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(pagina.ID), Cmd: proto.Uint32(3), Arg1: proto.Uint32(5), Arg2: proto.Uint32(60)}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_11203](t, cliente, 11203); r.GetResult() != 0 {
		t.Fatalf("pasar el nivel 5: result %d", r.GetResult())
	}
	if got, ok := progresoEmpujado(t, cliente, 27582); !ok || got != 1 {
		t.Errorf("27582 (Stage-5 o 6) después de pasar el 5: empujado %v, progreso %d", ok, got)
	}
}

// TestMotor_EquipoYVueltas: "Upgrade the Goldburn equipment to +10" (1060,
// 18982: plantillas +10 a +13) es tener esa pieza; "Complete 5 laps in
// Yume's Journey" (109, 18984), las vueltas del tablero abierto.
func TestMotor_EquipoYVueltas(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddEquipment(89409, 1) }) // +9
	if got := progresoDe(t, game, c.ID, 18982); got != 0 {
		t.Errorf("18982 con Goldburn +9: %d", got)
	}
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddEquipment(89410, 1) }) // +10
	if got := progresoDe(t, game, c.ID, 18982); got != 1 {
		t.Errorf("18982 con Goldburn +10: %d, se esperaba 1", got)
	}
	tablero := abrirActividad(t, 4933, activityTypeMonopoly)
	if got := progresoDe(t, game, c.ID, 18984); got != 0 {
		t.Errorf("18984 con el tablero recién abierto: %d", got)
	}
	if err := game.DB.SaveActivity(context.Background(), db.SaveActivityParams{CommanderID: c.ID, ActivityID: tablero.ID, Data1List: []uint32{0, 12, 6}}); err != nil {
		t.Fatal(err)
	}
	if got := progresoDe(t, game, c.ID, 18984); got != 5 {
		t.Errorf("18984 en la vuelta 6 (cinco completas): %d, se esperaba 5", got)
	}
}

// TestMotor_TareaOcultaDeLaLista: la tarea oculta 27033 (sub 90, "las de
// target_id cobradas") de la lista 18 del 9.o aniversario (50610) cuenta la
// 27032 cobrada, y el cobro la empuja.
func TestMotor_TareaOcultaDeLaLista(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{27032, 27033}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	if got := progresoDe(t, game, c.ID, 27033); got != 0 {
		t.Errorf("27033 con 27032 sin cobrar: %d", got)
	}
	if err := game.DB.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: 1, CommanderID: c.ID, TaskID: 27032}); err != nil {
		t.Fatal(err)
	}
	cliente := clienteFalso(c.ID)
	if err := game.handleSubmitTask(cliente, &protobuf.CS_20005{Id: proto.Uint32(27032)}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_20006](t, cliente, 20006); r.GetResult() != 0 {
		t.Fatalf("cobrar 27032: result %d", r.GetResult())
	}
	if got, ok := progresoEmpujado(t, cliente, 27033); !ok || got != 1 {
		t.Errorf("27033 después de cobrar 27032: empujado %v, progreso %d", ok, got)
	}
	if _, ok, err := game.taskClaim(ctx, c.ID, 27033); err != nil || !ok {
		t.Errorf("27033 no se puede cobrar (%v)", err)
	}
}

// TestMotor_DojoNinja_EnsenanzasEnLaBolsa: las Teachings que las misiones
// pagaron como ítem antes de train.go pasan al entrar a donde el dojo las
// lee: el ítem virtual con el dojo cerrado y su data1 con el dojo abierto; la
// segunda vez no queda nada que pasar.
func TestMotor_DojoNinja_EnsenanzasEnLaBolsa(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	const teachings = 59507
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.Queries.AddItem(tx.ctx, db.AddItemParams{CommanderID: tx.commanderID, ItemID: teachings, Count: 300})
	})
	convertir := func() uint32 {
		var movidas uint32
		enTx(t, game, c.ID, func(tx *Tx) (err error) {
			movidas, err = tx.convertTrainItems(time.Now())
			return err
		})
		return movidas
	}
	enBolsa := func() uint32 {
		items, err := game.DB.ListItems(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range items {
			if row.ItemID == teachings {
				return row.Count
			}
		}
		return 0
	}
	virtuales := func() uint32 {
		n, _ := game.DB.GetVirtualItem(ctx, db.GetVirtualItemParams{CommanderID: c.ID, ItemID: teachings})
		return n
	}
	if _, abierto := openActivity(5099, time.Now()); abierto {
		t.Fatal("el dojo 5099 está abierto en los datos de prueba: la primera parte no prueba el dojo cerrado")
	}
	if n := convertir(); n != 300 || enBolsa() != 0 || virtuales() != 300 {
		t.Errorf("dojo cerrado: movidas %d, bolsa %d, virtuales %d; se esperaba 300, 0, 300", n, enBolsa(), virtuales())
	}
	if n := convertir(); n != 0 {
		t.Errorf("segunda vuelta con el dojo cerrado: %d movidas", n)
	}
	dojo := abrirActividad(t, 5099, activityTypeTrain)
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.Queries.AddItem(tx.ctx, db.AddItemParams{CommanderID: tx.commanderID, ItemID: teachings, Count: 50})
	})
	if n := convertir(); n != 350 || enBolsa() != 0 || virtuales() != 0 {
		t.Errorf("dojo abierto: movidas %d, bolsa %d, virtuales %d; se esperaba 350, 0, 0", n, enBolsa(), virtuales())
	}
	if got := estadoDe(t, game, c.ID, dojo).Data1; got != 350 {
		t.Errorf("data1 del dojo: %d, se esperaba 350", got)
	}
	if n := convertir(); n != 0 {
		t.Errorf("segunda vuelta con el dojo abierto: %d movidas", n)
	}
}

// TestMotor_FiebreDOA: en los mapas del evento de DOA (capítulos de modelo
// 11) la batalla que llena el medidor (doa_fever_count, 4 victorias) pone el
// buff de Fever (8761) en buff_list con SC_13105, y cada victoria con el buff
// cuenta para "Win 60 battles while in Fever Mode" (sub_type 13, 25408).
func TestMotor_FiebreDOA(t *testing.T) {
	const capitulo, fiebre = 2020001, 8761
	template := chapterTemplates[capitulo]
	if template == nil {
		t.Fatalf("sin el capítulo %d", capitulo)
	}
	info := newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
	info.KillCount = proto.Uint32(3)
	session := &chapterSession{template: template, info: info}
	if session.startFever() || len(buffWinEvents(session)) != 0 {
		t.Fatalf("con 3 victorias ya hay Fever: %v", info.GetBuffList())
	}
	if campana := (&chapterSession{template: chapterTemplates[101], info: &protobuf.CURRENTCHAPTERINFO{KillCount: proto.Uint32(9)}}); campana.startFever() {
		t.Error("un capítulo de campaña entró en Fever")
	}

	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	info.KillCount = proto.Uint32(4)
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	cliente := clienteFalso(c.ID)
	if err := game.handleChapterBattleResult(cliente, &protobuf.CS_13106{}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_13105](t, cliente, 13105); !slices.Contains(r.GetBuffList(), fiebre) {
		t.Fatalf("SC_13105 con 4 victorias: buff_list %v, se esperaba %d", r.GetBuffList(), fiebre)
	}
	guardada, err := loadChapter(ctx, game.DB.Queries, c.ID)
	if err != nil || guardada == nil || !slices.Contains(guardada.info.GetBuffList(), fiebre) {
		t.Fatalf("el capítulo guardado no tiene el buff (%v)", err)
	}
	if guardada.startFever() {
		t.Error("el buff se agregó dos veces")
	}

	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{25408}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		tx.event(buffWinEvents(guardada)...)
		return nil
	})
	task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: 25408})
	if err != nil {
		t.Fatal(err)
	}
	if task.Progress != 1 {
		t.Errorf("25408 después de una victoria en Fever: %d, se esperaba 1", task.Progress)
	}
}
