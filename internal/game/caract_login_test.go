//go:build !core

package game

// Efectos del login (handleLoadPlayerData), partidos
// entre el motor (catch-up, Mystery, diarias, 7311) y la capa (packs de la
// rotación, auto-lock). El handler entero (la ráfaga del login, watchDays y
// connect) lo cubre la transcripción; acá, cada función que llama.

import (
	"context"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// tareaAceptada es la hora en que se aceptó la tarea (0 si no la tiene).
func tareaAceptada(t *testing.T, game *Game, commanderID, id uint32) uint32 {
	t.Helper()
	rows, err := game.DB.ListTasks(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.TaskID == id {
			return r.AcceptTime
		}
	}
	return 0
}

// La misión semanal de Private Quarters (7311) se da desde el nivel 80, una vez.
func TestCaract_Login_Semanal7311(t *testing.T) {
	if slices.Contains(weeklyFixedTasksAt(79), 7311) || !slices.Contains(weeklyFixedTasksAt(80), 7311) {
		t.Fatalf("nivel 79: %v; nivel 80: %v", weeklyFixedTasksAt(79), weeklyFixedTasksAt(80))
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ahora := uint32(diaTienda.Unix())
	tiene := func() bool {
		ids, err := game.DB.ListWeeklyTaskIDs(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(ids, 7311) || tareaAceptada(t, game, c.ID, 7311) != 0
	}
	if _, err := acceptTasks(context.Background(), game.DB.Queries, c.ID, weeklyFixedTasksAt(79), ahora); err != nil {
		t.Fatal(err)
	}
	if tiene() {
		t.Fatal("nivel 79 ya tiene la 7311")
	}
	added, err := acceptTasks(context.Background(), game.DB.Queries, c.ID, weeklyFixedTasksAt(80), ahora)
	if err != nil {
		t.Fatal(err)
	}
	if !tiene() {
		t.Fatalf("nivel 80 sin la 7311 (agregó %v)", added)
	}
	again, err := acceptTasks(context.Background(), game.DB.Queries, c.ID, weeklyFixedTasksAt(80), ahora)
	if err != nil {
		t.Fatal(err)
	}
	if again != nil && len(again.GetInfo()) > 0 {
		t.Fatalf("la segunda vez agregó %v", again.GetInfo())
	}
}

// Los Mystery de la bolsa se convierten en algo de su pozo, uno por uno.
func TestCaract_Login_Mystery(t *testing.T) {
	var id uint32
	for _, candidato := range []uint32{54012, 54013, 54014, 54015, 54016, 54017, 54018} {
		if mysteryPlaceholder(candidato) && len(dropPools[candidato]) > 0 {
			id = candidato
			break
		}
	}
	if id == 0 {
		t.Fatal("ningún Mystery Gear Part con pozo")
	}
	pozo := map[uint32]bool{}
	for _, ref := range dropPools[id] {
		pozo[ref.id] = true
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddItem(id, 3) })
	items := func() map[uint32]uint32 {
		rows, err := game.DB.ListItems(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		m := map[uint32]uint32{}
		for _, r := range rows {
			m[r.ItemID] = r.Count
		}
		return m
	}
	antes := items()
	var n uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		var err error
		n, err = tx.convertMysteryItems()
		return err
	})
	despues := items()
	if n != 3 || despues[id] != 0 {
		t.Fatalf("convirtió %d, quedan %d", n, despues[id])
	}
	ganados := uint32(0)
	for item, cnt := range despues {
		if cnt > antes[item] {
			if !pozo[item] {
				t.Errorf("ganó %d, que no está en el pozo de %d", item, id)
			}
			ganados += cnt - antes[item]
		}
	}
	if ganados != 3 {
		t.Fatalf("ganó %d piezas, se esperaban 3", ganados)
	}
	// otra vez: nada que convertir
	enTx(t, game, c.ID, func(tx *Tx) error {
		var err error
		n, err = tx.convertMysteryItems()
		return err
	})
	if n != 0 {
		t.Fatalf("la segunda vez convirtió %d", n)
	}
}

// El catch-up de investigación al entrar no falla y es estable: dos veces
// seguidas dejan las mismas tareas.
func TestCaract_Login_CatchUp(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	tareas := func() []db.ListTasksRow {
		rows, err := game.DB.ListTasks(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	antes := len(tareas())
	if err := game.syncTecCatchup(context.Background(), c.ID, diaTienda); err != nil {
		t.Fatal(err)
	}
	primera := tareas()
	if err := game.syncTecCatchup(context.Background(), c.ID, diaTienda); err != nil {
		t.Fatal(err)
	}
	if segunda := tareas(); len(segunda) != len(primera) {
		t.Fatalf("tareas: %d, %d después del primer catch-up, %d después del segundo", antes, len(primera), len(segunda))
	}
	t.Logf("tareas de un comandante nuevo: %d antes del catch-up, %d después", antes, len(primera))
}
