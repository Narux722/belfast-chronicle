//go:build !core

package game

// Efectos del login (handleLoadPlayerData), partidos
// entre el motor (catch-up, Mystery, diarias, 7311) y la capa (packs de la
// rotación, auto-lock). El handler entero (la ráfaga del login, watchDays y
// connect) lo cubre la transcripción; acá, cada función que llama.

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// conExtraPacks cambia la configuración de extra_packs.json (leída una vez)
// durante la prueba.
func conExtraPacks(t *testing.T, cambiar func(*extraPacksConfig)) {
	t.Helper()
	antes := extraPacks
	config, err := antes()
	if err != nil {
		t.Fatal(err)
	}
	cambiar(&config)
	extraPacks = func() (extraPacksConfig, error) { return config, nil }
	t.Cleanup(func() { extraPacks = antes })
}

// conRotacion cambia campos de event_rotation.json (solo lo que se lee del
// archivo en cada uso: ReadRotation; las tablas cargadas no cambian).
func conRotacion(t *testing.T, cambios map[string]any) {
	t.Helper()
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Fatalf("event_rotation.json: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for k, v := range cambios {
		m[k] = v
	}
	out, _ := json.Marshal(m)
	conConfig(t, "event_rotation.json", texto(string(out)), nil)
}

func mandarPacksRotacion(t *testing.T, game *Game, commanderID uint32) int {
	t.Helper()
	var sent int
	enTx(t, game, commanderID, func(tx *Tx) error {
		var err error
		sent, err = tx.mailRotationPacks()
		return err
	})
	return sent
}

func TestCaract_Login_PacksRotacion(t *testing.T) {
	t.Run("config_real_apagado", func(t *testing.T) {
		if c, _ := extraPacks(); c.RotationMail {
			t.Skip("rotation_mail está encendido en la configuración real")
		}
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		if n := mandarPacksRotacion(t, game, c.ID); n != 0 {
			t.Fatalf("mandó %d", n)
		}
	})
	t.Run("encendido_una_vez_por_activacion", func(t *testing.T) {
		conExtraPacks(t, func(c *extraPacksConfig) { c.Enabled, c.RotationMail = true, true })
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		antes := buzon(t, game, c.ID)
		n := mandarPacksRotacion(t, game, c.ID)
		if n == 0 {
			t.Fatal("la rotación activa no mandó packs")
		}
		correos := buzon(t, game, c.ID) - antes
		if correos == 0 || correos > int64(n) {
			t.Fatalf("%d packs, %d correos", n, correos)
		}
		t.Logf("rotación activa: %d packs, %d correos", n, correos)
		if again := mandarPacksRotacion(t, game, c.ID); again != 0 {
			t.Fatalf("la misma activación volvió a mandar %d", again)
		}
		// otra activación de la misma rotación: otra vez
		conRotacion(t, map[string]any{"activated_at": "2026-12-01"})
		if again := mandarPacksRotacion(t, game, c.ID); again != n {
			t.Fatalf("la activación nueva mandó %d, la primera %d", again, n)
		}
	})
	t.Run("sin_rotacion_activa", func(t *testing.T) {
		conExtraPacks(t, func(c *extraPacksConfig) { c.Enabled, c.RotationMail = true, true })
		conRotacion(t, map[string]any{"active": ""})
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		if n := mandarPacksRotacion(t, game, c.ID); n != 0 {
			t.Fatalf("mandó %d", n)
		}
	})
	t.Run("extra_packs_apagado", func(t *testing.T) {
		conExtraPacks(t, func(c *extraPacksConfig) { c.Enabled, c.RotationMail = false, true })
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		if n := mandarPacksRotacion(t, game, c.ID); n != 0 {
			t.Fatalf("mandó %d", n)
		}
	})
}

// barcos son las naves del comandante por id.
func barcos(t *testing.T, game *Game, commanderID uint32) []db.Ship {
	t.Helper()
	ships, err := game.DB.ListShipsByCommander(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	return ships
}

func TestCaract_Login_AutoLock(t *testing.T) {
	const laffey = 101171
	preparar := func(t *testing.T) (*Game, db.Commander) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		enTx(t, game, c.ID, func(tx *Tx) error {
			_, err := tx.AddShip(laffey)
			return err
		})
		// sin trabas, para ver qué traba el login
		for _, s := range barcos(t, game, c.ID) {
			if err := game.DB.SetShipLocked(context.Background(), db.SetShipLockedParams{IsLocked: false, ID: s.ID, CommanderID: c.ID}); err != nil {
				t.Fatal(err)
			}
		}
		return game, c
	}
	t.Run("login_encendido", func(t *testing.T) {
		if !autoLockOn {
			t.Fatal("auto_lock está apagado en la configuración real")
		}
		game, c := preparar(t)
		ships := barcos(t, game, c.ID)
		n, err := lockOnePerGroup(context.Background(), game.DB.Queries, ships)
		if err != nil {
			t.Fatal(err)
		}
		grupos := map[uint32]bool{}
		for _, s := range ships {
			grupos[s.TemplateID/10] = true
		}
		if n != len(grupos) {
			t.Fatalf("trabó %d, hay %d grupos", n, len(grupos))
		}
		// de las dos Laffey (mismo nivel y plantilla), la más nueva
		var laffeys []db.Ship
		for _, s := range barcos(t, game, c.ID) {
			if s.TemplateID == laffey {
				laffeys = append(laffeys, s)
			}
		}
		if len(laffeys) != 2 || laffeys[0].IsLocked == laffeys[1].IsLocked {
			t.Fatalf("Laffey: %+v", laffeys)
		}
		nueva := laffeys[0]
		if laffeys[1].ID > nueva.ID {
			nueva = laffeys[1]
		}
		if !nueva.IsLocked {
			t.Fatal("quedó trabada la más vieja")
		}
		if n, _ := lockOnePerGroup(context.Background(), game.DB.Queries, barcos(t, game, c.ID)); n != 0 {
			t.Fatalf("el segundo login trabó %d", n)
		}
	})
	t.Run("login_apagado", func(t *testing.T) {
		if err := conConfig(t, "auto_lock.json", texto(`{"enabled": false}`), loadAutoLock); err != nil {
			t.Fatal(err)
		}
		game, c := preparar(t)
		if n, _ := lockOnePerGroup(context.Background(), game.DB.Queries, barcos(t, game, c.ID)); n != 0 {
			t.Fatalf("apagado trabó %d", n)
		}
	})
	t.Run("nave_nueva", func(t *testing.T) {
		for _, on := range []bool{true, false} {
			if !on {
				if err := conConfig(t, "auto_lock.json", texto(`{"enabled": false}`), loadAutoLock); err != nil {
					t.Fatal(err)
				}
			}
			game, c := preparar(t)
			var primera, segunda uint32
			enTx(t, game, c.ID, func(tx *Tx) error {
				a, err := tx.AddShip(201211) // Javelin: grupo nuevo
				if err != nil {
					return err
				}
				b, err := tx.AddShip(201211)
				primera, segunda = a.GetId(), b.GetId()
				return err
			})
			for _, s := range barcos(t, game, c.ID) {
				switch s.ID {
				case primera:
					if s.IsLocked != on {
						t.Errorf("encendido %v: la primera de su grupo trabada %v", on, s.IsLocked)
					}
				case segunda:
					if s.IsLocked {
						t.Errorf("encendido %v: la segunda de su grupo quedó trabada", on)
					}
				}
			}
		}
	})
}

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

func TestCaract_Login_Diarias(t *testing.T) {
	ayer := fecha(2026, 11, 29, 12, 0)
	hoy := fecha(2026, 12, 1, 12, 0)
	preparar := func(t *testing.T) (*Game, db.Commander) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, ayer)
		// las diarias aceptadas ayer
		for _, id := range dailyTasks.ids {
			game.DB.DeleteCommanderTask(context.Background(), db.DeleteCommanderTaskParams{CommanderID: c.ID, TaskID: id})
		}
		if _, err := acceptTasks(context.Background(), game.DB.Queries, c.ID, dailyTasks.ids, uint32(ayer.Unix())); err != nil {
			t.Fatal(err)
		}
		return game, c
	}
	renovar := func(t *testing.T, game *Game, commanderID uint32, now time.Time) *dailyRenewal {
		t.Helper()
		r, err := renewDailiesForDay(context.Background(), game.DB.Queries, commanderID, now)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	t.Run("encendido", func(t *testing.T) {
		if !dailyTasks.on || !dailyTasks.dayReset || len(dailyTasks.ids) == 0 {
			t.Fatal("daily_tasks.json real: se esperaban las diarias con daily_reset")
		}
		game, c := preparar(t)
		r := renovar(t, game, c.ID, hoy)
		if r == nil || len(r.removed) != len(dailyTasks.ids) {
			t.Fatalf("renovación %+v, se esperaban %d", r, len(dailyTasks.ids))
		}
		for _, id := range dailyTasks.ids {
			if got := tareaAceptada(t, game, c.ID, id); got != uint32(hoy.Unix()) {
				t.Errorf("%d aceptada %d, se esperaba hoy", id, got)
			}
		}
		if r := renovar(t, game, c.ID, hoy.Add(time.Hour)); r != nil {
			t.Fatalf("el mismo día renovó %v", r.removed)
		}
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, "daily_tasks.json", conEnabled(t, "daily_tasks.json", false), loadDailyTasks); err != nil {
			t.Fatal(err)
		}
		// El reinicio de cada día es motor, no se apaga con el archivo
		game, c := preparar(t)
		if r := renovar(t, game, c.ID, hoy); r == nil || len(r.removed) != len(dailyTasks.ids) {
			t.Fatalf("apagado: renovación %+v, se esperaban las %d", r, len(dailyTasks.ids))
		}
	})
	t.Run("sin_daily_reset", func(t *testing.T) {
		if err := conConfig(t, "daily_tasks.json", texto(`{"enabled": true, "daily_reset": false}`), loadDailyTasks); err != nil {
			t.Fatal(err)
		}
		// Daily_reset ya no apaga el reinicio de cada día
		game, c := preparar(t)
		if r := renovar(t, game, c.ID, hoy); r == nil || len(r.removed) != len(dailyTasks.ids) {
			t.Fatalf("sin daily_reset: renovación %+v, se esperaban las %d", r, len(dailyTasks.ids))
		}
	})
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
