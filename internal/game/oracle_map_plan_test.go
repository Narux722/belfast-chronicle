package game

// Tests of the high efficiency plan's rewards.

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// battleWithPlan wins a battle against a common enemy of 1-2 (or the boss)
// with the sortie marked with the plan's benefits (or without them) and
// gives the SC_40004.
func battleWithPlan(t *testing.T, plan, boss bool) *protobuf.SC_40004 {
	t.Helper()
	ctx := context.Background()
	game, cid, fleet := sortieOfTest(t, 102, []uint32{101171, 101171}, 0)
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	if plan {
		session.info.OperationBuff = []uint32{5, 8, 9, 47, 48}
	}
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
	if boss {
		setCell(target, attachBoss, session.template.bosses[0], cellFlagActive)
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
	r := firstOne[*protobuf.SC_40004](t, client, 40004)
	if r.GetResult() != 0 {
		t.Fatalf("CS_40003: %d", r.GetResult())
	}
	return r
}

// TestEngine_Plan_Rewards: with the plan (chapter_up 100, extra_drop 1) the
// ships' EXP and the captain's are double those without it, the affection
// too, and SC_40004.extra_drop_info brings a second roll of the random drops
// (without gold or Specialized Core); without the plan there are no extra
// drops.
func TestEngine_Plan_Rewards(t *testing.T) {
	without := battleWithPlan(t, false, true)
	with := battleWithPlan(t, true, true)
	if len(without.GetShipExpList()) == 0 || len(with.GetShipExpList()) != len(without.GetShipExpList()) {
		t.Fatalf("ship_exp_list: %d y %d", len(without.GetShipExpList()), len(with.GetShipExpList()))
	}
	for i := range without.GetShipExpList() {
		if a, b := without.GetShipExpList()[i].GetExp(), with.GetShipExpList()[i].GetExp(); b != 2*a && b != 2*a+1 { // the fraction is dropped at the end
			t.Errorf("ship %d's EXP: %d without the plan, %d with it (double)", i, a, b)
		}
	}
	if a, b := without.GetPlayerExp(), with.GetPlayerExp(); b != 2*a && b != 2*a+1 {
		t.Errorf("the captain's EXP: %d without the plan, %d with it (double)", a, b)
	}
	if len(without.GetExtraDropInfo()) != 0 {
		t.Errorf("without the plan there are extra drops: %v", without.GetExtraDropInfo())
	}
	if len(with.GetExtraDropInfo()) == 0 {
		t.Error("with the plan there are no extra drops (1-2's boss always drops something)")
	}
	for _, d := range with.GetExtraDropInfo() {
		if d.GetType() == dropTypeResource && d.GetId() == ResourceGold || d.GetType() == dropTypeVItem && d.GetId() == vitemSpecializedCore {
			t.Errorf("fixed extra drop: %v (only the random ones are drawn again)", d)
		}
	}
}

// TestEngine_Plan_Affection: chapter_up doubles the affection earned, with
// the affection's cap.
func TestEngine_Plan_Affection(t *testing.T) {
	ships := battleShips{
		exps:    []*protobuf.SHIP_EXP{{ShipId: proto.Uint32(1), Intimacy: proto.Uint32(maxIntimacy + 6)}, {ShipId: proto.Uint32(2), Intimacy: proto.Uint32(maxIntimacy)}},
		updated: nil,
	}
	ships.updated = append(ships.updated, dbShip(1, 5006), dbShip(2, maxIntimacy))
	raiseAffinity(&ships, 2)
	if ships.exps[0].GetIntimacy() != maxIntimacy+12 || ships.updated[0].Intimacy != 5012 {
		t.Errorf("affection with the plan: %d / %d (double of 6)", ships.exps[0].GetIntimacy(), ships.updated[0].Intimacy)
	}
	if ships.exps[1].GetIntimacy() != maxIntimacy || ships.updated[1].Intimacy != maxIntimacy {
		t.Errorf("a ship without affection earned: %d / %d", ships.exps[1].GetIntimacy(), ships.updated[1].Intimacy)
	}
}

// dbShip is a ship with its affection.
func dbShip(id, intimacy uint32) db.Ship { return db.Ship{ID: id, Intimacy: intimacy} }
