//go:build !core

package game

// Los archivos mixtos:
// lo que queda en el motor y lo que va a la capa, encendido y
// apagado. Están partidos, y "enabled" ya no apaga la parte del motor.

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// --- chapterstars.go: estrellas de tipo 3 a 6 (motor) y all_stars_on_win (capa)

func TestCaract_Mixtos_Estrellas(t *testing.T) {
	// un capítulo con una estrella de tipo 1 o 2 (las cuenta el juego)
	var id uint32
	var reglas [3][2]uint32
	var ids []uint32
	for k := range chapterStarRules() {
		ids = append(ids, k)
	}
	slices.Sort(ids)
	for _, k := range ids {
		r := chapterStarRules()[k]
		if chapterTemplates[k] == nil {
			continue
		}
		for _, regla := range r {
			if regla[0] == 1 || regla[0] == 2 {
				id, reglas = k, r
			}
		}
		if id != 0 {
			break
		}
	}
	if id == 0 {
		t.Fatal("ningún capítulo con una estrella de tipo 1 o 2")
	}
	t.Logf("capítulo %d: estrellas %v", id, reglas)
	estrellas := func(t *testing.T) [3]uint32 {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		// sin enemigos en el mapa, una nave, sin flota (tipo 5 cumplido)
		session := &chapterSession{template: chapterTemplates[id], info: &protobuf.CURRENTCHAPTERINFO{InitShipCount: proto.Uint32(1)}}
		progress := &db.ChapterProgress{CommanderID: c.ID, ChapterID: id}
		if _, err := recordChapterStars(context.Background(), game.DB.Queries, c.ID, session, progress); err != nil {
			t.Fatal(err)
		}
		return [3]uint32{progress.KillBossCount, progress.KillEnemyCount, progress.TakeBoxCount}
	}
	t.Run("all_stars_on_win", func(t *testing.T) {
		conValor(t, &allStarsOnWin, true)
		got := estrellas(t)
		for i, regla := range reglas {
			if regla[0] != 0 && got[i] != starNeed(regla[0], regla[1]) {
				t.Errorf("estrella %d (tipo %d): %d, se esperaba %d", i+1, regla[0], got[i], starNeed(regla[0], regla[1]))
			}
		}
	})
	t.Run("sin_all_stars", func(t *testing.T) {
		conValor(t, &allStarsOnWin, false)
		got := estrellas(t)
		for i, regla := range reglas {
			want := uint32(0)
			if regla[0] >= starAllEnemies && regla[0] <= starFullCombo && (regla[0] != starMaxShips || regla[1] >= 1) {
				want = starNeed(regla[0], regla[1])
			}
			if got[i] != want {
				t.Errorf("estrella %d (tipo %d): %d, se esperaba %d", i+1, regla[0], got[i], want)
			}
		}
	})
}

// --- questprogress.go: contadores en vivo y progreso calculado (motor),
// manual_autocomplete (capa)

func TestCaract_Mixtos_Misiones(t *testing.T) {
	var manual []uint32
	for id, c := range taskConfigs {
		if c.Type == taskTypeManual && manualUncounted[c.SubType] {
			manual = append(manual, id)
		}
	}
	if len(manual) == 0 {
		// el motor cuenta los 45 pasos (manualsteps.go); la
		// capa no da ninguno por hecho
		for id, c := range taskConfigs {
			if c.Type == taskTypeManual && localManualDone(c) {
				t.Errorf("la capa da por hecho el paso %d (sub_type %d)", id, c.SubType)
			}
		}
		return
	}
	slices.Sort(manual)
	paso := taskConfigs[manual[0]]
	progreso := func(t *testing.T) (uint32, bool) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		p, ok, err := newQuestState(context.Background(), game.DB.Queries, c.ID).progress(paso)
		if err != nil {
			t.Fatal(err)
		}
		return p, ok
	}
	t.Run("config_real", func(t *testing.T) {
		s := questSettings()
		if !s.liveCounters || !s.derived || !s.manualAuto {
			t.Fatalf("quests.json real: %+v", s)
		}
		if p, ok := progreso(t); !ok || p != paso.TargetNum {
			t.Errorf("paso %d del Manual: %d %v, se esperaba hecho (%d)", manual[0], p, ok, paso.TargetNum)
		}
		if len(questEvents(TaskEvent{SubType: 1, Count: 1})) != 1 {
			t.Error("contadores en vivo apagados")
		}
	})
	t.Run("sin_manual_autocomplete", func(t *testing.T) {
		conValor(t, &questSettings, questsConfig{liveCounters: true, derived: true})
		if p, ok := progreso(t); ok && p == paso.TargetNum {
			t.Errorf("paso %d del Manual hecho sin manual_autocomplete", manual[0])
		}
	})
	t.Run("apagado", func(t *testing.T) {
		conValor(t, &questSettings, questsConfig{})
		if _, ok := progreso(t); ok {
			t.Error("progreso calculado con la función apagada")
		}
		// Los contadores en vivo son motor, no se apagan con quests.json
		if len(questEvents(TaskEvent{SubType: 1, Count: 1})) != 1 {
			t.Error("los contadores en vivo se apagaron con la función")
		}
	})
}

// --- dailyreset.go: reinicio diario (motor) y renew_when_all_claimed
// (capa)

func TestCaract_Mixtos_DiariasAlCobrarTodas(t *testing.T) {
	preparar := func(t *testing.T, todas bool) (*Game, db.Commander) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		ctx := context.Background()
		for _, id := range dailyTasks.ids {
			game.DB.DeleteCommanderTask(ctx, db.DeleteCommanderTaskParams{CommanderID: c.ID, TaskID: id})
		}
		if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, dailyTasks.ids, uint32(diaTienda.Unix())); err != nil {
			t.Fatal(err)
		}
		for i, id := range dailyTasks.ids {
			if !todas && i == 0 {
				continue
			}
			if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(diaTienda.Unix()), CommanderID: c.ID, TaskID: id}); err != nil {
				t.Fatal(err)
			}
		}
		return game, c
	}
	renovar := func(t *testing.T, game *Game, c db.Commander) []int {
		t.Helper()
		client := clienteFalso(c.ID)
		if err := game.renewDailiesAfterClaim(client); err != nil {
			t.Fatal(err)
		}
		return idsEnviados(t, client)
	}
	t.Run("config_real_apagado", func(t *testing.T) {
		if dailyTasks.whenAllClaimed {
			t.Skip("renew_when_all_claimed encendido en la config real")
		}
		game, c := preparar(t, true)
		if ids := renovar(t, game, c); len(ids) != 0 {
			t.Fatalf("mandó %v", ids)
		}
	})
	t.Run("encendido", func(t *testing.T) {
		if err := conConfig(t, "daily_tasks.json", conCampos(t, "daily_tasks.json", map[string]any{"enabled": true, "renew_when_all_claimed": true}), loadDailyTasks); err != nil {
			t.Fatal(err)
		}
		game, c := preparar(t, true)
		ids := renovar(t, game, c)
		if len(ids) != 2 || ids[0] != 20004 || ids[1] != 20003 {
			t.Fatalf("mandó %v, se esperaban SC_20004 y SC_20003", ids)
		}
		for _, id := range dailyTasks.ids {
			task, err := game.DB.GetTask(context.Background(), db.GetTaskParams{CommanderID: c.ID, TaskID: id})
			if err != nil || task.SubmitTime != 0 {
				t.Errorf("%d no se renovó: %+v %v", id, task, err)
			}
		}
		// con una sin cobrar, nada
		game, c = preparar(t, false)
		if ids := renovar(t, game, c); len(ids) != 0 {
			t.Fatalf("con una sin cobrar mandó %v", ids)
		}
	})
}

// --- eventpt.go: PT de los mapas (fórmula) y
// multiplier / table_multiplier (capa)

func TestCaract_Mixtos_PTPorMapa(t *testing.T) {
	// con la rotación de Light-Chasing Sea of Stars (mapas 5301) activa desde
	// antes del día de la prueba, cualquiera sea su número
	if !conRotacionDe(t, 5301, "2026-11-29") {
		return
	}
	now := diaTienda
	var ids []uint32
	for id := range chapterTemplates {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var plantilla *chapterTemplate
	var recurso, tier uint32
	for _, id := range ids {
		if r, n := chapterPT(chapterTemplates[id], now); r != 0 {
			plantilla, recurso, tier = chapterTemplates[id], r, n
			break
		}
	}
	if plantilla == nil {
		t.Fatal("ningún mapa de evento abierto con PT el " + now.Format("2006-01-02"))
	}
	t.Logf("capítulo %d: PT %d, posición %d", plantilla.id, recurso, tier)
	real := eventPTSettings()
	cantidad := func(drops []*protobuf.DROPINFO) uint32 {
		for _, d := range drops {
			if d.GetType() == dropTypeResource && d.GetId() == recurso {
				return d.GetNumber()
			}
		}
		return 0
	}
	t.Run("formula_actual", func(t *testing.T) {
		// la fórmula es de la capa (event_pt.json, una opción): el motor paga
		// la tabla del cliente por expedición (ver
		// TestMotor_Eventos_PTSinCliente, TestOraculo_Eventos_BonoDelDia)
		if !real.on {
			t.Fatal("event_pt.json real apagado")
		}
		comun := uint32(real.base * float64(tier) * real.multiplier)
		jefe := uint32(real.base * float64(tier) * real.multiplier * real.bossMultiplier)
		if got := cantidad(eventPTBattleDrops(plantilla, 0, false, now)); got != comun {
			t.Errorf("común: %d, se esperaba %d", got, comun)
		}
		if got := cantidad(eventPTBattleDrops(plantilla, 0, true, now)); got != jefe {
			t.Errorf("jefe: %d, se esperaba %d", got, jefe)
		}
	})
	t.Run("sin_multiplier", func(t *testing.T) {
		c := real
		c.multiplier = 1
		conValor(t, &eventPTSettings, c)
		if got, want := cantidad(eventPTBattleDrops(plantilla, 0, false, now)), uint32(real.base*float64(tier)); got != want {
			t.Errorf("x1: %d, se esperaba %d", got, want)
		}
	})
	t.Run("tabla_oficial_por_expedicion", func(t *testing.T) {
		// una expedición con premios oficiales por enemigo de una actividad abierta
		var exps []uint32
		for e := range eventPTTables() {
			exps = append(exps, e)
		}
		slices.Sort(exps)
		for _, e := range exps {
			drops := eventPTTableDrops(e, real.tableMultiplier, now)
			if len(drops) == 0 {
				continue
			}
			uno := eventPTTableDrops(e, 1, now)
			for i, d := range drops {
				if want := uint32(float64(uno[i].GetNumber())*real.tableMultiplier + 0.5); d.GetNumber() != want {
					t.Errorf("expedición %d: %d, se esperaba %d", e, d.GetNumber(), want)
				}
			}
			t.Logf("expedición %d: %d premios oficiales x%g", e, len(drops), real.tableMultiplier)
			return
		}
		t.Log("ninguna expedición con premios oficiales abiertos hoy")
	})
	t.Run("apagado", func(t *testing.T) {
		c := real
		c.on = false
		conValor(t, &eventPTSettings, c)
		if drops := eventPTBattleDrops(plantilla, 0, true, now); drops != nil {
			t.Fatalf("apagado: %v", drops)
		}
	})
}

// --- guildbossplus.go: aviso al juego (motor) e intentos y uniones (capa)

func TestCaract_Mixtos_JefeGremio(t *testing.T) {
	t.Run("config_real", func(t *testing.T) {
		s := guildBossSettings()
		if s.attempts == 0 {
			t.Fatal("guild_boss.json real sin daily_attempts")
		}
		if guildBossDailyLimit() != max(s.attempts, guildBossDailyCount) {
			t.Errorf("límite diario %d", guildBossDailyLimit())
		}
		if !s.unlimitedJoins && s.monthlyJoins > 0 && guildJoinsCap() != s.monthlyJoins {
			t.Errorf("uniones al mes %d", guildJoinsCap())
		}
		if s.clientLimit && (guildClientJoinsCap() != s.monthlyJoins || guildBossReportedCount(2) != 2) {
			t.Errorf("con client_limit: tope %d, conteo %d", guildClientJoinsCap(), guildBossReportedCount(2))
		}
		t.Logf("%d intentos, %d uniones al mes, client_limit %v", s.attempts, guildJoinsCap(), s.clientLimit)
	})
	t.Run("sin_client_limit", func(t *testing.T) {
		conValor(t, &guildBossSettings, guildBossConfig{attempts: 10, monthlyJoins: 15})
		if guildClientJoinsCap() != 0 {
			t.Error("el juego no tiene que saber el tope")
		}
		if guildBossReportedCount(2) != 0 || guildBossReportedCount(guildBossDailyLimit()) != guildBossDailyLimit() {
			t.Errorf("conteo: %d con 2, %d al límite", guildBossReportedCount(2), guildBossReportedCount(guildBossDailyLimit()))
		}
	})
	t.Run("uniones_ilimitadas", func(t *testing.T) {
		conValor(t, &guildBossSettings, guildBossConfig{attempts: 10, unlimitedJoins: true, clientLimit: true})
		if guildJoinsCap() != math.MaxUint32 || guildReportedJoins(5) != 0 || guildClientJoinsCap() != 0 {
			t.Errorf("tope %d, informadas %d, tope del juego %d", guildJoinsCap(), guildReportedJoins(5), guildClientJoinsCap())
		}
	})
	t.Run("apagado", func(t *testing.T) {
		conValor(t, &guildBossSettings, guildBossConfig{})
		if guildBossDailyLimit() != guildBossDailyCount || guildJoinsCap() != guildJoinsPerMonth || guildClientJoinsCap() != 0 {
			t.Errorf("límite %d, uniones %d, tope del juego %d", guildBossDailyLimit(), guildJoinsCap(), guildClientJoinsCap())
		}
		for _, n := range []uint32{0, 1, 5} {
			if guildBossReportedCount(n) != n || guildReportedJoins(n) != n {
				t.Errorf("conteos cambiados con %d", n)
			}
		}
	})
}

// --- npctrust.go: PT de las páginas de confianza por jefes

func TestCaract_Mixtos_ConfianzaNPC(t *testing.T) {
	now := diaTienda
	real := npcTrustSettings()
	var ids []uint32
	for id := range chapterTemplates {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var plantilla *chapterTemplate
	var drops []*protobuf.DROPINFO
	for _, id := range ids {
		if d := npcTrustDropsFor(real, chapterTemplates[id], 0, true, nil, nil, now); len(d) > 0 {
			plantilla, drops = chapterTemplates[id], d
			break
		}
	}
	t.Run("config_real", func(t *testing.T) {
		if plantilla == nil {
			t.Skip("ninguna página de confianza abierta el " + now.Format("2006-01-02"))
		}
		t.Logf("capítulo %d: %v", plantilla.id, drops)
		if npcTrustDropsFor(real, plantilla, 0, false, nil, nil, now) != nil {
			t.Error("sin jefe paga")
		}
		// con la nave del grupo a flote, el doble
		for _, page := range real.Pages {
			if !page.DoubleIfAfloat || page.ShipGroup == 0 {
				continue
			}
			// solo una página abierta paga (la prueba no depende de la rotación activa)
			if _, abierta := openActivity(page.Activity, now); !abierta {
				continue
			}
			ship := db.Ship{ID: 1, TemplateID: page.ShipGroup*10 + 1}
			stats := []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(1), HpRest: proto.Uint32(100)}}
			doble := npcTrustDropsFor(real, plantilla, 0, true, stats, map[uint32]db.Ship{1: ship}, now)
			total := func(ds []*protobuf.DROPINFO) uint32 {
				n := uint32(0)
				for _, d := range ds {
					n += d.GetNumber()
				}
				return n
			}
			if total(doble) <= total(drops) {
				t.Errorf("con la nave %d a flote: %v, sin ella %v", page.ShipGroup, doble, drops)
			}
			break
		}
	})
	t.Run("apagado", func(t *testing.T) {
		for _, id := range ids {
			if d := npcTrustDropsFor(npcTrustFile{}, chapterTemplates[id], 0, true, nil, nil, now); d != nil {
				t.Fatalf("apagado: capítulo %d paga %v", id, d)
			}
		}
	})
}

// --- gamedata\overrides.go: el overlay 9.3.397 (motor) con y sin las reglas
// de table_overrides.json (capa)

func overlayFilas(t *testing.T, tabla string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", "overlay", tabla+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if rows, ok := m["rows"]; ok {
		m = nil
		if err := json.Unmarshal(rows, &m); err != nil {
			t.Fatal(err)
		}
	}
	for k := range m {
		if len(k) > 0 && k[0] == '_' {
			delete(m, k)
		}
	}
	return m
}

func TestCaract_Mixtos_Overlay(t *testing.T) {
	comprobar := func(t *testing.T) {
		t.Helper()
		filas := overlayFilas(t, "ship_data_template")
		if len(filas) == 0 {
			t.Fatal("overlay de ship_data_template vacío")
		}
		motor := tablaMotor(t, "ship_data_template")
		keys := make([]string, 0, len(filas))
		for k := range filas {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			var v any
			if err := json.Unmarshal(filas[k], &v); err != nil {
				t.Fatal(err)
			}
			if !igualNormal(motor[k], normalizar(v)) {
				t.Errorf("fila %s del overlay distinta en el motor", k)
			}
		}
		t.Logf("%d filas del overlay en ship_data_template", len(keys))
	}
	t.Run("con_reglas", comprobar)
	t.Run("sin_reglas", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"table_overrides.json": ausente}) {
			return
		}
		comprobar(t)
	})
}
