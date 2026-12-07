//go:build !core

package game

// Carga de los JSON de la capa:
// cada función en sus cuatro estados.
//
//   - encendido: el JSON real con "enabled": true;
//   - apagado: el JSON real con "enabled": false;
//   - ausente: sin el archivo;
//   - roto: un JSON con un error de sintaxis.
//
// Apagado, ausente y roto dejan la función apagada; roto, además, con su
// error (devuelto por el cargador, que loadGameData registra como
// "LocalConfig", o registrado por el propio cargador).

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ggmolly/belfast/internal/logger"
)

// conEnabled es el JSON real de server\<nombre> con "enabled" cambiado (los
// números quedan como están: json.Number).
func conEnabled(t *testing.T, nombre string, on bool) *string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", nombre))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("%s: %v", nombre, err)
	}
	m["enabled"] = on
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return texto(string(out))
}

var jsonRoto = texto(`{"enabled": tru`)

// avisoDesde dice si se registró un aviso (WARN) de scope después de seq.
func avisoDesde(seq uint64, scope string) bool {
	for _, e := range logger.Recent(seq) {
		if e.Level == logger.LOG_LEVEL_WARN && (scope == "" || e.Scope == scope) {
			return true
		}
	}
	return false
}

// ultimoLog es el número del último evento registrado.
func ultimoLog() uint64 {
	var seq uint64
	for _, e := range logger.Recent(0) {
		seq = e.Seq
	}
	return seq
}

// cargadores son las funciones de la capa que se leen con un cargador
// (loadGameData y loadConfigTables), con lo que dice si están encendidas y
// si, rotas, el cargador devuelve el error (true) o lo registra él mismo
// y devuelve nil (false).
var cargadores = []struct {
	archivo   string
	cargar    func() error
	encendido func() bool
	devuelve  bool
}{
	{"fast_timers.json", loadFastTimers, func() bool { return len(fastTimers.rules) > 0 }, true},
	{"infinite_resources.json", loadInfiniteResources, func() bool { return infiniteResources.Enabled }, true},
	{"free_packs.json", loadFreePacks, func() bool { return freePacksOn }, true},
	{"auto_lock.json", loadAutoLock, func() bool { return autoLockOn }, true},
	{"blueprint_tasks.json", loadBlueprintTasks, func() bool { return blueprintEasy.on }, true},
	{"shop_refresh.json", loadShopRefresh, func() bool { return shopRefreshPeriods != nil }, true},
	// Daily_tasks.json solo enciende la capa (renew_when_all_claimed);
	// el reinicio de cada día y las diarias de evento son motor
	{"daily_tasks.json", loadDailyTasks, func() bool { return dailyTasks.localOn }, false},
	{"street_shop.json", loadStreetShop, func() bool { return streetPlus.on }, false},
	{"guild_shop.json", loadGuildShopPlus, func() bool { return guildShopPlus.on }, false},
	{"guild_bots.json", loadGuildBots, func() bool { return guildBotsConf != nil }, false},
	{"exercise_bots.json", loadExerciseBots, func() bool { return len(exerciseBots) > 0 }, true},
	{"ship_enhance.json", loadShipEnhance, func() bool { return shipEnhance.enabled }, true},
	{"skip_chapter_stories.json", loadSkipChapterStories, func() bool { return len(skipChapterStoryIDs) > 0 }, true},
	{worldBossPlusFile, loadWorldBossPlus, func() bool { return worldBossPlus.Enabled }, false},
	{researchRedesignFile, loadResearchPlus, func() bool { return researchRedesign.Enabled }, false},
	{handbookRedesignFile, loadHandbookPlus, func() bool { return handbookRedesign.Enabled }, false},
	{dailyRaidsPlusFile, loadDailyRaidsPlus, func() bool { return dailyRaidsPlus.Enabled }, false},
}

func TestCaract_Config_Cargadores(t *testing.T) {
	for _, c := range cargadores {
		t.Run(c.archivo, func(t *testing.T) {
			// con el archivo real, lo que diga su "enabled"
			var real struct {
				Enabled *bool `json:"enabled"`
			}
			raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", c.archivo))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &real); err != nil {
				t.Fatal(err)
			}
			if want := real.Enabled != nil && *real.Enabled; c.encendido() != want {
				t.Errorf("con el archivo real: encendido %v, su enabled dice %v", c.encendido(), want)
			}
			casos := []struct {
				nombre    string
				contenido *string
				on        bool
			}{
				{"encendido", conEnabled(t, c.archivo, true), true},
				{"apagado", conEnabled(t, c.archivo, false), false},
				{"ausente", ausente, false},
				{"roto", jsonRoto, false},
			}
			for _, caso := range casos {
				t.Run(caso.nombre, func(t *testing.T) {
					seq := ultimoLog()
					err := conConfig(t, c.archivo, caso.contenido, c.cargar)
					if got := c.encendido(); got != caso.on {
						t.Errorf("encendido %v, se esperaba %v", got, caso.on)
					}
					switch {
					case caso.nombre == "roto" && c.devuelve && err == nil:
						t.Error("roto: el cargador no devolvió el error")
					case caso.nombre == "roto" && !c.devuelve && (err != nil || !avisoDesde(seq, "")):
						t.Errorf("roto: se esperaba nil y un aviso en el log (err %v)", err)
					case caso.nombre != "roto" && err != nil:
						t.Errorf("error %v", err)
					}
				})
			}
		})
	}
}

