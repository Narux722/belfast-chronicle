//go:build !core

package game

// World Boss / META para un jugador (worldboss.go,
// worldbossbattle.go, battle.go y worldbossplus.go): invocaciones, petróleo,
// Sync Points, apoyo de bots, temporadas y Tactical Research META.

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

func apagarWorldBoss(t *testing.T) {
	t.Helper()
	if err := conConfig(t, worldBossPlusFile, conEnabled(t, worldBossPlusFile, false), loadWorldBossPlus); err != nil {
		t.Fatal(err)
	}
}

func TestCaract_WorldBoss_Ajustes(t *testing.T) {
	niveles := []uint32{1, 5, 10, 30, 50, 100}
	t.Run("config_real", func(t *testing.T) {
		if !worldBossInfiniteSummons() || !worldBossFreeOil() {
			t.Error("invocaciones infinitas y petróleo gratis apagados")
		}
		for _, lv := range niveles {
			base := worldBossKillPt(lv)
			want := max(uint32(math.Round(float64(base)*worldBossPlus.SyncPtMultiplier)), base)
			if got := worldBossSyncPt(lv); got != want {
				t.Errorf("nivel %d: %d Sync Points, se esperaban %d (base %d x%g)", lv, got, want, base, worldBossPlus.SyncPtMultiplier)
			}
		}
		if worldBossSupportCooldown() != worldBossPlus.SupportCooldownSeconds {
			t.Errorf("espera del apoyo %d", worldBossSupportCooldown())
		}
		if metaTacticsSwitchesPerDay() != worldBossPlus.MetaTactics.SwitchesPerDay {
			t.Errorf("cambios por día %d", metaTacticsSwitchesPerDay())
		}
		if got := metaBookExp(1000); got != uint32(math.Round(1000*worldBossPlus.MetaTactics.MetaBookExpMultiplier)) {
			t.Errorf("libro META de 1000: %d", got)
		}
		t.Logf("Sync Points x%g, apoyo cada %d s, %d cambios, libros x%g", worldBossPlus.SyncPtMultiplier, worldBossSupportCooldown(), metaTacticsSwitchesPerDay(), worldBossPlus.MetaTactics.MetaBookExpMultiplier)
	})
	t.Run("apagado", func(t *testing.T) {
		apagarWorldBoss(t)
		if worldBossInfiniteSummons() || worldBossFreeOil() {
			t.Error("encendidos")
		}
		for _, lv := range niveles {
			if worldBossSyncPt(lv) != worldBossKillPt(lv) {
				t.Errorf("nivel %d: Sync Points cambiados", lv)
			}
		}
		if worldBossSupportCooldown() != worldBossSupportTime || metaTacticsSwitchesPerDay() != metaSwitchesPerDay || metaBookExp(1000) != 1000 {
			t.Error("valores oficiales cambiados")
		}
	})
}

func TestCaract_WorldBoss_Temporada(t *testing.T) {
	t.Run("rotacion", func(t *testing.T) {
		r, ok := worldBossRotation()
		if !ok {
			t.Fatal("sin rotación con la config real")
		}
		periodo := int64(worldBossPlus.SeasonRotationDays * 86400)
		if r.period != periodo || len(r.order) == 0 {
			t.Fatalf("rotación %+v", r)
		}
		// cada período, el siguiente jefe; antes de epoch, el primero
		base := time.Unix(r.epoch, 0)
		for i := range 2 * len(r.order) {
			now := base.Add(time.Duration(int64(i)*periodo+3600) * time.Second)
			if got := r.at(now); got != r.order[i%len(r.order)] {
				t.Errorf("turno %d: %d, se esperaba %d", i, got, r.order[i%len(r.order)])
			}
			if got := worldBossSeasonResolved(now, 0); got != r.order[i%len(r.order)] {
				t.Errorf("turno %d resuelto: %d", i, got)
			}
		}
		if r.at(base.Add(-time.Hour)) != r.order[0] {
			t.Error("antes de epoch no es el primero")
		}
		// el turno de un jefe: empieza y termina en su período
		desde, hasta, ok := r.turn(r.order[1], base)
		if !ok || desde.Unix() != r.epoch+periodo || hasta.Unix() != r.epoch+2*periodo-1 {
			t.Errorf("turno del segundo: %v - %v", desde, hasta)
		}
		// con una temporada oficial abierta manda la oficial
		if got := worldBossSeasonResolved(base, 12345); got != 12345 {
			t.Errorf("con temporada oficial: %d", got)
		}
	})
	t.Run("override", func(t *testing.T) {
		var id uint32
		for k, c := range worldBossTemplates {
			if !c.State.Always && (id == 0 || k < id) {
				id = k
			}
		}
		if err := conConfig(t, worldBossPlusFile, conCampos(t, worldBossPlusFile, map[string]any{"season_boss_override": id}), loadWorldBossPlus); err != nil {
			t.Fatal(err)
		}
		if _, ok := worldBossRotation(); ok {
			t.Error("con override no hay rotación")
		}
		if got := worldBossSeasonResolved(time.Now(), 999); got != id {
			t.Errorf("override %d: %d", id, got)
		}
	})
	t.Run("apagado", func(t *testing.T) {
		apagarWorldBoss(t)
		if _, ok := worldBossRotation(); ok {
			t.Error("rotación con la función apagada")
		}
		for _, open := range []uint32{0, 7} {
			if got := worldBossSeasonResolved(time.Now(), open); got != open {
				t.Errorf("apagado: %d -> %d", open, got)
			}
		}
	})
}

// El apoyo de bots (CS_34509): entre min_bots y max_bots atacan, cada uno
// con un porcentaje de la vida máxima entre damage_percent_min y max; su
// daño queda en el ranking del jefe.
func TestCaract_WorldBoss_ApoyoBots(t *testing.T) {
	var plantilla uint32
	for id := range worldBossTemplates {
		if plantilla == 0 || id < plantilla {
			plantilla = id
		}
	}
	vida := worldBossLevel(plantilla, 1).HP
	if vida == 0 {
		t.Fatalf("jefe %d sin vida", plantilla)
	}
	apoyo := func(t *testing.T) (*worldBoss, []worldBossBotRank, *Game) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		boss := &worldBoss{db.WorldBoss{CommanderID: c.ID, BossTemplateID: plantilla, BossLv: 1, BossHp: vida}}
		ranks, err := applyWorldBossBotSupport(context.Background(), game.DB.Queries, boss)
		if err != nil {
			t.Fatal(err)
		}
		return boss, ranks, game
	}
	t.Run("encendido", func(t *testing.T) {
		cfg := worldBossPlus.BotSupport
		for range 5 { // al azar: varias veces
			boss, ranks, game := apoyo(t)
			if len(ranks) < cfg.MinBots || len(ranks) > cfg.MaxBots {
				t.Fatalf("%d bots, se esperaban %d a %d", len(ranks), cfg.MinBots, cfg.MaxBots)
			}
			total := uint32(0)
			for _, r := range ranks {
				min, max := uint32(uint64(vida)*uint64(cfg.DamagePercentMin)/100), uint32(uint64(vida)*uint64(cfg.DamagePercentMax)/100)
				if r.Damage > max || (r.Damage < min && boss.BossHp > 0) {
					t.Errorf("bot %d: daño %d fuera de %d-%d", r.ID, r.Damage, min, max)
				}
				total += r.Damage
			}
			if vida-boss.BossHp != total {
				t.Fatalf("vida %d -> %d, daño de los bots %d", vida, boss.BossHp, total)
			}
			guardados, err := loadWorldBossBotRanks(context.Background(), game.DB.Queries, boss.CommanderID)
			if err != nil || len(guardados) != len(ranks) {
				t.Fatalf("guardados %v %v", guardados, err)
			}
		}
	})
	t.Run("apagado", func(t *testing.T) {
		apagarWorldBoss(t)
		boss, ranks, _ := apoyo(t)
		if boss.BossHp != vida || len(ranks) != 0 {
			t.Fatalf("apagado: vida %d, %d bots", boss.BossHp, len(ranks))
		}
	})
	t.Run("formacion_de_bot", func(t *testing.T) {
		_, ranks, _ := apoyo(t)
		for _, r := range ranks {
			if len(worldBossBotFormation(r)) == 0 {
				t.Errorf("bot %d sin flota", r.ID)
			}
		}
	})
	if !slices.ContainsFunc(exerciseBotList, func(b *exerciseBot) bool { return b != nil }) {
		t.Log("sin bots de ejercicios: las flotas de apoyo salen de la lista de respaldo")
	}
}

// El recorrido por los handlers (CS_34501 info, CS_34521 invocar, CS_34509
// apoyo, CS_34505 ranking): las coordenadas siempre llenas, la invocación sin
// gastar, el apoyo con bots (SC_34508 con la vida nueva) y el ranking con
// sus daños. Apagado, lo oficial: sin coordenadas no hay invocación.
func TestCaract_WorldBoss_Handlers(t *testing.T) {
	llamar := func(t *testing.T, game *Game, cid uint32, h func(*connection.Client) error) []enviado {
		t.Helper()
		client := clienteFalso(cid)
		if err := h(client); err != nil {
			t.Fatal(err)
		}
		return enviados(t, client)
	}
	t.Run("encendido", func(t *testing.T) {
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		info := llamar(t, game, c.ID, func(cl *connection.Client) error { return game.handleWorldBoss(cl, &protobuf.CS_34501{}) })
		r := info[0].Msg.(*protobuf.SC_34502)
		if r.GetSummonPt() != worldBossCurrent.capacity || r.GetSummonPtDailyAcc() != 0 {
			t.Fatalf("coordenadas %d (acumuladas hoy %d), se esperaba el tope %d", r.GetSummonPt(), r.GetSummonPtDailyAcc(), worldBossCurrent.capacity)
		}
		jefe := currentWorldBoss(serverNow())
		if jefe == 0 {
			t.Fatal("sin jefe de temporada")
		}
		act := llamar(t, game, c.ID, func(cl *connection.Client) error {
			return game.handleActiveWorldBoss(cl, &protobuf.CS_34521{TemplateId: proto.Uint32(jefe)})
		})
		if res := act[len(act)-1].Msg.(*protobuf.SC_34522); res.GetResult() != 0 || res.GetBoss().GetFightCount() != 0 {
			t.Fatalf("invocar: %v", res)
		}
		vida := worldBossLevel(jefe, 1).HP
		sop := llamar(t, game, c.ID, func(cl *connection.Client) error {
			return game.handleWorldBossSupport(cl, &protobuf.CS_34509{Type: proto.Uint32(worldSupportWorld)})
		})
		ids := []int{}
		for _, e := range sop {
			ids = append(ids, e.ID)
		}
		if !slices.Equal(ids[len(ids)-3:], []int{34510, 34507, 34508}) {
			t.Fatalf("apoyo mandó %v", ids)
		}
		hp := sop[len(sop)-1].Msg.(*protobuf.SC_34508).GetHp()
		if hp >= vida {
			t.Fatalf("vida %d -> %d", vida, hp)
		}
		if rc := sop[len(sop)-2].Msg.(*protobuf.SC_34507).GetBossInfo().GetRankCount(); rc < 1+uint32(worldBossPlus.BotSupport.MinBots) {
			t.Fatalf("rank_count %d", rc)
		}
		rank := llamar(t, game, c.ID, func(cl *connection.Client) error {
			return game.handleWorldBossRank(cl, &protobuf.CS_34505{BossId: proto.Uint32(c.ID)})
		})[0].Msg.(*protobuf.SC_34506).GetRankList()
		total := uint32(0)
		for i, e := range rank {
			if e.GetId() != c.ID {
				total += e.GetDamage()
			}
			if i > 0 && rank[i-1].GetDamage() < e.GetDamage() {
				t.Error("ranking no ordenado por daño")
			}
		}
		if len(rank) < 1+worldBossPlus.BotSupport.MinBots || total != vida-hp {
			t.Fatalf("ranking %d filas, daño de bots %d, vida perdida %d", len(rank), total, vida-hp)
		}
	})
	t.Run("apagado", func(t *testing.T) {
		apagarWorldBoss(t)
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		info := llamar(t, game, c.ID, func(cl *connection.Client) error { return game.handleWorldBoss(cl, &protobuf.CS_34501{}) })
		if r := info[0].Msg.(*protobuf.SC_34502); r.GetSummonPt() != 0 {
			t.Fatalf("coordenadas %d sin la función", r.GetSummonPt())
		}
		act := llamar(t, game, c.ID, func(cl *connection.Client) error {
			return game.handleActiveWorldBoss(cl, &protobuf.CS_34521{TemplateId: proto.Uint32(currentWorldBoss(serverNow()))})
		})
		if res := act[len(act)-1].Msg.(*protobuf.SC_34522); res.GetResult() == 0 {
			t.Fatal("invocó sin coordenadas")
		}
	})
}
