package game

// The commander's META signal boss once its time is up, and the Dossier.

import (
	"context"
	"maps"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// setBoss rewrites the commander's boss state.
func setBoss(t *testing.T, game *Game, commanderID uint32, fn func(boss *worldBoss)) {
	t.Helper()
	inTx(t, game, commanderID, func(tx *Tx) error {
		return tx.updateWorldBoss(serverNow(), func(boss *worldBoss) error {
			fn(boss)
			return nil
		})
	})
}

// bossNow is the commander's boss state.
func bossNow(t *testing.T, game *Game, commanderID uint32) *worldBoss {
	t.Helper()
	boss, err := loadWorldBoss(context.Background(), game.DB.Queries, commanderID, serverNow())
	if err != nil {
		t.Fatal(err)
	}
	return boss
}

// bossCall runs a handler and returns what it sent.
func bossCall(t *testing.T, commanderID uint32, h func(*connection.Client) error) []sentOne {
	t.Helper()
	client := fakeClient(commanderID)
	if err := h(client); err != nil {
		t.Fatal(err)
	}
	return sentPackets(t, client)
}

// archivedBoss is a Dossier boss template.
func archivedBoss(t *testing.T) uint32 {
	t.Helper()
	for _, id := range slices.Sorted(maps.Keys(worldBossTemplates)) {
		if archivedWorldBoss(id) {
			return id
		}
	}
	t.Skip("no Dossier boss")
	return 0
}

// TestEngine_WorldBoss_ExpiredBossKept: an expired boss still holding a kill
// to claim (CS_34511) or a paid auto-deploy to settle (CS_34525) is neither
// replaced by a new summon nor given up by CS_34513
// (WorldBossOverTimeCommand, ArchivesWorldBossDetailPage).
func TestEngine_WorldBoss_ExpiredBossKept(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, serverNow()).ID
	current := currentWorldBoss(serverNow())
	if current == 0 {
		t.Skip("no season boss")
	}
	past := serverNow().Unix() - 60
	setBoss(t, game, commander, func(boss *worldBoss) {
		boss.BossTemplateID, boss.BossLv, boss.BossHp, boss.BossLastTime = current, 1, 0, past
		boss.SummonPt = worldBossCurrent.capacity
	})
	sent := bossCall(t, commander, func(cl *connection.Client) error {
		return game.handleActiveWorldBoss(cl, &protobuf.CS_34521{TemplateId: proto.Uint32(current)})
	})
	if r := sent[len(sent)-1].Msg.(*protobuf.SC_34522); r.GetResult() == 0 {
		t.Error("a new boss replaced a kill not claimed")
	}

	dossier := archivedBoss(t)
	setBoss(t, game, commander, func(boss *worldBoss) {
		boss.BossTemplateID, boss.BossLv, boss.BossHp, boss.BossLastTime = dossier, 1, 1000, past
		boss.AutoFightFinishTime = serverNow().Unix() + 600
	})
	bossCall(t, commander, func(cl *connection.Client) error {
		return game.handleWorldBossOvertime(cl, &protobuf.CS_34513{Type: proto.Uint32(0)})
	})
	if boss := bossNow(t, game, commander); !boss.summoned() || boss.AutoFightFinishTime == 0 {
		t.Error("CS_34513 gave up a boss with an auto-deploy running")
	}
}

// TestEngine_WorldBoss_AutoDeployFits: a Dossier auto-deploy starts only if
// it ends before the boss expires (world_no_time_to_auto_battle).
func TestEngine_WorldBoss_AutoDeployFits(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, serverNow()).ID
	dossier := archivedBoss(t)
	inTx(t, game, commander, func(tx *Tx) error { return tx.AddResource(ResourceOil, 100000) })
	setBoss(t, game, commander, func(boss *worldBoss) {
		boss.BossTemplateID, boss.BossLv, boss.BossHp = dossier, 1, 1000
		boss.BossLastTime = serverNow().Unix() + int64(worldBossAutoTime) - 60
		boss.BossFightCount, boss.AutoFightMaxDamage = 1, 100
	})
	sent := bossCall(t, commander, func(cl *connection.Client) error {
		return game.handleWorldBossAutoBattle(cl, &protobuf.CS_34523{BossId: proto.Uint32(commander)})
	})
	if r := sent[0].Msg.(*protobuf.SC_34524); r.GetResult() == 0 {
		t.Error("an auto-deploy started that ends after the boss expires")
	}
}

// TestEngine_WorldBoss_CompleteDossier: a META ship already at the last Sync
// Point target of its ladder can't be picked for a Dossier analysis
// (MetaPTData:IsMaxPt).
func TestEngine_WorldBoss_CompleteDossier(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, serverNow()).ID
	dossier := archivedBoss(t)
	group := worldBossTemplates[dossier].MetaID
	targets := metaShips[group].Target
	if len(targets) == 0 {
		t.Skip("no Sync Point ladder")
	}
	pick := func() uint32 {
		sent := bossCall(t, commander, func(cl *connection.Client) error {
			return game.handleSwitchWorldBossArchives(cl, &protobuf.CS_34527{BossId: proto.Uint32(dossier)})
		})
		return sent[0].Msg.(*protobuf.SC_34528).GetResult()
	}
	if r := pick(); r != 0 {
		t.Fatalf("picking a dossier: result %d", r)
	}
	if err := game.DB.Queries.AddMetaPt(context.Background(), db.AddMetaPtParams{CommanderID: commander, GroupID: group, Pt: targets[len(targets)-1]}); err != nil {
		t.Fatal(err)
	}
	if r := pick(); r == 0 {
		t.Error("a dossier at its last target was picked")
	}
}
