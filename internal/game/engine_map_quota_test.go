package game

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// mapFight is a commander's sortie on a stage whose fleets stand where a test
// puts them, with battles fought through their own packets.
type mapFight struct {
	game      *Game
	commander uint32
	ships     []uint32 // a ship per fleet
}

// fightOn lays a stage out for a new commander's fleets, of a ship each, with a
// sortie that began at started.
func fightOn(t *testing.T, stage uint32, fleets int, started time.Time) mapFight {
	t.Helper()
	template := chapterTemplates[stage]
	if template == nil {
		t.Fatalf("no template %d", stage)
	}
	fight := mapFight{game: newGame(t)}
	fight.commander = newTestCommander(t, fight.game.DB, time.Now()).ID
	var teams []*protobuf.TEAM_INFO
	inTx(t, fight.game, fight.commander, func(tx *Tx) error {
		for i := range fleets {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			fight.ships = append(fight.ships, ship.GetId())
			teams = append(teams, &protobuf.TEAM_INFO{Id: proto.Uint32(uint32(i) + 1), ShipList: []uint32{ship.GetId()}})
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	session := &chapterSession{template: template, info: newChapter(template, mainFleets(teams), uint32(started.Unix()))}
	if err := session.save(context.Background(), fight.game.DB.Queries, fight.commander); err != nil {
		t.Fatal(err)
	}
	return fight
}

// session is the sortie as it is kept.
func (fight mapFight) session(t *testing.T) *chapterSession {
	t.Helper()
	session, err := loadChapter(context.Background(), fight.game.DB.Queries, fight.commander)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

// beats puts an enemy under a fleet and wins the battle: what the client is
// sent for its end.
func (fight mapFight) beats(t *testing.T, fleet int, kind, expedition uint32) []sentOne {
	t.Helper()
	session := fight.session(t)
	group := session.info.MainGroupList[fleet]
	setCell(session.cell(group.GetPos().GetRow(), group.GetPos().GetColumn()), kind, expedition, cellFlagActive)
	if err := session.save(context.Background(), fight.game.DB.Queries, fight.commander); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(fight.commander)
	if err := fight.game.handleFinishStage(client, &protobuf.CS_40003{
		System: proto.Uint32(systemScenario), Data: proto.Uint32(expedition), Score: proto.Uint32(scoreS),
		Statistics: []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(fight.ships[fleet]), HpRest: proto.Uint32(fullHP)}},
	}); err != nil {
		t.Fatal(err)
	}
	sent := sentPackets(t, client)
	if got := sentOf[*protobuf.SC_40004](t, sent).GetResult(); got != 0 {
		t.Fatalf("the battle against %d: result %d", expedition, got)
	}
	return sent
}

// withdraws ends the sortie: what the client is sent.
func (fight mapFight) withdraws(t *testing.T) []sentOne {
	t.Helper()
	client := fakeClient(fight.commander)
	if err := fight.game.handleChapterOp(client, &protobuf.CS_13103{Act: proto.Uint32(opRetreat)}); err != nil {
		t.Fatal(err)
	}
	return sentPackets(t, client)
}

// stageWith is the first stage, by id, that meets a condition, with a boss.
func stageWith(t *testing.T, meets func(id uint32) bool) uint32 {
	t.Helper()
	for _, id := range slices.Sorted(maps.Keys(chapterTemplates)) {
		if len(chapterTemplates[id].bosses) > 0 && meets(id) {
			return id
		}
	}
	t.Fatal("no such stage")
	return 0
}

// quotasTold are the Hard maps' wins of each SC_13201 among those sent.
func quotasTold(t *testing.T, sent []sentOne) []uint32 {
	t.Helper()
	var told []uint32
	for _, one := range sent {
		if msg, ok := one.Msg.(*protobuf.SC_13201); ok {
			told = append(told, msg.GetEliteExpeditionCount())
			if len(msg.GetChapterCountList()) != 0 {
				t.Errorf("the chapters' counts again, which the client would add to its own: %v", msg.GetChapterCountList())
			}
		}
	}
	return told
}

// TestEngine_Map_HardQuotaTold: the game can't count a win on a Hard map by
// itself (it takes the sortie for one of the next year), so it is told the
// quota with the battle that wins the map, before the map's screen reads it, and
// again as the fleet withdraws: one more, once. A login in between says the same.
func TestEngine_Map_HardQuotaTold(t *testing.T) {
	official(t)
	hard := stageWith(t, func(id uint32) bool { return chapterQuotaRules()[id].elite })
	now := time.Now()
	fight := fightOn(t, hard, 1, now)
	ctx := t.Context()
	if told := quotasTold(t, fight.beats(t, 0, attachEnemy, chapterTemplates[hard].enemies[0].id)); len(told) != 0 {
		t.Errorf("a battle that doesn't win the map: the quota %v", told)
	}
	if told := quotasTold(t, fight.beats(t, 0, attachBoss, chapterTemplates[hard].bosses[0])); !slices.Equal(told, []uint32{1}) {
		t.Errorf("the battle that wins the map: the quota %v, 1 was expected", told)
	}
	login := &protobuf.SC_13201{}
	if err := fillDailyQuotas(ctx, fight.game.DB.Queries, fight.commander, login, true); err != nil || login.GetEliteExpeditionCount() != 1 {
		t.Errorf("a login before withdrawing: %d (%v)", login.GetEliteExpeditionCount(), err)
	}
	if told := quotasTold(t, fight.withdraws(t)); !slices.Equal(told, []uint32{1}) {
		t.Errorf("withdrawing: the quota %v, 1 was expected", told)
	}
	if fight.session(t) != nil {
		t.Error("the sortie is still there")
	}
}

// TestEngine_Map_HardQuotaOfItsDay: a sortie on a Hard map that began on another
// day doesn't take one of today's (ChapterOpCommand, IsSameDay), though the map
// is won; on the other maps the day's wins count them all, as the client does
// (ChapterLevelData:retreat).
func TestEngine_Map_HardQuotaOfItsDay(t *testing.T) {
	official(t)
	now := time.Now()
	for _, c := range []struct {
		hard    bool
		started time.Time
		today   uint32
	}{
		{true, now, 1},
		{true, startOfDay(now).Add(-time.Minute), 0},
		{false, now, 1},
		{false, startOfDay(now).Add(-time.Minute), 1},
	} {
		stage := stageWith(t, func(id uint32) bool {
			rule := chapterQuotaRules()[id]
			return rule.elite == c.hard && (c.hard || rule.mapType == mapTypeScenario)
		})
		fight := fightOn(t, stage, 1, c.started)
		told := quotasTold(t, fight.beats(t, 0, attachBoss, chapterTemplates[stage].bosses[0]))
		told = append(told, quotasTold(t, fight.withdraws(t))...)
		if (len(told) > 0) != (c.hard && c.today > 0) {
			t.Errorf("Hard %v, begun at %v: the quota told %v", c.hard, c.started, told)
		}
		progress, err := chapterProgress(t.Context(), fight.game.DB.Queries, fight.commander, stage)
		if err != nil {
			t.Fatal(err)
		}
		if progress.DefeatCount != 1 || progress.TodayDefeatCount != c.today {
			t.Errorf("Hard %v, begun at %v: %d wins, %d today; 1 and %d were expected", c.hard, c.started, progress.DefeatCount, progress.TodayDefeatCount, c.today)
		}
	}
}
