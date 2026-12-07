package game

// Las tareas de los marcos 87 (task_level, task_ship).

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// abrirMarco abre 50321 (r04, Light-Chasing Sea of Stars: el marco 35, tareas
// 1-4 de jefes y 5-9 de naves, todas "Obtain").
func abrirMarco(t *testing.T) activityConfig {
	t.Helper()
	const act = 50321
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypePTOther || viejo.ConfigID != 35 {
		t.Fatalf("50321: %+v, el cliente dice tipo 87 con el marco 35", viejo)
	}
	abierta := viejo
	abierta.Time = gamedata.Window{Start: time.Now().Add(-day), End: time.Now().Add(20 * day)}
	activityConfigs[act] = abierta
	t.Cleanup(func() { activityConfigs[act] = viejo })
	return abierta
}

// tareasDeMarco es la entrada de SC_20201 de 50321.
func tareasDeMarco(t *testing.T, game *Game, commanderID uint32) *protobuf.ACT_TASK_INIT_LIST {
	t.Helper()
	lista, err := game.activityTasksList(context.Background(), game.DB.Queries, commanderID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range lista.GetInfo() {
		if info.GetActId() == 50321 {
			return info
		}
	}
	t.Fatalf("SC_20201 sin 50321: %v", lista.GetInfo())
	return nil
}

func entregarMarco(t *testing.T, game *Game, commanderID uint32, ids ...uint32) (*protobuf.SC_20206, *connection.Client) {
	t.Helper()
	cliente := clienteFalso(commanderID)
	if err := game.handleSubmitActivityTasks(cliente, &protobuf.CS_20205{ActId: proto.Uint32(50321), TaskIds: ids}); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_20206](t, cliente, 20206), cliente
}

// progresoDeMarco es el progreso de una tarea de 50321 en los SC_20202.
func progresoDeMarco(msgs []proto.Message, tarea uint32) (uint32, bool) {
	for _, msg := range msgs {
		push, ok := msg.(*protobuf.SC_20202)
		if !ok {
			continue
		}
		for _, info := range push.GetInfo() {
			for _, task := range info.GetTasks() {
				if info.GetActId() == 50321 && task.GetId() == tarea {
					return task.GetProgress(), true
				}
			}
		}
	}
	return 0, false
}

// TestOraculo_Marcos_Tareas: las tareas del marco llegan en SC_20201 con su
// id de task_level/task_ship (getTypeData); "Obtain" se cumple con la nave
// en el Archivo y avisa con SC_20202; entregarla suma sus puntos a data1
// (el cliente los suma él mismo) y la saca (SC_20204), y ya no se entrega
// otra vez; una sin cumplir no se entrega.
func TestOraculo_Marcos_Tareas(t *testing.T) {
	config := abrirMarco(t)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)

	info := tareasDeMarco(t, game, c.ID)
	var ids []uint32
	for _, task := range info.GetTasks() {
		ids = append(ids, task.GetId())
		if task.GetProgress() != 0 {
			t.Errorf("tarea %d con progreso %d en un comandante nuevo", task.GetId(), task.GetProgress())
		}
	}
	if !slices.Equal(ids, []uint32{1, 2, 3, 4, 5, 6, 7, 8, 9}) || len(info.GetFinishIds()) != 0 {
		t.Fatalf("SC_20201 de 50321: tareas %v, terminadas %v (1-9, ninguna)", ids, info.GetFinishIds())
	}

	// [5, 11802, 1, 800]: "Obtain" la nave del grupo 11802
	_, pushes := enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(118021)
		return err
	})
	if p, ok := progresoDeMarco(pushes, 5); !ok || p != 1 {
		t.Errorf("SC_20202 de la tarea 5 al conseguir la nave: %d, %v (1)", p, ok)
	}
	if _, ok := progresoDeMarco(pushes, 6); ok {
		t.Error("SC_20202 de la tarea 6 sin su nave")
	}

	if r, _ := entregarMarco(t, game, c.ID, 6); r.GetResult() == 0 {
		t.Error("se entregó la tarea 6 sin su nave")
	}
	if r, _ := entregarMarco(t, game, c.ID, 99); r.GetResult() == 0 {
		t.Error("se entregó una tarea que el marco no tiene")
	}
	if r, _ := entregarMarco(t, game, c.ID, 5, 5); r.GetResult() == 0 {
		t.Error("se entregó la 5 dos veces en un pedido")
	}
	r, cliente := entregarMarco(t, game, c.ID, 5)
	if r.GetResult() != 0 {
		t.Fatalf("entregar la 5: result %d", r.GetResult())
	}
	quitadas := primero[*protobuf.SC_20204](t, cliente, 20204)
	if len(quitadas.GetInfo()) != 1 || len(quitadas.GetInfo()[0].GetTasks()) != 1 || quitadas.GetInfo()[0].GetTasks()[0].GetId() != 5 {
		t.Errorf("SC_20204: %v (la 5)", quitadas.GetInfo())
	}
	state, err := activityState(context.Background(), game.DB.Queries, c.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != 800 {
		t.Errorf("data1 %d (los 800 de la tarea 5)", state.Data1)
	}
	if r, _ := entregarMarco(t, game, c.ID, 5); r.GetResult() == 0 {
		t.Error("se entregó la 5 dos veces")
	}
	info = tareasDeMarco(t, game, c.ID)
	if !slices.Equal(info.GetFinishIds(), []uint32{5}) || slices.ContainsFunc(info.GetTasks(), func(task *protobuf.ACT_TASK) bool { return task.GetId() == 5 }) {
		t.Errorf("SC_20201 después: tareas %v, terminadas %v (la 5 terminada)", info.GetTasks(), info.GetFinishIds())
	}

	// cerrado el marco, sus tareas no llegan ni se entregan
	cerrada := config
	cerrada.Time = gamedata.Window{Start: time.Now().Add(-20 * day), End: time.Now().Add(-day)}
	activityConfigs[config.ID] = cerrada
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(104011) // [6, 10401, 1, 600]
		return err
	})
	lista, err := game.activityTasksList(context.Background(), game.DB.Queries, c.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(lista.GetInfo(), func(info *protobuf.ACT_TASK_INIT_LIST) bool { return info.GetActId() == 50321 }) {
		t.Error("SC_20201 con el marco cerrado")
	}
	if r, _ := entregarMarco(t, game, c.ID, 6); r.GetResult() == 0 {
		t.Error("se entregó una tarea del marco cerrado")
	}
}

// TestOraculo_Marcos_LimiteCompleto: "Fully Limit Break" (task_ship 2) se
// cumple con una nave del grupo en su estrella máxima (Ship:isMaxStar), en el
// Archivo; con menos, no.
func TestOraculo_Marcos_LimiteCompleto(t *testing.T) {
	tarea := frameTask{id: 7, group: 10117, kind: frameTaskShipLimitBroken, target: 1}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	progreso := func() uint32 {
		t.Helper()
		estado, err := loadFrameProgress(context.Background(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := estado.of(1, tarea)
		return p
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(101173) // estrella 4 de 5
		return err
	})
	if p := progreso(); p != 0 {
		t.Errorf("con la nave en 4 estrellas de 5: %d (0)", p)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(101174) // 5 de 5
		return err
	})
	if p := progreso(); p != 1 {
		t.Errorf("con la nave en su estrella máxima: %d (1)", p)
	}
	obtener := frameTask{id: 8, group: 10117, kind: frameTaskShipObtain, target: 1}
	estado, _ := loadFrameProgress(context.Background(), game.DB.Queries, c.ID)
	if p, _ := estado.of(1, obtener); p != 1 {
		t.Errorf("Obtain con la nave en el Archivo: %d (1)", p)
	}
}

// TestOraculo_Marcos_Limite: el límite que pide task_level ("Limit Break 1",
// "Limit Break 2", "max Limit Break"; 0 ninguno), en estrellas sobre la
// primera plantilla del grupo.
func TestOraculo_Marcos_Limite(t *testing.T) {
	// 101171-101174: estrellas 2 a 5 de 5
	casos := []struct {
		plantilla, limite uint32
		cumple            bool
	}{
		{101171, 0, true}, {101171, 1, false}, {101172, 1, true}, {101172, 2, false},
		{101173, 2, true}, {101173, 3, false}, {101174, 3, true}, {101174, 1, true},
	}
	for _, caso := range casos {
		if got := frameLimitBroken(caso.plantilla, caso.limite); got != caso.cumple {
			t.Errorf("%d con límite %d: %v (%v)", caso.plantilla, caso.limite, got, caso.cumple)
		}
	}
}

// jefeDelMarco gana al jefe de 1-2 con la flota (la vida de cada nave) y da
// los mensajes de la batalla. La tarea 1 del marco 35 pasa a pedir el jefe de
// las etapas con una nave del grupo 10117 en su límite máximo, 3 veces.
func jefeDelMarco(t *testing.T, etapas, plantillas, vidas []uint32) []proto.Message {
	t.Helper()
	abrirMarco(t)
	frames := eventPages().frames
	viejo := frames[35]
	nuevo := viejo
	nuevo.TaskLevel = slices.Clone(viejo.TaskLevel)
	nuevo.TaskLevel[0] = frameLevelTask{ID: 1, Group: 10117, LimitBreak: frameMaxLimitBreak, Chapters: etapas, Target: 3, Points: 200}
	frames[35] = nuevo
	t.Cleanup(func() { frames[35] = viejo })

	ctx := context.Background()
	game, cid, flota := salidaDePrueba(t, 102, plantillas, 0)
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	var objetivo *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			objetivo = cell
			break
		}
	}
	if objetivo == nil {
		t.Fatal("1-2 sin enemigos")
	}
	setCell(objetivo, attachBoss, session.template.bosses[0], cellFlagActive)
	session.info.MainGroupList[0].Pos = cellPos(objetivo.GetPos().GetRow(), objetivo.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	client := clienteFalso(cid)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: objetivo.ItemId, ShipIdList: flota}); err != nil {
		t.Fatal(err)
	}
	var stats []*protobuf.STATISTICSINFO
	for i, id := range flota {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(vidas[i])})
	}
	client = clienteFalso(cid)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: objetivo.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	var msgs []proto.Message
	for _, e := range enviados(t, client) {
		msgs = append(msgs, e.Msg)
	}
	if r := primero[*protobuf.SC_40004](t, client, 40004); r.GetResult() != 0 {
		t.Fatalf("CS_40003: %d", r.GetResult())
	}
	return msgs
}

// TestOraculo_Marcos_Jefe: "Defeat the Boss Fleet of <etapas> N times with
// <límite> <nave> in your fleet. <nave> must remain afloat.": cuenta el jefe
// de sus etapas con una nave del grupo en el límite pedido y con vida; sin el
// límite, hundida o en otra etapa, no.
func TestOraculo_Marcos_Jefe(t *testing.T) {
	if p, ok := progresoDeMarco(jefeDelMarco(t, []uint32{102}, []uint32{101174, 101171}, []uint32{fullHP, fullHP}), 1); !ok || p != 1 {
		t.Errorf("jefe con la nave en su límite máximo a flote: %d, %v (1)", p, ok)
	}
	if p, ok := progresoDeMarco(jefeDelMarco(t, []uint32{102}, []uint32{101173, 101171}, []uint32{fullHP, fullHP}), 1); ok {
		t.Errorf("jefe con la nave sin su límite máximo: SC_20202 %d (nada)", p)
	}
	if p, ok := progresoDeMarco(jefeDelMarco(t, []uint32{102}, []uint32{101174, 101171}, []uint32{0, fullHP}), 1); ok {
		t.Errorf("jefe con la nave hundida: SC_20202 %d (nada)", p)
	}
	if p, ok := progresoDeMarco(jefeDelMarco(t, []uint32{103}, []uint32{101174, 101171}, []uint32{fullHP, fullHP}), 1); ok {
		t.Errorf("jefe de otra etapa: SC_20202 %d (nada)", p)
	}
}

// TestMotor_Marcos_CobroConPuntos: el marco se cobra cuando los puntos de las tareas entregadas
// alcanzan su objetivo (el del marco 35 baja a 800 en la prueba).
func TestMotor_Marcos_CobroConPuntos(t *testing.T) {
	config := abrirMarco(t)
	frames := eventPages().frames
	viejo := frames[35]
	nuevo := viejo
	nuevo.Target = 800
	frames[35] = nuevo
	t.Cleanup(func() { frames[35] = viejo })
	oficial(t)

	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	cobrar := func() error {
		_, _, err := game.commit(t.Context(), c.ID, func(tx *Tx) error {
			_, err := tx.claimAvatarFrame(config, 1)
			return err
		})
		return err
	}
	if err := cobrar(); err != errPtNotReached {
		t.Errorf("sin puntos: %v (el rechazo)", err)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(118021) // [5, 11802, 1, 800]
		return err
	})
	if r, _ := entregarMarco(t, game, c.ID, 5); r.GetResult() != 0 {
		t.Fatalf("entregar la 5: result %d", r.GetResult())
	}
	if err := cobrar(); err != nil {
		t.Errorf("con los 800 de la tarea 5: %v (se cobra)", err)
	}
}
