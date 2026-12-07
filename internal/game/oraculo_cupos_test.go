package game

// Cupos diarios del mapa.

import (
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_Mapas_CuposDelDia: el motor aplica los
// cupos del cliente (model/proxy/dailylevelproxy.lua GetRestEliteCount:
// gameset elite_quota − victorias del día en mapas difíciles;
// model/vo/chapter.lua enoughTimes2Start: victorias del día < count) y los
// manda en SC_13201 al entrar (elite_expedition_count, chapter_count_list).
func TestOraculo_Mapas_CuposDelDia(t *testing.T) {
	oficial(t)
	cuposDelDia(t, nil)
}

// cuposDelDia comprueba los cupos con un comandante nuevo; después (si no es
// nil) sigue desde ese estado: rechazo de la salida al capítulo difícil y
// SC_13201 al entrar.
func cuposDelDia(t *testing.T, despues func(rechazoDificil func() string, alEntrar func() *protobuf.SC_13201)) {
	t.Helper()
	if eliteQuota() != 3 {
		t.Fatalf("gameset elite_quota = %d, el cliente 9.3.397 tiene 3", eliteQuota())
	}
	rules := chapterQuotaRules()
	ids := make([]uint32, 0, len(rules))
	for id := range rules {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var dificil, sp uint32
	for _, id := range ids {
		if chapterTemplates[id] == nil {
			continue
		}
		if rules[id].elite && rules[id].count == 0 && dificil == 0 {
			dificil = id
		}
		if !rules[id].elite && rules[id].count == 1 && sp == 0 {
			sp = id
		}
	}
	if dificil == 0 || sp == 0 {
		t.Fatalf("sin capítulo difícil (%d) o con count 1 (%d)", dificil, sp)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := t.Context()
	victorias := func(capitulo, hoy uint32) {
		p := db.ChapterProgress{CommanderID: c.ID, ChapterID: capitulo, TodayDefeatCount: hoy, DefeatCount: hoy}
		if err := game.DB.SaveChapterProgress(ctx, db.SaveChapterProgressParams(p)); err != nil {
			t.Fatal(err)
		}
	}
	rechazo := func(capitulo uint32) string {
		r, err := sortieQuotaRefusal(ctx, game.DB.Queries, c.ID, chapterTemplates[capitulo])
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	victorias(dificil, 2)
	victorias(sp, 0)
	if r := rechazo(dificil); r != "" {
		t.Errorf("difícil con 2 victorias hoy: rechazada (%s); queda 1", r)
	}
	if r := rechazo(sp); r != "" {
		t.Errorf("SP sin victorias hoy: rechazada (%s)", r)
	}
	victorias(dificil, 3)
	victorias(sp, 1)
	if r := rechazo(dificil); r == "" {
		t.Error("difícil con 3 victorias hoy: el cliente no sale (common_elite_no_quota)")
	}
	if r := rechazo(sp); r == "" {
		t.Error("SP con 1 victoria hoy: el cliente no sale (enoughTimes2Start)")
	}
	msg := &protobuf.SC_13201{}
	if err := fillDailyQuotas(ctx, game.DB.Queries, c.ID, msg, true); err != nil {
		t.Fatal(err)
	}
	if msg.GetEliteExpeditionCount() != 3 || len(msg.GetChapterCountList()) != 1 || msg.GetChapterCountList()[0].GetId() != sp || msg.GetChapterCountList()[0].GetCount() != 1 {
		t.Errorf("SC_13201 al entrar: elite %d, capítulos %v; se esperaba 3 y [%d: 1]", msg.GetEliteExpeditionCount(), msg.GetChapterCountList(), sp)
	}
	otro := &protobuf.SC_13201{}
	if err := fillDailyQuotas(ctx, game.DB.Queries, c.ID, otro, false); err != nil {
		t.Fatal(err)
	}
	if len(otro.GetChapterCountList()) != 0 || otro.GetEliteExpeditionCount() != 3 {
		t.Errorf("SC_13201 después de entrar: el juego agrega chapter_count_list a la suya; se mandó %v", otro.GetChapterCountList())
	}
	if despues != nil {
		despues(func() string { return rechazo(dificil) }, func() *protobuf.SC_13201 {
			msg := &protobuf.SC_13201{}
			if err := fillDailyQuotas(ctx, game.DB.Queries, c.ID, msg, true); err != nil {
				t.Fatal(err)
			}
			return msg
		})
	}
}
