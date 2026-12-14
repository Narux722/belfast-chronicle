package game

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOracle_Record_SystemsOfSortie: the systems whose battles the server
// counts as sorties are the ones the client counts
// (battle_cost_template.attack_count 1), and the exercise is the only one
// with 2.
func TestOracle_Record_SystemsOfSortie(t *testing.T) {
	client := tableClient(t, "battle_cost_template")
	if len(client) == 0 {
		t.Fatal("client table empty")
	}
	seen := 0
	for id, theRow := range client {
		row, _ := theRow.(map[string]any)
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil || row == nil {
			continue
		}
		seen++
		countRows, _ := row["attack_count"].(float64)
		if got := sortieSystems[uint32(n)]; got != (countRows == 1) {
			t.Errorf("system %d: attack_count %v in the client, sortie %v on the server", n, countRows, got)
		}
		if (countRows == 2) != (uint32(n) == systemDuel) {
			t.Errorf("system %d: attack_count %v, the exercise is system %d", n, countRows, systemDuel)
		}
	}
	if seen < 20 {
		t.Fatalf("only %d rows of battle_cost_template", seen)
	}
}

// TestEngine_Record_Profile: what the profile counts. A won sortie and a lost
// one, a battle of a system that is not a sortie (Operation Siren), two
// exercises (one won), two commissions and an event one (which the client
// does not count), and the highest rank, which does not go down.
func TestEngine_Record_Profile(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()

	if got := sortieEvents(systemWorld, true); got != nil {
		t.Fatalf("Operation Siren is not a sortie: %v", got)
	}
	inTx(t, game, commander.ID, func(tx *Tx) error {
		tx.event(sortieEvents(systemScenario, true)...)
		tx.event(sortieEvents(systemRoutine, false)...)
		tx.event(sortieEvents(systemWorld, true)...)
		tx.event(TaskEvent{SubType: TaskSubExercise, Target: exerciseTaskWin, Count: 1})
		tx.event(TaskEvent{SubType: TaskSubExercise, Count: 1})
		tx.event(TaskEvent{SubType: TaskSubCommission, Count: 1}, TaskEvent{SubType: TaskSubCommission, Count: 1})
		// an event commission counts for the missions, not for the profile
		tx.event(TaskEvent{SubType: TaskSubCommission, Count: 1}, TaskEvent{SubType: taskSubEventCommission, Target: 7, Count: 1})
		return tx.recordBestRank(5)
	})
	inTx(t, game, commander.ID, func(tx *Tx) error { return tx.recordBestRank(3) })

	record, err := commanderBattleRecord(ctx, game.DB.Queries, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := (battleRecord{sorties: 2, sortieWins: 1, exercises: 2, exerciseWins: 1, commissions: 2, bestRank: 5}); record != want {
		t.Fatalf("record: %+v, wanted %+v", record, want)
	}

	info, err := game.playerInfo(ctx, commander, nil)
	if err != nil {
		t.Fatal(err)
	}
	if info.GetAttackCount() != 2 || info.GetWinCount() != 1 || info.GetPvpAttackCount() != 2 || info.GetPvpWinCount() != 1 ||
		info.GetCollectAttackCount() != 2 || info.GetMaxRank() != 5 {
		t.Fatalf("SC_11003: sorties %d/%d, exercises %d/%d, commissions %d, rank %d", info.GetAttackCount(), info.GetWinCount(),
			info.GetPvpAttackCount(), info.GetPvpWinCount(), info.GetCollectAttackCount(), info.GetMaxRank())
	}
	card, err := game.detailInfo(ctx, commander)
	if err != nil {
		t.Fatal(err)
	}
	if card.GetAttackCount() != 2 || card.GetWinCount() != 1 || card.GetPvpAttackCount() != 2 || card.GetPvpWinCount() != 1 || card.GetCollectAttackCount() != 2 {
		t.Fatalf("DETAIL_INFO: %v", card)
	}
}

// TestEngine_Record_WithoutStory: a commander who has not fought has
// everything at 0 and the lowest rank.
func TestEngine_Record_WithoutStory(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	record, err := commanderBattleRecord(context.Background(), game.DB.Queries, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := (battleRecord{bestRank: 1}); record != want {
		t.Fatalf("record: %+v, wanted %+v", record, want)
	}
}

// TestEngine_Record_BattleOfMap: a won campaign battle, fought along the
// real path (CS_40001 and CS_40003), adds a sortie and a victory to the
// profile, advances the victories medal and gives the ships' faction the
// EXP they earned, whatever their stars (a three-star Laffey: not the first
// one's template).
func TestEngine_Record_BattleOfMap(t *testing.T) {
	ctx := context.Background()
	const laffeyThreeStars = 101173
	if _, first := shipTemplates[laffeyThreeStars]; first || shipTemplateOf(laffeyThreeStars).Nationality != 1 {
		t.Fatalf("template %d had to be a Laffey (Eagle Union) of more than one star", laffeyThreeStars)
	}
	game, cid, fleet := sortieOfTest(t, 102, []uint32{laffeyThreeStars, 101171}, 0)
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	var target *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			target = cell
			break
		}
	}
	if target == nil {
		t.Fatal("1-2 without enemies")
	}
	session.info.MainGroupList[0].Pos = cellPos(target.GetPos().GetRow(), target.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(cid)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: target.ItemId, ShipIdList: fleet}); err != nil {
		t.Fatal(err)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
	}
	client = fakeClient(cid)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: target.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_40004](t, client, 40004)
	if reply.GetResult() != 0 || len(reply.GetShipExpList()) != len(fleet) {
		t.Fatalf("CS_40003: result %d, %d ships with EXP", reply.GetResult(), len(reply.GetShipExpList()))
	}
	won := uint32(0)
	for _, ship := range reply.GetShipExpList() {
		won += ship.GetExp()
	}

	record, err := commanderBattleRecord(ctx, game.DB.Queries, cid)
	if err != nil {
		t.Fatal(err)
	}
	if record.sorties != 1 || record.sortieWins != 1 {
		t.Errorf("profile after a won battle: %d sorties, %d victories", record.sorties, record.sortieWins)
	}
	if got := progressMedal(t, game, cid, medalVictories); got != 1 {
		t.Errorf("victories medal: %d, wanted 1", got)
	}
	eagleUnion := nationExpMedals()[1]
	if len(eagleUnion) == 0 {
		t.Fatal("no Eagle Union faction medal")
	}
	if got := progressMedal(t, game, cid, eagleUnion[0][1]); won == 0 || got != won {
		t.Errorf("Eagle Union EXP in its medal: %d; the ships earned %d", got, won)
	}
}

// TestEngine_ExtraStage_GivesNothing: an event's EX stage is a challenge, won
// without rewards or EXP [wiki EN: Crimson Echoes, "does not give any rewards
// or experience"]. In the tables no EX chapter has awards and no boss of
// theirs a drop list, though one has EXP (1715001, Remnants of Dust's): it is
// the one fought here along the real path. The last stage before the EX does
// pay.
func TestEngine_ExtraStage_GivesNothing(t *testing.T) {
	official(t)
	const last, extra = 1710026, 1710051 // Revelations of Dust, D3 and EX
	if expeditionTemplates[1715001].Exp == 0 {
		t.Error("1715001 has no EXP any more")
	}
	openTestActivity(t, chapterActIDs()[extra], 12)
	boss := func(stage uint32) expeditionTemplate {
		for _, id := range chapterTemplates[stage].bosses {
			if expedition, ok := expeditionTemplates[id]; ok && expedition.isBoss() {
				return expedition
			}
		}
		t.Fatalf("stage %d without a boss", stage)
		return expeditionTemplate{}
	}
	if drops := scenarioDrops(chapterTemplates[last], boss(last), scoreS); len(drops) == 0 {
		t.Error("the last stage's boss gives nothing")
	}
	if drops := scenarioDrops(chapterTemplates[extra], boss(extra), scoreS); len(drops) != 0 {
		t.Errorf("the EX stage's boss gives %v", drops)
	}

	ctx := context.Background()
	game, cid, fleet := sortieOfTest(t, extra, []uint32{101171, 102051}, 0)
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	var target *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			target = cell
			break
		}
	}
	if target == nil {
		t.Fatal("the EX stage has no one to fight")
	}
	session.info.MainGroupList[0].Pos = cellPos(target.GetPos().GetRow(), target.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(cid)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: target.ItemId, ShipIdList: fleet}); err != nil {
		t.Fatal(err)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
	}
	client = fakeClient(cid)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: target.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_40004](t, client, 40004)
	if reply.GetResult() != 0 {
		t.Fatalf("CS_40003: result %d", reply.GetResult())
	}
	if len(reply.GetDropInfo()) != 0 || len(reply.GetExtraDropInfo()) != 0 || reply.GetPlayerExp() != 0 {
		t.Errorf("the EX stage gave %v and %v, and %d commander EXP", reply.GetDropInfo(), reply.GetExtraDropInfo(), reply.GetPlayerExp())
	}
	for _, ship := range reply.GetShipExpList() {
		if ship.GetExp() != 0 {
			t.Errorf("ship %d got %d EXP", ship.GetShipId(), ship.GetExp())
		}
	}
}
