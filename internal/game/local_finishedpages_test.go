//go:build !core

package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestLocal_PaginasTerminadas_SalenDelPanel:
// una página que no es más que premios y está cobrada entera se
// manda vencida (el juego la saca del panel de Eventos); a medio cobrar,
// con su fin de siempre. Login de 7 días (5152 de r05, tipo 3) y lista de
// tareas por día (5140, tipo 18).
func TestLocal_PaginasTerminadas_SalenDelPanel(t *testing.T) {
	conConfig(t, "finished_pages.json", texto(`{"enabled": true, "types": [3, 18, 86]}`), nil)
	game := nuevoJuego(t)
	com := nuevoComandante(t, game.DB, time.Now())
	ctx, ahora := context.Background(), time.Now()
	const fin = uint32(4102444799)

	login, ok := activityConfigs[5152]
	if !ok || login.Type != activityType7DaysLogin {
		t.Fatalf("5152: %+v", login)
	}
	dias := uint32(len(sevenDaySignConfigs[login.ConfigID].FrontDrops))
	if dias == 0 {
		t.Fatal("5152 sin días")
	}
	for _, caso := range []struct {
		cobrados uint32
		vencida  bool
	}{{dias - 1, false}, {dias, true}} {
		stop, err := localFinishedPage(ctx, game.DB.Queries, com.ID, login, db.CommanderActivity{Data1: caso.cobrados}, fin, ahora)
		if err != nil {
			t.Fatal(err)
		}
		if got := stop < uint32(ahora.Unix()); got != caso.vencida {
			t.Errorf("login con %d de %d días: vencida %v, se esperaba %v", caso.cobrados, dias, got, caso.vencida)
		}
	}

	lista, ok := activityConfigs[5140]
	if !ok || lista.Type != activityTypeTaskList {
		t.Fatalf("5140: %+v", lista)
	}
	var tareas []uint32
	for _, dia := range taskListDays(lista) {
		tareas = append(tareas, dia...)
	}
	if _, err := acceptTasks(ctx, game.DB.Queries, com.ID, tareas, uint32(ahora.Unix())); err != nil {
		t.Fatal(err)
	}
	vencida := func() bool {
		stop, err := localFinishedPage(ctx, game.DB.Queries, com.ID, lista, db.CommanderActivity{}, fin, ahora)
		if err != nil {
			t.Fatal(err)
		}
		return stop < uint32(ahora.Unix())
	}
	for _, id := range tareas[:len(tareas)-1] {
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(ahora.Unix()), CommanderID: com.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if vencida() {
		t.Error("lista con una tarea sin cobrar mandada vencida")
	}
	if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(ahora.Unix()), CommanderID: com.ID, TaskID: tareas[len(tareas)-1]}); err != nil {
		t.Fatal(err)
	}
	if !vencida() {
		t.Error("lista cobrada entera sigue en el panel")
	}
}

// TestLocal_PaginasTerminadas_AlCobrar: al cobrar la
// última tarea de una lista por días abierta, el juego recibe la página
// vencida en el acto (SC_11201), sin esperar al próximo inicio de sesión;
// antes de la última, nada.
func TestLocal_PaginasTerminadas_AlCobrar(t *testing.T) {
	conConfig(t, "finished_pages.json", texto(`{"enabled": true, "types": [3, 18, 86]}`), nil)
	game := nuevoJuego(t)
	ahora := time.Now()
	com := nuevoComandante(t, game.DB, ahora)
	ctx := context.Background()
	var lista activityConfig
	for id, config := range activityConfigs {
		if config.Type != activityTypeTaskList || len(taskListDays(config)) == 0 {
			continue
		}
		if _, open := openActivity(id, ahora); open && (lista.ID == 0 || id < lista.ID) {
			lista = config
		}
	}
	if lista.ID == 0 {
		t.Skip("ninguna lista de tareas por día abierta en la rotación")
	}
	var tareas []uint32
	for _, dia := range taskListDays(lista) {
		tareas = append(tareas, dia...)
	}
	if _, err := acceptTasks(ctx, game.DB.Queries, com.ID, tareas, uint32(ahora.Unix())); err != nil {
		t.Fatal(err)
	}
	vencidas := func(pushes []proto.Message) int {
		n := 0
		for _, m := range pushes {
			if p, ok := m.(*protobuf.SC_11201); ok && p.GetActivityInfo().GetId() == lista.ID && p.GetActivityInfo().GetStopTime() < uint32(ahora.Unix()) {
				n++
			}
		}
		return n
	}
	ultima := tareas[len(tareas)-1]
	for _, id := range tareas[:len(tareas)-1] {
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(ahora.Unix()), CommanderID: com.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if tx, _ := enTx(t, game, com.ID, func(tx *Tx) error { return tx.localPageFinishedNow(tareas[0], ahora) }); vencidas(tx.pushesAfterReply) != 0 {
		t.Errorf("%d: con la última sin cobrar ya se mandó vencida", lista.ID)
	}
	tx, _ := enTx(t, game, com.ID, func(tx *Tx) error {
		if _, err := tx.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(ahora.Unix()), CommanderID: com.ID, TaskID: ultima}); err != nil {
			return err
		}
		return tx.localPageFinishedNow(ultima, ahora)
	})
	if vencidas(tx.pushesAfterReply) != 1 {
		t.Errorf("%d: al cobrar la última no se mandó vencida (%d avisos)", lista.ID, len(tx.pushesAfterReply))
	}
}
