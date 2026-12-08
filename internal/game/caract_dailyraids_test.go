//go:build !core

package game

// Conteo de Daily Raids que ve el juego (dailylevels.go y
// local_dailyraids.go): SC_13201.count_list con client_limit 0 (juego
// oficial) y 10 (juego modificado para mostrar 10), y con la función apagada.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// conCampos es el JSON real de server\<nombre> con estos campos cambiados.
func conCampos(t *testing.T, nombre string, cambios map[string]any) *string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", nombre))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	for k, v := range cambios {
		m[k] = v
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return texto(string(out))
}

// raidDiaria es una Daily Raid diaria con límite (la de menor id).
func raidDiaria(t *testing.T) *dailyLevel {
	t.Helper()
	var ids []uint32
	for id, level := range dailyLevels {
		if level.limit > 0 && level.limitType == dailyResetDay {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("ninguna Daily Raid diaria con límite")
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return dailyLevels[ids[0]]
}

func TestCaract_DailyRaids_Conteo(t *testing.T) {
	level := raidDiaria(t)
	now := diaTienda
	estado := func(t *testing.T, usados uint32) map[uint32]uint32 {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, now)
		if usados > 0 {
			if err := game.DB.SaveDailyLevelCount(context.Background(), db.SaveDailyLevelCountParams{CommanderID: c.ID, DailyID: level.id, Count: usados, Period: level.periodStart(now)}); err != nil {
				t.Fatal(err)
			}
		}
		msg, err := dailyLevelState(context.Background(), game.DB.Queries, c.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		m := map[uint32]uint32{}
		for _, e := range msg.GetCountList() {
			m[e.GetId()] = e.GetCount()
		}
		return m
	}
	t.Logf("raid %d: límite de la tabla %d", level.id, level.limit)
	t.Run("client_limit_10", func(t *testing.T) {
		if err := conConfig(t, dailyRaidsPlusFile, conCampos(t, dailyRaidsPlusFile, map[string]any{"enabled": true, "attempts_per_day": 10, "client_limit": 10}), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if dailyRaidLimit(level) != 10 || dailyRaidClientLimit(level) != 10 {
			t.Fatalf("límites %d / %d", dailyRaidLimit(level), dailyRaidClientLimit(level))
		}
		for _, usados := range []uint32{0, 3, 7, 10} {
			if got := estado(t, usados)[level.id]; got != usados {
				t.Errorf("usados %d: el juego ve %d, se esperaba el real", usados, got)
			}
		}
	})
	t.Run("client_limit_0", func(t *testing.T) {
		if err := conConfig(t, dailyRaidsPlusFile, conCampos(t, dailyRaidsPlusFile, map[string]any{"enabled": true, "attempts_per_day": 10, "client_limit": 0}), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if dailyRaidClientLimit(level) != level.limit {
			t.Fatalf("límite que ve el juego %d, la tabla dice %d", dailyRaidClientLimit(level), level.limit)
		}
		// el juego oficial ve 0 usados mientras queden al menos tantos como su límite
		for usados := uint32(0); usados <= 10; usados++ {
			quedan := 10 - usados
			want := level.limit - min(quedan, level.limit)
			if got := estado(t, usados)[level.id]; got != want {
				t.Errorf("usados %d: el juego ve %d, se esperaba %d", usados, got, want)
			}
		}
	})
	t.Run("todas_las_raids_listadas", func(t *testing.T) {
		m := estado(t, 0)
		for id, l := range dailyLevels {
			if _, ok := m[id]; ok != (l.limit > 0) {
				t.Errorf("raid %d (límite %d) listada %v", id, l.limit, ok)
			}
		}
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, dailyRaidsPlusFile, conEnabled(t, dailyRaidsPlusFile, false), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if dailyRaidLimit(level) != level.limit {
			t.Fatalf("límite %d, la tabla dice %d", dailyRaidLimit(level), level.limit)
		}
		if m := estado(t, 0); len(m) != 0 {
			t.Fatalf("sin intentos el motor no lista nada, listó %v", m)
		}
		if m := estado(t, 2); len(m) != 1 || m[level.id] != 2 {
			t.Fatalf("con 2 usados: %v", m)
		}
	})
}

// Con all_daily_reset las semanales cuentan por día; con all_days_open todas
// abren todos los días.
func TestCaract_DailyRaids_PeriodoYDias(t *testing.T) {
	// siempre las mismas (las de menor id): dailyLevels es un mapa; la
	// cerrada, una que abre algunos días de la semana
	var ids []uint32
	for id := range dailyLevels {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var semanal, cerrada *dailyLevel
	for _, id := range ids {
		l := dailyLevels[id]
		if l.limit > 0 && l.limitType == dailyResetWeek && semanal == nil {
			semanal = l
		}
		if l.limit > 0 && len(l.weekdays) > 0 && len(l.weekdays) < 7 && cerrada == nil {
			cerrada = l
		}
	}
	lunes := fecha(2026, 11, 30, 12, 0)
	t.Run("encendido", func(t *testing.T) {
		if err := conConfig(t, dailyRaidsPlusFile, conCampos(t, dailyRaidsPlusFile, map[string]any{"enabled": true, "all_daily_reset": true, "all_days_open": true}), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if semanal != nil && semanal.periodStart(lunes.AddDate(0, 0, 2)) != startOfDay(lunes.AddDate(0, 0, 2)).Unix() {
			t.Error("semanal: el período no es el día")
		}
		if cerrada != nil {
			for d := 0; d < 7; d++ {
				if !cerrada.open(lunes.AddDate(0, 0, d)) {
					t.Errorf("raid %d cerrada el día %d", cerrada.id, d)
				}
			}
		}
	})
	t.Run("apagado", func(t *testing.T) {
		if err := conConfig(t, dailyRaidsPlusFile, conEnabled(t, dailyRaidsPlusFile, false), loadDailyRaidsPlus); err != nil {
			t.Fatal(err)
		}
		if semanal != nil && semanal.periodStart(lunes.AddDate(0, 0, 2)) != periodStart(lunes.AddDate(0, 0, 2), week).Unix() {
			t.Error("semanal: el período no es la semana")
		}
		if cerrada != nil {
			// sus días de la semana, dentro de su ventana de fechas si tiene
			for d := 0; d < 7; d++ {
				dia := lunes.AddDate(0, 0, d)
				want := slices.Contains(cerrada.weekdays, serverWeekday(dia)) && (cerrada.period == nil || cerrada.period.Open(dia))
				if got := cerrada.open(dia); got != want {
					t.Errorf("raid %d el %v: abierta %v, se esperaba %v (días %v)", cerrada.id, dia.Weekday(), got, want, cerrada.weekdays)
				}
			}
		}
	})
	if semanal == nil || cerrada == nil {
		t.Logf("sin raid semanal (%v) o con días (%v) en la tabla", semanal != nil, cerrada != nil)
	}
}
