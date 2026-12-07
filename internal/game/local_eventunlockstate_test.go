//go:build !core

package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_EventosDesbloqueados_ListaGuardada: una lista de tareas (tipo
// 18, 5140 de r05) guardada cuando su ventana empezaba hoy, con
// event_unlock.json prendido y la ventana movida 60 días atrás, entrega los
// 7 días y el juego recibe el comienzo nuevo (data1). Apagado, sigue
// entregando un día por día desde lo guardado.
func TestLocal_EventosDesbloqueados_ListaGuardada(t *testing.T) {
	for _, caso := range []struct {
		nombre  string
		config  string
		septimo bool
	}{
		{"prendido", `{"enabled": true, "days": 60}`, true},
		{"apagado", `{"enabled": false, "days": 60}`, false},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			conConfig(t, "event_unlock.json", texto(caso.config), nil)
			vieja, ok := activityConfigs[5140]
			if !ok || vieja.Type != activityTypeTaskList {
				t.Fatalf("5140: %+v", vieja)
			}
			t.Cleanup(func() { activityConfigs[5140] = vieja })
			dias := taskListDays(vieja)
			if len(dias) != 7 {
				t.Fatalf("5140 con %d días", len(dias))
			}
			hoy := startOfDay(time.Now())
			abrir := func(desde time.Time) {
				c := vieja
				c.Time = gamedata.Window{Start: desde, End: hoy.AddDate(0, 0, 30)}
				activityConfigs[5140] = c
			}
			game := nuevoJuego(t)
			com := nuevoComandante(t, game.DB, time.Now())
			pedir := func() {
				if r := operar(t, game, com.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5140), Cmd: proto.Uint32(1)}); r.GetResult() != 0 {
					t.Fatalf("cmd 1: result %d", r.GetResult())
				}
			}
			// la rotación se activó hoy: el juego pide la lista y queda guardada
			abrir(hoy)
			pedir()
			// después las ventanas empiezan 60 días antes (event_unlock)
			abrir(hoy.AddDate(0, 0, -60))
			pedir()
			_, err := game.DB.GetTask(context.Background(), db.GetTaskParams{CommanderID: com.ID, TaskID: dias[6][0]})
			if got := err == nil; got != caso.septimo {
				t.Errorf("tarea del día 7 (%d) entregada: %v, se esperaba %v", dias[6][0], got, caso.septimo)
			}
		})
	}
}
