package game

import (
	"context"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// The Grand Capture (chaptercapture.go).

const (
	captureActivity = 30449 // Ink-Stained Steel Sakura's first part, A1 to A4 and C1 to C4
	captureResource = 121   // its Sakura Amulets
	captureA1       = 1210001
	captureA1Points = 30 // [W EN: Ink-Stained Steel Sakura, MapDrops]
)

// beatFlagship sorties to stage and beats its flagship, with the transport's
// chance drawing roll: the last SC_13105.
func beatFlagship(t *testing.T, stage, roll uint32) (*Game, uint32, []uint32, *protobuf.SC_13105) {
	t.Helper()
	official(t)
	openTestActivity(t, captureActivity, 12)
	withVariable(t, &captureRoll, func() uint32 { return roll })
	withVariable(t, &transportDrawnExt, func() bool { return true })
	game, cid, fleet := sortieOfTest(t, stage, []uint32{101171, 102051}, 0)
	return game, cid, fleet, flagshipDown(t, game, cid, fleet)
}

// flagshipDown leaves the sortie with its flagship out and beats it.
func flagshipDown(t *testing.T, game *Game, commanderID uint32, fleet []uint32) *protobuf.SC_13105 {
	t.Helper()
	ctx := context.Background()
	session := sortieNow(t, game, commanderID)
	for _, cell := range session.info.GetCellList() {
		if isEnemyCell(cell) {
			setCell(cell, attachNone, 0, 0)
		}
	}
	session.info.AiList = nil
	session.info.KillCount = proto.Uint32(session.template.bossRefresh)
	session.setMarker(markWaves, uint32(session.template.waves()))
	boss := session.spawnBoss()
	if boss == nil {
		t.Fatal("the flagship didn't come out")
	}
	if err := session.save(ctx, game.DB.Queries, commanderID); err != nil {
		t.Fatal(err)
	}
	return winAt(t, game, commanderID, fleet, [2]uint32{boss.GetPos().GetRow(), boss.GetPos().GetColumn()})
}

func bringsTransport(reply *protobuf.SC_13105) bool {
	return slices.ContainsFunc(reply.GetAiList(), func(fleet *protobuf.CHAPTERCELLINFO_P13) bool { return fleet.GetItemType() == attachTransport })
}

func sortieNow(t *testing.T, game *Game, commanderID uint32) *chapterSession {
	t.Helper()
	session, err := loadChapter(context.Background(), game.DB.Queries, commanderID)
	if err != nil || session == nil {
		t.Fatalf("the sortie: %v, %v", session, err)
	}
	return session
}

// withTransport is the stage with the transport on at and the player's fleets
// on theirs.
func withTransport(t *testing.T, stage uint32, loop bool, at [2]uint32, fleets ...[2]uint32) *chapterSession {
	t.Helper()
	session := stageLaidOut(t, stage, loop)
	session.setMarker(markCapture, 1)
	if !session.beginCapture() {
		t.Fatalf("%d: no transport", stage)
	}
	session.transport().Pos = cellPos(at[0], at[1])
	first := session.info.GetMainGroupList()[0]
	session.info.MainGroupList = nil
	for i, fleet := range fleets {
		group := proto.CloneOf(first)
		group.Id, group.Pos = proto.Uint32(uint32(i+1)), cellPos(fleet[0], fleet[1])
		session.info.MainGroupList = append(session.info.MainGroupList, group)
	}
	return session
}

// transportCell is where the transport is.
func transportCell(session *chapterSession) [2]uint32 {
	at := session.transport().GetPos()
	return [2]uint32{at.GetRow(), at.GetColumn()}
}

// TestEngine_Map_CaptureTables: the stages with a Grand Capture are twelve of Fallen
// Wings and Ink-Stained Steel Sakura's twelve, in both modes, each event with its
// chance, and the transport's cells and exits are sea on their maps.
func TestEngine_Map_CaptureTables(t *testing.T) {
	official(t)
	stages := map[bool]int{} // of Fallen Wings, or not
	for _, id := range slices.Sorted(maps.Keys(captureStages())) {
		fallenWings := id/10000 == 115
		chance, guarantee := uint32(2000), uint32(5)
		if id/10 == 115000 { // its normal mode
			chance, guarantee = 1500, 6
		}
		for _, loop := range []bool{false, true} {
			template := chapterTemplateFor(id, loop)
			if chapterTemplates[id] == nil || template == nil {
				continue
			}
			stages[fallenWings]++
			stage, session := captureStages()[id], &chapterSession{template: template}
			for _, at := range slices.Concat(stage.Born, stage.Escape) {
				if !session.walkableCell(at[0], at[1]) {
					t.Errorf("%d (loop %v): %v isn't sea", id, loop, at)
				}
			}
			if stage.Chance != chance || stage.Guarantee != guarantee || stage.Mines != 2 || len(stage.Born) == 0 || len(stage.Escape) == 0 {
				t.Errorf("%d: %+v", id, stage)
			}
			if unit := captureUnits()[stage.Units[0]]; unit.Every != 2 || len(unit.Moves) != 3 || len(unit.Alert) != 25 {
				t.Errorf("%d: %+v", id, unit)
			}
		}
	}
	if stages[true] != 24 && stages[true] != 0 || stages[false] != 24 { // the client no longer has Fallen Wings' own
		t.Errorf("stages and modes with a Grand Capture: %v, not 24 of each event", stages)
	}
}

// TestEngine_Map_CaptureComes: the transport comes in the answer of the
// flagship's battle, alone on the map with the fleets; a login tells the same
// map, and the flagship doesn't come back.
func TestEngine_Map_CaptureComes(t *testing.T) {
	game, cid, _, reply := beatFlagship(t, captureA1, 1999)
	if len(reply.GetAiList()) != 1 || reply.GetAiList()[0].GetItemType() != attachTransport || reply.GetAiList()[0].GetItemId() != captureA1 || len(reply.GetMapUpdate()) != 0 {
		t.Fatalf("SC_13105: %v", reply)
	}
	session := sortieNow(t, game, cid)
	if at := transportCell(session); !slices.Contains(captureStages()[captureA1].Born, at) || session.occupied(at[0], at[1]) {
		t.Errorf("it came out on %v", at)
	}
	for _, cell := range session.info.GetCellList() {
		if cell.GetItemType() != attachNone {
			t.Errorf("left on the map: %v", cell)
		}
	}
	if session.info.GetModelActCount() != 2 || session.info.GetRound() != 0 || len(session.info.GetSubmarineGroupList()) != 0 {
		t.Errorf("%d mines, round %d, %d submarine fleets", session.info.GetModelActCount(), session.info.GetRound(), len(session.info.GetSubmarineGroupList()))
	}
	for range 2 {
		told, err := currentChapter(context.Background(), game.DB.Queries, cid)
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(told.GetCurrentChapter(), session.info) {
			t.Error("the login tells another map")
		}
	}
	client := fakeClient(cid)
	if err := game.handleChapterBattleResult(client, &protobuf.CS_13106{}); err != nil {
		t.Fatal(err)
	}
	if again := firstOne[*protobuf.SC_13105](t, client, 13105); len(again.GetAiList())+len(again.GetMapUpdate()) != 0 {
		t.Errorf("asked again: %v", again)
	}
}

// TestEngine_Map_CaptureChance: past its chance there is none and the sortie
// ends as always, but for the fifth flagship of the stage, minimum_guarantee.
func TestEngine_Map_CaptureChance(t *testing.T) {
	game, cid, fleet, reply := beatFlagship(t, captureA1, 2000)
	for flagship := 1; ; flagship++ {
		if came := bringsTransport(reply); came != (flagship == 5 || flagship == 10) {
			t.Errorf("flagship %d: the transport came: %v", flagship, came)
		}
		if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRetreat)}); r.GetResult() != 0 || len(r.GetDropList()) != 0 {
			t.Errorf("flagship %d: withdrawing gave %d, %v", flagship, r.GetResult(), r.GetDropList())
		}
		progress, err := chapterProgress(context.Background(), game.DB.Queries, cid, captureA1)
		if err != nil || progress.DefeatCount != uint32(flagship) {
			t.Errorf("flagship %d: %d sorties won (%v)", flagship, progress.DefeatCount, err)
		}
		if flagship == 10 {
			break
		}
		client := fakeClient(cid)
		if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(captureA1), Fleet: &protobuf.FLEET_INFO{
			Id:       proto.Uint32(1),
			MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: fleet}},
		}}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_13102](t, client, 13102); r.GetResult() != 0 {
			t.Fatalf("the sortie was refused: %d", r.GetResult())
		}
		reply = flagshipDown(t, game, cid, fleet)
	}
}

// TestEngine_Map_CaptureNoOtherStage: no other stage draws one, and none does
// with a game that can't show it.
func TestEngine_Map_CaptureNoOtherStage(t *testing.T) {
	official(t)
	openTestActivity(t, captureActivity, 12)
	withVariable(t, &captureRoll, func() uint32 { return 0 })
	for stage, drawn := range map[uint32]bool{102: true, captureA1: false} {
		transportDrawnExt = func() bool { return drawn }
		game, cid, fleet := sortieOfTest(t, stage, []uint32{101171, 102051}, 0)
		if reply := flagshipDown(t, game, cid, fleet); bringsTransport(reply) {
			t.Errorf("%d: %v", stage, reply)
		}
	}
}

// TestEngine_Map_CapturePrize: captured, the flagship's points again; escaped,
// half of them; neither, nothing. Never with the day's first win bonus, and the
// stage counts as won in the three.
func TestEngine_Map_CapturePrize(t *testing.T) {
	for _, c := range []struct {
		name  string
		at    [2]uint32
		mines [][2]uint32
		want  uint32
	}{
		// land on its left, the fleet on its right and a mine above and below
		{"captured", [2]uint32{5, 6}, [][2]uint32{{4, 6}, {6, 6}}, captureA1Points},
		{"escaped", [2]uint32{3, 5}, nil, captureA1Points / 2},
		{"left", [2]uint32{4, 4}, nil, 0},
	} {
		game, cid, _, _ := beatFlagship(t, captureA1, 0)
		session := sortieNow(t, game, cid)
		session.transport().Pos = cellPos(c.at[0], c.at[1])
		session.info.GetMainGroupList()[0].Pos = cellPos(5, 7)
		if err := session.save(context.Background(), game.DB.Queries, cid); err != nil {
			t.Fatal(err)
		}
		for _, mine := range c.mines {
			if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opBarrier), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(mine[0]), ActArg_2: proto.Uint32(mine[1])}); r.GetResult() != 0 || len(r.GetMapUpdate()) != 0 {
				t.Fatalf("%s: a mine on %v: %d, %v", c.name, mine, r.GetResult(), r.GetMapUpdate())
			}
		}
		before := resources(t, game, cid)[captureResource]
		r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRetreat)})
		got := uint32(0)
		for _, drop := range r.GetDropList() {
			if drop.GetType() == dropTypeResource && drop.GetId() == captureResource {
				got += drop.GetNumber()
			}
		}
		if r.GetResult() != 0 || got != c.want || resources(t, game, cid)[captureResource]-before != c.want {
			t.Errorf("%s: result %d, %d points told and %d given, not %d", c.name, r.GetResult(), got, resources(t, game, cid)[captureResource]-before, c.want)
		}
		progress, err := chapterProgress(context.Background(), game.DB.Queries, cid, captureA1)
		if err != nil || progress.DefeatCount != 1 || progress.Progress != 50 {
			t.Errorf("%s: %+v (%v)", c.name, progress, err)
		}
	}
}

// TestEngine_Map_CaptureMines: two mines, on free sea next to the fleet,
// diagonals too, and back; no fleet goes through one nor onto the transport.
func TestEngine_Map_CaptureMines(t *testing.T) {
	official(t)
	session := withTransport(t, captureA1, false, [2]uint32{5, 7}, [2]uint32{5, 9}, [2]uint32{8, 1})
	for _, c := range []struct {
		row, column uint32
		result      uint32
		mines       uint32
	}{
		{5, 7, resultFailed, 2}, // the transport's
		{5, 9, resultFailed, 2}, // the fleet's
		{3, 9, resultFailed, 2}, // two cells away
		{4, 8, 0, 1},            // a diagonal
		{6, 8, 0, 0},
		{4, 9, resultFailed, 0}, // none left
		{4, 8, 0, 1},            // back
		{4, 9, 0, 0},
	} {
		if r := session.layMine(1, c.row, c.column); r.GetResult() != c.result || session.info.GetModelActCount() != c.mines {
			t.Errorf("%d,%d: result %d and %d mines, not %d and %d", c.row, c.column, r.GetResult(), session.info.GetModelActCount(), c.result, c.mines)
		}
	}
	if session.findPath(5, 9, 6, 8) != nil || session.findPath(5, 9, 5, 7) != nil {
		t.Error("a fleet goes onto a mine or the transport")
	}
	if path := session.findPath(5, 9, 4, 8); path == nil || slices.Contains(path, [2]uint32{4, 9}) {
		t.Errorf("around the mines: %v", path)
	}
	plain := stageLaidOut(t, captureA1, false)
	if r := plain.layMine(1, 5, 8); r.GetResult() == 0 {
		t.Error("a mine without a transport")
	}
}

// TestEngine_Map_CaptureMoves: the transport goes a cell with every second
// friendly move; with a fleet nearby always, away from it, and with none half of
// the times.
func TestEngine_Map_CaptureMoves(t *testing.T) {
	official(t)
	turn := func(session *chapterSession) *protobuf.SC_13104 {
		reply := opReply(nil)
		session.info.Round = proto.Uint32(session.info.GetRound() + 1) // the move
		session.moveTransport(reply)
		session.info.Round = proto.Uint32(session.info.GetRound() + 1) // CS_13103's enemy round
		return reply
	}
	// a fleet on its right, land below: away from it, past the exit above
	withVariable(t, &captureRoll, func() uint32 { return captureOdds - 1 })
	session := withTransport(t, captureA1, false, [2]uint32{4, 5}, [2]uint32{4, 6}, [2]uint32{8, 1})
	if r := turn(session); len(r.GetAiActList()) != 0 || transportCell(session) != [2]uint32{4, 5} {
		t.Errorf("it moved with the first move: %v", r.GetAiActList())
	}
	r := turn(session)
	if len(r.GetAiActList()) != 1 || transportCell(session) != [2]uint32{4, 4} {
		t.Fatalf("with the second it went to %v (%v)", transportCell(session), r.GetAiActList())
	}
	act := r.GetAiActList()[0]
	if act.GetAiPos().GetColumn() != 5 || len(act.GetMovePath()) != 1 || act.GetMovePath()[0].GetColumn() != 4 {
		t.Errorf("the act: %v", act)
	}

	// no fleet nearby: ai_arg's 5000
	for roll, moves := range map[uint32]int{4999: 1, 5000: 0} {
		captureRoll = func() uint32 { return roll }
		session = withTransport(t, captureA1, false, [2]uint32{5, 7}, [2]uint32{8, 1})
		turn(session)
		if r := turn(session); len(r.GetAiActList()) != moves {
			t.Errorf("nobody nearby and %d: %v", roll, r.GetAiActList())
		}
	}

	// shut in, it stays; and it doesn't leave the exit it got to
	captureRoll = func() uint32 { return 0 }
	session = withTransport(t, captureA1, false, [2]uint32{5, 6}, [2]uint32{5, 7})
	session.layMine(1, 4, 6)
	session.layMine(1, 6, 6)
	if !session.captured() || session.escaped() {
		t.Fatal("shut in and not captured")
	}
	turn(session)
	if r := turn(session); len(r.GetAiActList()) != 0 {
		t.Errorf("shut in, it moved: %v", r.GetAiActList())
	}
	session = withTransport(t, captureA1, false, [2]uint32{3, 5}, [2]uint32{8, 1})
	turn(session)
	if r := turn(session); len(r.GetAiActList()) != 0 || !session.escaped() || session.captured() {
		t.Errorf("on its exit: %v", r.GetAiActList())
	}
}

// TestEngine_Map_CaptureTurns: by the messages of the game, a move, its enemy
// round and another move, whose answer moves the transport; the map kept says
// where to.
func TestEngine_Map_CaptureTurns(t *testing.T) {
	game, cid, _, _ := beatFlagship(t, captureA1, 0)
	for move := 1; move <= 4; move++ {
		session := sortieNow(t, game, cid)
		if session.captured() || session.escaped() {
			break
		}
		from := transportCell(session)
		group := session.info.GetMainGroupList()[0].GetPos()
		ways := session.wayOut([2]uint32{group.GetRow(), group.GetColumn()})
		way := slices.IndexFunc(ways, func(way [2]uint32) bool { return !session.transportOn(way[0], way[1]) })
		r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opMove), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(ways[way][0]), ActArg_2: proto.Uint32(ways[way][1])})
		to := transportCell(sortieNow(t, game, cid))
		if r.GetResult() != 0 || len(r.GetSubmarineActList()) != 0 {
			t.Fatalf("move %d: %v", move, r)
		}
		if move%2 == 1 {
			if len(r.GetAiActList()) != 0 || to != from {
				t.Errorf("move %d: the transport went from %v to %v", move, from, to)
			}
		} else if len(r.GetAiActList()) != 1 || to == from {
			t.Errorf("move %d: the transport stayed on %v (%v)", move, to, r.GetAiActList())
		} else if path := r.GetAiActList()[0].GetMovePath(); len(path) != 1 || path[0].GetRow() != to[0] || path[0].GetColumn() != to[1] {
			t.Errorf("move %d: told %v and kept %v", move, path, to)
		}
		operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opEnemyRound)})
	}
}

// TestEngine_Map_CaptureEnds: with the player's fleets moving about, on every
// stage the transport ends up out of the map or shut in, never on land, on a
// fleet or stuck.
func TestEngine_Map_CaptureEnds(t *testing.T) {
	official(t)
	most := 0
	for _, id := range slices.Sorted(maps.Keys(captureStages())) {
		if chapterTemplates[id] == nil {
			continue
		}
		for run := range 40 {
			session := stageLaidOut(t, id, run%2 == 1)
			session.setMarker(markCapture, 1)
			session.beginCapture()
			moves := 0
			for ; !session.captured() && !session.escaped() && moves < 2000; moves++ {
				group := session.info.GetMainGroupList()[0]
				ways := session.wayOut([2]uint32{group.GetPos().GetRow(), group.GetPos().GetColumn()})
				ways = slices.DeleteFunc(ways, func(way [2]uint32) bool { return session.transportOn(way[0], way[1]) })
				if len(ways) == 0 {
					break
				}
				to := ways[rand.IntN(len(ways))]
				reply := session.move(group.GetId(), to[0], to[1], encounterOdds{})
				if reply.GetResult() != 0 {
					t.Fatalf("%d: the move to %v was refused", id, to)
				}
				session.moveTransport(reply)
				session.info.Round = proto.Uint32(session.info.GetRound() + 1)
				if at := transportCell(session); !session.walkableCell(at[0], at[1]) || session.occupied(at[0], at[1]) {
					t.Fatalf("%d: the transport is on %v", id, at)
				}
			}
			if moves == 2000 {
				t.Errorf("%d: still on the map after %d moves", id, moves)
			}
			most = max(most, moves)
		}
	}
	t.Logf("the longest: %d moves", most)
}
