//go:build !core

package game

// World Boss / META for a single player (worldboss.go, worldbossbattle.go,
// battle.go and worldbossplus.go): summons, oil, Sync Points, bot support,
// seasons and Tactical Research META.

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

func turnOffWorldBoss(t *testing.T) {
	t.Helper()
	if err := withConfig(t, worldBossPlusFile, withEnabled(t, worldBossPlusFile, false), loadWorldBossPlus); err != nil {
		t.Fatal(err)
	}
}

func TestCharacterization_WorldBoss_Settings(t *testing.T) {
	levels := []uint32{1, 5, 10, 30, 50, 100}
	t.Run("real_config", func(t *testing.T) {
		if !worldBossInfiniteSummons() || !worldBossFreeOil() {
			t.Error("infinite summons and free oil off")
		}
		for _, lv := range levels {
			base := worldBossKillPt(lv)
			want := max(uint32(math.Round(float64(base)*worldBossPlus.SyncPtMultiplier)), base)
			if got := worldBossSyncPt(lv); got != want {
				t.Errorf("level %d: %d Sync Points, expected %d (base %d x%g)", lv, got, want, base, worldBossPlus.SyncPtMultiplier)
			}
		}
		if worldBossSupportCooldown() != worldBossPlus.SupportCooldownSeconds {
			t.Errorf("support wait %d", worldBossSupportCooldown())
		}
		if metaTacticsSwitchesPerDay() != worldBossPlus.MetaTactics.SwitchesPerDay {
			t.Errorf("changes per day %d", metaTacticsSwitchesPerDay())
		}
		if got := metaBookExp(1000); got != uint32(math.Round(1000*worldBossPlus.MetaTactics.MetaBookExpMultiplier)) {
			t.Errorf("META book of 1000: %d", got)
		}
		t.Logf("Sync Points x%g, support every %d s, %d changes, books x%g", worldBossPlus.SyncPtMultiplier, worldBossSupportCooldown(), metaTacticsSwitchesPerDay(), worldBossPlus.MetaTactics.MetaBookExpMultiplier)
	})
	t.Run("off", func(t *testing.T) {
		turnOffWorldBoss(t)
		if worldBossInfiniteSummons() || worldBossFreeOil() {
			t.Error("on")
		}
		for _, lv := range levels {
			if worldBossSyncPt(lv) != worldBossKillPt(lv) {
				t.Errorf("level %d: Sync Points changed", lv)
			}
		}
		if worldBossSupportCooldown() != worldBossSupportTime || metaTacticsSwitchesPerDay() != metaSwitchesPerDay || metaBookExp(1000) != 1000 {
			t.Error("official values changed")
		}
	})
}

func TestCharacterization_WorldBoss_Season(t *testing.T) {
	t.Run("rotation", func(t *testing.T) {
		r, ok := worldBossRotation()
		if !ok {
			t.Fatal("no rotation with the real config")
		}
		thePeriod := int64(worldBossPlus.SeasonRotationDays * 86400)
		if r.period != thePeriod || len(r.order) == 0 {
			t.Fatalf("rotation %+v", r)
		}
		// each period, the next boss; before epoch, the first
		base := time.Unix(r.epoch, 0)
		for i := range 2 * len(r.order) {
			now := base.Add(time.Duration(int64(i)*thePeriod+3600) * time.Second)
			if got := r.at(now); got != r.order[i%len(r.order)] {
				t.Errorf("turn %d: %d, expected %d", i, got, r.order[i%len(r.order)])
			}
			if got := worldBossSeasonResolved(now, 0); got != r.order[i%len(r.order)] {
				t.Errorf("turn %d resolved: %d", i, got)
			}
		}
		if r.at(base.Add(-time.Hour)) != r.order[0] {
			t.Error("before epoch it is not the first")
		}
		// a boss's turn: it starts and ends in its period
		from, until, ok := r.turn(r.order[1], base)
		if !ok || from.Unix() != r.epoch+thePeriod || until.Unix() != r.epoch+2*thePeriod-1 {
			t.Errorf("the second's turn: %v - %v", from, until)
		}
		// with an official season open, the official one wins
		if got := worldBossSeasonResolved(base, 12345); got != 12345 {
			t.Errorf("with an official season: %d", got)
		}
	})
	t.Run("override", func(t *testing.T) {
		var id uint32
		for k, c := range worldBossTemplates {
			if !c.State.Always && (id == 0 || k < id) {
				id = k
			}
		}
		if err := withConfig(t, worldBossPlusFile, withFields(t, worldBossPlusFile, map[string]any{"season_boss_override": id}), loadWorldBossPlus); err != nil {
			t.Fatal(err)
		}
		if _, ok := worldBossRotation(); ok {
			t.Error("with override there is no rotation")
		}
		if got := worldBossSeasonResolved(time.Now(), 999); got != id {
			t.Errorf("override %d: %d", id, got)
		}
	})
	t.Run("off", func(t *testing.T) {
		turnOffWorldBoss(t)
		if _, ok := worldBossRotation(); ok {
			t.Error("rotation with the feature off")
		}
		for _, open := range []uint32{0, 7} {
			if got := worldBossSeasonResolved(time.Now(), open); got != open {
				t.Errorf("off: %d -> %d", open, got)
			}
		}
	})
}

// The bot support (CS_34509): between min_bots and max_bots attack, each
// with a percentage of the maximum HP between damage_percent_min and max;
// their damage stays in the boss's ranking.
func TestCharacterization_WorldBoss_SupportBots(t *testing.T) {
	var template uint32
	for id := range worldBossTemplates {
		if template == 0 || id < template {
			template = id
		}
	}
	hp := worldBossLevel(template, 1).HP
	if hp == 0 {
		t.Fatalf("boss %d without HP", template)
	}
	support := func(t *testing.T) (*worldBoss, []worldBossBotRank, *Game) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		boss := &worldBoss{db.WorldBoss{CommanderID: c.ID, BossTemplateID: template, BossLv: 1, BossHp: hp}}
		ranks, err := applyWorldBossBotSupport(context.Background(), game.DB.Queries, boss)
		if err != nil {
			t.Fatal(err)
		}
		return boss, ranks, game
	}
	t.Run("on", func(t *testing.T) {
		cfg := worldBossPlus.BotSupport
		for range 5 { // random: several times
			boss, ranks, game := support(t)
			if len(ranks) < cfg.MinBots || len(ranks) > cfg.MaxBots {
				t.Fatalf("%d bots, expected %d to %d", len(ranks), cfg.MinBots, cfg.MaxBots)
			}
			total := uint32(0)
			for _, r := range ranks {
				min, max := uint32(uint64(hp)*uint64(cfg.DamagePercentMin)/100), uint32(uint64(hp)*uint64(cfg.DamagePercentMax)/100)
				if r.Damage > max || (r.Damage < min && boss.BossHp > 0) {
					t.Errorf("bot %d: damage %d outside %d-%d", r.ID, r.Damage, min, max)
				}
				total += r.Damage
			}
			if hp-boss.BossHp != total {
				t.Fatalf("HP %d -> %d, the bots' damage %d", hp, boss.BossHp, total)
			}
			savedRanks, err := loadWorldBossBotRanks(context.Background(), game.DB.Queries, boss.CommanderID)
			if err != nil || len(savedRanks) != len(ranks) {
				t.Fatalf("savedRanks %v %v", savedRanks, err)
			}
		}
	})
	t.Run("off", func(t *testing.T) {
		turnOffWorldBoss(t)
		boss, ranks, _ := support(t)
		if boss.BossHp != hp || len(ranks) != 0 {
			t.Fatalf("off: HP %d, %d bots", boss.BossHp, len(ranks))
		}
	})
	t.Run("bot_formation", func(t *testing.T) {
		_, ranks, _ := support(t)
		for _, r := range ranks {
			if len(worldBossBotFormation(r)) == 0 {
				t.Errorf("bot %d without a fleet", r.ID)
			}
		}
	})
	if !slices.ContainsFunc(exerciseBotList, func(b *exerciseBot) bool { return b != nil }) {
		t.Log("no exercise bots: the support fleets come from the fallback list")
	}
}

// The walk through the handlers (CS_34501 info, CS_34521 summon, CS_34509
// support, CS_34505 ranking): the coordinates always full, the summon
// without spending, the support with bots (SC_34508 with the new HP) and the
// ranking with their damage. Off, the official game: without coordinates
// there is no summon.
func TestCharacterization_WorldBoss_Handlers(t *testing.T) {
	call := func(t *testing.T, game *Game, cid uint32, h func(*connection.Client) error) []sentOne {
		t.Helper()
		client := fakeClient(cid)
		if err := h(client); err != nil {
			t.Fatal(err)
		}
		return sentPackets(t, client)
	}
	t.Run("on", func(t *testing.T) {
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		info := call(t, game, c.ID, func(cl *connection.Client) error { return game.handleWorldBoss(cl, &protobuf.CS_34501{}) })
		r := info[0].Msg.(*protobuf.SC_34502)
		if r.GetSummonPt() != worldBossCurrent.capacity || r.GetSummonPtDailyAcc() != 0 {
			t.Fatalf("coordinates %d (accumulated today %d), expected the cap %d", r.GetSummonPt(), r.GetSummonPtDailyAcc(), worldBossCurrent.capacity)
		}
		boss := currentWorldBoss(serverNow())
		if boss == 0 {
			t.Fatal("no season boss")
		}
		act := call(t, game, c.ID, func(cl *connection.Client) error {
			return game.handleActiveWorldBoss(cl, &protobuf.CS_34521{TemplateId: proto.Uint32(boss)})
		})
		if res := act[len(act)-1].Msg.(*protobuf.SC_34522); res.GetResult() != 0 || res.GetBoss().GetFightCount() != 0 {
			t.Fatalf("summon: %v", res)
		}
		theHp := worldBossLevel(boss, 1).HP
		sop := call(t, game, c.ID, func(cl *connection.Client) error {
			return game.handleWorldBossSupport(cl, &protobuf.CS_34509{Type: proto.Uint32(worldSupportWorld)})
		})
		ids := []int{}
		for _, e := range sop {
			ids = append(ids, e.ID)
		}
		if !slices.Equal(ids[len(ids)-3:], []int{34510, 34507, 34508}) {
			t.Fatalf("support sent %v", ids)
		}
		hp := sop[len(sop)-1].Msg.(*protobuf.SC_34508).GetHp()
		if hp >= theHp {
			t.Fatalf("HP %d -> %d", theHp, hp)
		}
		if rc := sop[len(sop)-2].Msg.(*protobuf.SC_34507).GetBossInfo().GetRankCount(); rc < 1+uint32(worldBossPlus.BotSupport.MinBots) {
			t.Fatalf("rank_count %d", rc)
		}
		rank := call(t, game, c.ID, func(cl *connection.Client) error {
			return game.handleWorldBossRank(cl, &protobuf.CS_34505{BossId: proto.Uint32(c.ID)})
		})[0].Msg.(*protobuf.SC_34506).GetRankList()
		total := uint32(0)
		for i, e := range rank {
			if e.GetId() != c.ID {
				total += e.GetDamage()
			}
			if i > 0 && rank[i-1].GetDamage() < e.GetDamage() {
				t.Error("ranking not sorted by damage")
			}
		}
		if len(rank) < 1+worldBossPlus.BotSupport.MinBots || total != theHp-hp {
			t.Fatalf("ranking %d rows, bots' damage %d, HP lost %d", len(rank), total, theHp-hp)
		}
	})
	t.Run("off", func(t *testing.T) {
		turnOffWorldBoss(t)
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		info := call(t, game, c.ID, func(cl *connection.Client) error { return game.handleWorldBoss(cl, &protobuf.CS_34501{}) })
		if r := info[0].Msg.(*protobuf.SC_34502); r.GetSummonPt() != 0 {
			t.Fatalf("coordinates %d without the feature", r.GetSummonPt())
		}
		act := call(t, game, c.ID, func(cl *connection.Client) error {
			return game.handleActiveWorldBoss(cl, &protobuf.CS_34521{TemplateId: proto.Uint32(currentWorldBoss(serverNow()))})
		})
		if res := act[len(act)-1].Msg.(*protobuf.SC_34522); res.GetResult() == 0 {
			t.Fatal("summoned without coordinates")
		}
	})
}
