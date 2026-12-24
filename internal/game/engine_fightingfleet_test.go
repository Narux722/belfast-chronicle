package game

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Battle_TheFleetThatFights: with both fleets of a sortie on an enemy, the
// battle is the one of the fleet whose ships fight, whichever stands first: its enemy
// is the one beaten and its ammo the one spent, also when the two enemies are of the
// same kind.
func TestEngine_Battle_TheFleetThatFights(t *testing.T) {
	ctx := context.Background()
	for _, sameKind := range []bool{false, true} {
		game, cid, fleet := sortieOfTest(t, 102, []uint32{101171, 102051}, 0)
		session, err := loadChapter(ctx, game.DB.Queries, cid)
		if err != nil {
			t.Fatal(err)
		}
		var first, second *protobuf.CHAPTERCELLINFO_P13
		for _, cell := range session.info.CellList {
			switch {
			case isEnemyCell(cell):
				first = cell
			case cell.GetItemType() == 0:
				second = cell
			}
		}
		if first == nil || second == nil {
			t.Fatal("1-2 without an enemy or a free cell")
		}
		setCell(second, attachEnemy, first.GetItemId(), cellFlagActive)
		if !sameKind {
			for id := range expeditionTemplates {
				if id != first.GetItemId() && !expeditionTemplates[id].isBoss() {
					second.ItemId = proto.Uint32(id)
					break
				}
			}
		}
		one := session.info.MainGroupList[0]
		two := proto.Clone(one).(*protobuf.GROUPINCHAPTER_P13)
		one.ShipList, two.ShipList = one.ShipList[:1], two.ShipList[1:]
		two.Id = proto.Uint32(one.GetId() + 1)
		one.Pos = cellPos(first.GetPos().GetRow(), first.GetPos().GetColumn())
		two.Pos = cellPos(second.GetPos().GetRow(), second.GetPos().GetColumn())
		session.info.MainGroupList = append(session.info.MainGroupList, two)
		if err := session.save(ctx, game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
		bullets := one.GetBullet()

		client := fakeClient(cid)
		begin := &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: second.ItemId, ShipIdList: fleet[1:]}
		if err := game.handleBeginStage(client, begin); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_40002](t, client, 40002).GetResult(); got != 0 {
			t.Errorf("same kind %v: the second fleet's battle doesn't begin: result %d", sameKind, got)
		}
		client = fakeClient(cid)
		end := &protobuf.CS_40003{
			System: proto.Uint32(systemScenario), Data: second.ItemId, Score: proto.Uint32(scoreS),
			Statistics: []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(fleet[1]), HpRest: proto.Uint32(fullHP)}},
		}
		if err := game.handleFinishStage(client, end); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_40004](t, client, 40004).GetResult(); got != 0 {
			t.Errorf("same kind %v: the second fleet's battle doesn't end: result %d", sameKind, got)
		}
		// the end once more isn't the first fleet's battle
		client = fakeClient(cid)
		if err := game.handleFinishStage(client, end); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_40004](t, client, 40004).GetResult(); got == 0 {
			t.Errorf("same kind %v: the same end settles another battle", sameKind)
		}

		if session, err = loadChapter(ctx, game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
		if session.enemyAt(first.GetPos().GetRow(), first.GetPos().GetColumn()) == nil {
			t.Errorf("same kind %v: the first fleet's enemy is gone", sameKind)
		}
		if session.enemyAt(second.GetPos().GetRow(), second.GetPos().GetColumn()) != nil {
			t.Errorf("same kind %v: the beaten enemy is still there", sameKind)
		}
		groups := session.info.GetMainGroupList()
		if groups[0].GetBullet() != bullets || groups[1].GetBullet() != bullets-1 {
			t.Errorf("same kind %v: ammo %d and %d, want %d and %d", sameKind, groups[0].GetBullet(), groups[1].GetBullet(), bullets, bullets-1)
		}
	}
}
