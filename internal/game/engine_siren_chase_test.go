package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_FleetsSiren_Chase (the JP wiki's rule): in A Legend Reenacted
// (1750001) the Siren fleet (ai 3, ai_mov 2) moves every 2 of the fleet's
// moves, up to 2 cells toward it, and the client receives it in ai_act_list;
// with 1 move or in replay mode it does not move, nor does it when standing
// on the fleet (engaged). The map's round counts the enemy's turn after each
// move too: it is 1 as the first move ends and 3 as the second does.
func TestEngine_FleetsSiren_Chase(t *testing.T) {
	template := chapterTemplates[1750001]
	if template == nil || len(template.champions) == 0 {
		t.Skip("no chapter 1750001 or no Siren fleets")
	}
	fresh := func() (*chapterSession, *protobuf.CHAPTERCELLINFO_P13) {
		session := &chapterSession{template: template}
		session.info = newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
		siren := session.info.GetAiList()[0]
		if championPeriod(siren.GetItemId()) != 2 {
			t.Fatalf("Siren fleet %d does not chase every 2: period %d", siren.GetItemId(), championPeriod(siren.GetItemId()))
		}
		// the fleet on the Siren's farthest walkable cell
		var far chapterGrid
		best := -1
		for _, grid := range template.grids {
			if !grid.walkable || session.enemyAt(grid.row, grid.column) != nil {
				continue
			}
			d := int(absDiff(grid.row, siren.GetPos().GetRow()) + absDiff(grid.column, siren.GetPos().GetColumn()))
			if d > best {
				best, far = d, grid
			}
		}
		session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{{Id: proto.Uint32(1), Pos: cellPos(far.row, far.column)}}
		return session, siren
	}
	distance := func(s *chapterSession, c *protobuf.CHAPTERCELLINFO_P13) int {
		g := s.info.MainGroupList[0].GetPos()
		return int(absDiff(g.GetRow(), c.GetPos().GetRow()) + absDiff(g.GetColumn(), c.GetPos().GetColumn()))
	}

	session, siren := fresh()
	before := distance(session, siren)
	session.info.Round = proto.Uint32(1)
	reply := opReply(nil)
	session.chaseFleets(reply)
	if len(reply.GetAiActList()) != 0 {
		t.Fatalf("with 1 move it moved: %v", reply.GetAiActList())
	}
	session.info.Round = proto.Uint32(3)
	session.chaseFleets(reply)
	if len(reply.GetAiActList()) != 1 {
		t.Fatalf("with 2 moves it did not move (distance %d)", before)
	}
	act := reply.GetAiActList()[0]
	if n := len(act.GetMovePath()); n == 0 || n > 2 {
		t.Errorf("a path of %d cells", n)
	}
	if after := distance(session, siren); after >= before {
		t.Errorf("it did not get closer: %d -> %d", before, after)
	}

	repeticion, _ := fresh()
	repeticion.template = chapterLoopTemplates[1750001]
	repeticion.info.LoopFlag = proto.Uint32(1)
	repeticion.info.Round = proto.Uint32(3)
	r2 := opReply(nil)
	repeticion.chaseFleets(r2)
	if len(r2.GetAiActList()) != 0 {
		t.Error("in replay mode it chased")
	}

	enfrentada, s3 := fresh()
	enfrentada.info.MainGroupList[0].Pos = cellPos(s3.GetPos().GetRow(), s3.GetPos().GetColumn())
	enfrentada.info.Round = proto.Uint32(3)
	r3 := opReply(nil)
	enfrentada.chaseFleets(r3)
	if len(r3.GetAiActList()) != 0 {
		t.Error("engaged with the fleet it moved")
	}
}

// TestEngine_Map_ChaseNoDetour: with an enemy a fleet is engaged with between a
// Siren fleet and the only free one, it stays, though there is another way as
// short; moved out of the way, it goes, vertical steps first.
func TestEngine_Map_ChaseNoDetour(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 1750001, false)
	session.info.AiList = nil
	walkable := map[[2]uint32]bool{}
	for _, grid := range session.template.grids {
		walkable[[2]uint32{grid.row, grid.column}] = grid.walkable && grid.kind != gridBoss // it doesn't stop there
		if grid.walkable {
			setCell(session.cell(grid.row, grid.column), attachNone, 0, 0)
		}
	}
	siren := session.template.champions[0]
	tried := 0
	for at := range walkable {
		middle, goal, around := [2]uint32{at[0] + 1, at[1]}, [2]uint32{at[0] + 2, at[1] + 1}, [2]uint32{at[0], at[1] + 1}
		if !walkable[at] || !walkable[middle] || !walkable[goal] || !walkable[around] || !walkable[[2]uint32{middle[0] + 1, middle[1]}] || !walkable[[2]uint32{around[0] + 1, around[1]}] {
			continue
		}
		tried++
		session.info.AiList = nil
		session.addChampion(at[0], at[1], siren)
		self := session.info.GetAiList()[0]
		fleets := session.info.GetMainGroupList()
		fleets[0].Pos, fleets[1].Pos = cellPos(middle[0], middle[1]), cellPos(goal[0], goal[1])
		setCell(session.cell(middle[0], middle[1]), attachEnemy, session.template.enemies[0].id, cellFlagActive)
		if path := session.chasePath(at, self, nil); len(path) != 0 {
			t.Errorf("from %v, with the battle on %v and the free fleet on %v: %v", at, middle, goal, path)
		}
		setCell(session.cell(middle[0], middle[1]), attachNone, 0, 0)
		fleets[0].Pos = proto.CloneOf(fleets[1].Pos)
		if path := session.chasePath(at, self, nil); len(path) != 2 || path[0] != middle {
			t.Errorf("from %v to %v: %v", at, goal, path)
		}
	}
	if tried == 0 {
		t.Fatal("no place to try it")
	}
}

// TestEngine_Map_ChasePace: played as the client does, a move and the enemy's
// turn after it, a fleet with ai_mov n goes after every n moves, not on the
// ones in between.
func TestEngine_Map_ChasePace(t *testing.T) {
	official(t)
	for period, id := range map[uint32]uint32{2: 1750001, 3: 1210002} {
		template := chapterTemplates[id]
		if template == nil || !template.isAI || !slices.ContainsFunc(template.champions, func(champion uint32) bool { return championPeriod(champion) == period }) {
			t.Logf("no stage with fleets of pace %d", period)
			continue
		}
		session := stageLaidOut(t, id, false)
		session.info.AiList = session.info.AiList[:1]
		session.info.AiList[0].ItemId = proto.Uint32(template.champions[slices.IndexFunc(template.champions, func(champion uint32) bool { return championPeriod(champion) == period })])
		var moved []uint32
		for move := uint32(1); move <= 2*period; move++ {
			session.info.Round = proto.Uint32(session.info.GetRound() + 1) // the move
			reply := opReply(nil)
			// it goes back to its cell for the next one to have somewhere to go
			was := proto.CloneOf(session.info.AiList[0].GetPos())
			if session.chaseFleets(reply); len(reply.GetAiActList()) > 0 {
				moved = append(moved, move)
				session.info.AiList[0].Pos = was
			}
			session.info.Round = proto.Uint32(session.info.GetRound() + 1) // OpEnemyRound
		}
		if !slices.Equal(moved, []uint32{period, 2 * period}) {
			t.Errorf("%d: with pace %d it goes after moves %v", id, period, moved)
		}
	}
}

// TestEngine_Map_CommonFleetsMove: on the stages whose common fleets have a
// pace they come out as AI fleets, one cell for the Siren fleets' two, and
// stand still in Clearing Mode; everywhere else they stay in their cells.
func TestEngine_Map_CommonFleetsMove(t *testing.T) {
	official(t)
	moving := 0
	eachStage(func(id uint32, loop bool, template *chapterTemplate) {
		moves := slices.ContainsFunc(template.enemies, func(enemy weightedExpedition) bool { return template.fleetMoves(enemy.id) })
		if moves && loop {
			t.Errorf("%d: its fleets move in Clearing Mode", id)
		}
		if !moves || template.escortsOf(0) == 0 {
			return
		}
		moving++
		session := stageLaidOut(t, id, loop)
		for _, at := range escortCells(session) {
			if fleet := session.cell(at[0], at[1]).GetItemId(); template.fleetMoves(fleet) {
				t.Errorf("%d: fleet %d, which moves, kept in the cell %v", id, fleet, at)
			}
		}
		common := 0
		for _, champion := range session.info.GetAiList() {
			if slices.ContainsFunc(template.enemies, func(enemy weightedExpedition) bool { return enemy.id == champion.GetItemId() }) {
				common++
				if chaseSteps(champion.GetItemId()) != 1 {
					t.Errorf("%d: common fleet %d goes %d cells", id, champion.GetItemId(), chaseSteps(champion.GetItemId()))
				}
			}
		}
		if common < template.escortsOf(0) {
			t.Errorf("%d: %d common fleets that move (%d)", id, common, template.escortsOf(0))
		}
	})
	if moving < 40 {
		t.Errorf("only %d stages whose common fleets move", moving)
	}
}

// TestEngine_Map_ActsNameTheirStrategy: every act a move brings has its strategy, 0
// for none. The client compares it as it comes, and what doesn't come is nothing to
// it: the fleets the server moved stood still on the screen.
func TestEngine_Map_ActsNameTheirStrategy(t *testing.T) {
	official(t)
	game, cid, fleet := sortieOfTest(t, 101, []uint32{101171, 102051}, 0)
	laid, err := loadChapter(context.Background(), game.DB.Queries, cid)
	if err != nil {
		t.Fatal(err)
	}
	// on a map whose Siren fleets chase, wherever it is open now
	session := stageLaidOut(t, 1750001, false)
	group, at := laid.info.GetMainGroupList()[0], session.info.GetMainGroupList()[0].GetPos()
	group.Pos = proto.CloneOf(at)
	session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{group}
	if err := session.save(context.Background(), game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	acts := 0
	for turn := 0; turn < 40 && acts < 3; turn++ {
		session, err := loadChapter(context.Background(), game.DB.Queries, cid)
		if err != nil {
			t.Fatal(err)
		}
		at := session.info.GetMainGroupList()[0].GetPos()
		ways := slices.DeleteFunc(session.wayOut([2]uint32{at.GetRow(), at.GetColumn()}), func(way [2]uint32) bool { return session.enemyAt(way[0], way[1]) != nil })
		if len(ways) == 0 {
			t.Fatalf("no way out of %v", at)
		}
		to := ways[turn%len(ways)]
		reply := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opMove), GroupId: proto.Uint32(session.info.GetMainGroupList()[0].GetId()), ActArg_1: proto.Uint32(to[0]), ActArg_2: proto.Uint32(to[1])})
		for _, act := range reply.GetAiActList() {
			if acts++; act.StrategyId == nil {
				t.Fatalf("an act from %v without its strategy: %v", act.GetAiPos(), act)
			}
		}
		operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opEnemyRound), GroupId: proto.Uint32(session.info.GetMainGroupList()[0].GetId())})
	}
	if acts == 0 {
		t.Errorf("no fleet moved in 40 turns (the sortie of ships %v)", fleet)
	}
}
