package game

// El cambio de día: lo que el servidor empuja a medianoche a un
// cliente que está jugando (newDay): las diarias aceptadas antes del día
// nuevo se dan otra vez, una sola vez por día, el lunes las semanales
// empiezan de nuevo, y SC_20015 va al final para que el cliente corra su
// cambio de día enseguida.

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// diaNuevo corre newDay para day con un cliente falso y devuelve lo enviado.
func diaNuevo(t *testing.T, game *Game, commanderID uint32, day time.Time) []enviado {
	t.Helper()
	client := clienteFalso(commanderID)
	if err := game.newDay(client, day); err != nil {
		t.Fatal(err)
	}
	return enviados(t, client)
}

func tipos(envios []enviado) []string {
	var out []string
	for _, e := range envios {
		out = append(out, string(e.Msg.ProtoReflect().Descriptor().Name()))
	}
	return out
}

// TestMotor_Reloj_CambioDeDia: un martes con las diarias aceptadas, el cambio
// al miércoles las da otra vez (SC_20004 y SC_20003, aceptadas a medianoche) y
// termina con SC_20015; repetir el mismo día no las vuelve a dar; el cambio al
// lunes empieza las semanales (SC_20101).
func TestMotor_Reloj_CambioDeDia(t *testing.T) {
	if !dailyTasks.on || len(dailyTasks.ids) == 0 {
		t.Skip("sin diarias en los datos")
	}
	zona := gamedata.Zone()
	martes := time.Date(2026, 12, 1, 12, 0, 0, 0, zona)
	if martes.Weekday() != time.Tuesday {
		t.Fatalf("%v no es martes", martes)
	}
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, martes).ID
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, cmd, dailyTasks.ids, uint32(martes.Unix())); err != nil {
		t.Fatal(err)
	}
	// la semana del comandante queda anotada en el primer cambio
	if _, err := game.resetWeekIfDue(ctx, cmd, martes); err != nil {
		t.Fatal(err)
	}

	miercoles := nextDay(martes)
	envios := diaNuevo(t, game, cmd, miercoles)
	nombres := tipos(envios)
	if len(nombres) == 0 || nombres[len(nombres)-1] != "SC_20015" {
		t.Fatalf("el cambio de día no termina con SC_20015: %v", nombres)
	}
	var quitadas []uint32
	for _, e := range envios {
		if m, ok := e.Msg.(*protobuf.SC_20004); ok {
			quitadas = append(quitadas, m.GetIdList()...)
		}
	}
	for _, id := range dailyTasks.ids {
		if !slices.Contains(quitadas, id) {
			t.Errorf("la diaria %d no se dio otra vez (SC_20004 %v)", id, quitadas)
		}
		task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: cmd, TaskID: id})
		if err != nil || int64(task.AcceptTime) != miercoles.Unix() {
			t.Errorf("diaria %d: aceptada %d (%v), se esperaba la medianoche %d", id, task.AcceptTime, err, miercoles.Unix())
		}
	}
	if slices.Contains(nombres, "SC_20101") {
		t.Error("un miércoles no empiezan las semanales")
	}

	otra := tipos(diaNuevo(t, game, cmd, miercoles))
	if slices.Contains(otra, "SC_20004") || slices.Contains(otra, "SC_20003") {
		t.Errorf("el mismo día dos veces volvió a dar las diarias: %v", otra)
	}

	lunes := time.Date(2026, 12, 7, 0, 0, 0, 0, zona)
	if got := tipos(diaNuevo(t, game, cmd, lunes)); !slices.Contains(got, "SC_20101") {
		t.Errorf("el lunes no empezaron las semanales: %v", got)
	}
}
