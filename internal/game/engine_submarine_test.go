package game

// Tests of the submarine's own turn in attack mode: submarine_act_list in
// OpMove's answer.

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// mapWithSubmarine is 3-4 with a surface fleet and a submarine one (fake
// ships: the pure turn does not read the database), without enemies, and the
// expedition id of the first enemy it had.
func mapWithSubmarine(t *testing.T) (*chapterSession, uint32) {
	t.Helper()
	session := &chapterSession{template: chapterTemplates[304]}
	session.info = newChapter(session.template, sortieFleets{
		main:      []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
		submarine: []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(11), ShipList: []uint32{2}}, shipAmmo: 2}},
	}, 0)
	expedition := uint32(0)
	for _, cell := range session.info.GetCellList() {
		if isEnemyCell(cell) {
			if expedition == 0 {
				expedition = cell.GetItemId()
			}
			setCell(cell, attachNone, 0, 0)
		}
	}
	if expedition == 0 || session.submarineGroup() == nil {
		t.Fatalf("3-4 without enemies (%d) or without a submarine", expedition)
	}
	// the player picked attack mode (the map starts in support)
	session.info.IsSubmarineAutoAttack = proto.Uint32(1)
	return session, expedition
}

// checkMoved checks a move act: it leaves from from, target_pos 9999 (no
// target), at most 2 cells, each a neighbor of the previous one and walkable
// (SubAIAction.applyToFleet refuses the others). Returns where it ends.
func checkMoved(t *testing.T, session *chapterSession, act *protobuf.AI_ACT_P13, from [2]uint32) [2]uint32 {
	t.Helper()
	if act.GetAiPos().GetRow() != from[0] || act.GetAiPos().GetColumn() != from[1] {
		t.Errorf("ai_pos %v, the submarine was at %v", act.GetAiPos(), from)
	}
	if act.GetTargetPos().GetRow() < subNoTarget || act.GetTargetPos().GetColumn() < subNoTarget {
		t.Errorf("move with target_pos %v: the client takes it for an attack", act.GetTargetPos())
	}
	if n := len(act.GetMovePath()); n == 0 || n > subTurnSteps {
		t.Errorf("a move of %d cells", n)
	}
	at := from
	for _, step := range act.GetMovePath() {
		next := [2]uint32{step.GetRow(), step.GetColumn()}
		if absDiff(at[0], next[0])+absDiff(at[1], next[1]) != 1 || !session.walkableCell(next[0], next[1]) {
			t.Errorf("step from %v to %v (not a neighbor or not walkable)", at, next)
		}
		at = next
	}
	return at
}

// TestEngine_Map_SubmarineAttacks: in attack mode the submarine goes toward
// the first enemy in its range (getHuntingRange's order) that is not the
// boss and was not attacked, 2 cells per turn; on standing on it, it attacks
// it (target_pos and map_update with item_data between 300 and 2000) and
// spends one ammunition. Without another target, standing on the attacked
// enemy, it moves one cell to a free one. In support mode, without
// ammunition or with only the boss, it does not hunt.
func TestEngine_Map_SubmarineAttacks(t *testing.T) {
	session, expedition := mapWithSubmarine(t)
	sub := session.submarineGroup()
	start := [2]uint32{sub.GetStartPos().GetRow(), sub.GetStartPos().GetColumn()}
	kind := submarineOfTest(t)
	hunter := subHunter{cells: huntingRangeCells(db.Ship{TemplateID: kind}, len(shipStatistics[kind].HuntingRange), sub.GetStartPos()), power: 2500, level: 100}

	// the target: the cell of the range farthest on foot (at least 3 steps if there is one)
	var blank [2]uint32
	far := 0
	for _, c := range hunter.cells {
		theCell := [2]uint32{uint32(c[0]), uint32(c[1])}
		if c[0] < 0 || c[1] < 0 || session.cell(theCell[0], theCell[1]) == nil || session.occupied(theCell[0], theCell[1]) {
			continue
		}
		if n := len(session.submarinePath(start, theCell)); n > far && n <= 4 {
			blank, far = theCell, n
		}
	}
	if far < 2 {
		t.Fatalf("range of %d cells without one at 2 steps or more", len(hunter.cells))
	}
	setCell(session.cell(blank[0], blank[1]), attachEnemy, expedition, cellFlagActive)
	ammo := sub.GetBullet()

	at := start
	attacked := false
	for turn := 1; turn <= (far+1)/2 && !attacked; turn++ {
		acts := session.subTurn(hunter, func(int) int { return 0 })
		if len(acts) == 0 {
			t.Fatalf("turn %d: the submarine did nothing (target %v at %d steps)", turn, blank, far)
		}
		for _, act := range acts {
			if len(act.GetMovePath()) > 0 {
				at = checkMoved(t, session, act, at)
				continue
			}
			attacked = true
			if act.GetTargetPos().GetRow() != blank[0] || act.GetTargetPos().GetColumn() != blank[1] || at != blank {
				t.Errorf("attack on %v from %v, the target %v", act.GetTargetPos(), at, blank)
			}
			if len(act.GetMapUpdate()) != 1 {
				t.Fatalf("attack with %d cells in map_update", len(act.GetMapUpdate()))
			}
			datum := act.GetMapUpdate()[0].GetItemData()
			if datum < subStrikeMinRate || datum > subStrikeMaxRate || datum != session.cell(blank[0], blank[1]).GetItemData() {
				t.Errorf("item_data %d (the cell keeps %d), between %d and %d", datum, session.cell(blank[0], blank[1]).GetItemData(), subStrikeMinRate, subStrikeMaxRate)
			}
		}
	}
	if !attacked {
		t.Fatalf("in %d turns it did not attack the target at %d steps", (far+1)/2, far)
	}
	if sub.GetBullet() != ammo-1 || sub.GetPos().GetRow() != blank[0] || sub.GetPos().GetColumn() != blank[1] {
		t.Errorf("after the attack: ammunition %d (before %d), pos %v", sub.GetBullet(), ammo, sub.GetPos())
	}

	// on the attacked enemy and without another target: one cell to a free one
	acts := session.subTurn(hunter, func(int) int { return 0 })
	if len(acts) != 1 || len(acts[0].GetMovePath()) != 1 {
		t.Fatalf("on the attacked enemy: %v", acts)
	}
	at = checkMoved(t, session, acts[0], at)
	if session.subOverlaps(at) {
		t.Errorf("it moved to %v, which also overlaps", at)
	}
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) != 0 {
		t.Errorf("without a target or overlap it moved: %v", acts)
	}

	// another target: the boss is not hunted; in support mode or without ammunition, nothing
	other := start
	if other == at {
		other = blank
	}
	theCell2 := session.cell(other[0], other[1])
	setCell(theCell2, attachBoss, expedition, cellFlagActive)
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) != 0 {
		t.Errorf("hunted the boss: %v", acts)
	}
	setCell(theCell2, attachEnemy, expedition, cellFlagActive)
	session.info.IsSubmarineAutoAttack = proto.Uint32(0)
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) != 0 {
		t.Errorf("in support mode it moved: %v", acts)
	}
	session.info.IsSubmarineAutoAttack = proto.Uint32(1)
	sub.Bullet = proto.Uint32(0)
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) != 0 {
		t.Errorf("without ammunition it hunted: %v", acts)
	}
	sub.Bullet = proto.Uint32(1)
	if acts := session.subTurn(hunter, func(int) int { return 0 }); len(acts) == 0 {
		t.Errorf("with ammunition it did not go to the new target %v", other)
	}
}

// TestEngine_Map_SubmarineDamage: the attack's damage on the map is
// 0.15·√power + 0.25·(average level − enemy level) %, between 3 and 20 (EN
// wiki, Combat § Attack Mode), in ten-thousandths of item_data.
func TestEngine_Map_SubmarineDamage(t *testing.T) {
	cases := []struct {
		hunter   subHunter
		theLevel uint32
		want     uint32
	}{
		{subHunter{power: 10000, level: 100}, 100, 1500},
		{subHunter{power: 10000, level: 100}, 80, 2000},
		{subHunter{power: 1, level: 1}, 120, 300},
		{subHunter{power: 2500, level: 90}, 70, 1250},
	}
	for _, c := range cases {
		if got := subStrikeRate(c.hunter, c.theLevel); got != c.want {
			t.Errorf("power %.0f, level %.0f against %d: %d, the wiki %d", c.hunter.power, c.hunter.level, c.theLevel, got, c.want)
		}
	}
}

// TestEngine_Map_SubmarineInOpMove: a real sortie to 3-4 with a submarine;
// with an enemy in its range, the surface fleet's OpMove brings
// submarine_act_list from the submarine's cell, and the saved state reflects
// it; readSubHunter reads the range of its first ship.
func TestEngine_Map_SubmarineInOpMove(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 4, 12, 0))
	var fleet []uint32
	var submarine uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		fleet = append(fleet, ship.GetId())
		if ship, err = tx.AddShip(submarineOfTest(t)); err != nil {
			return err
		}
		submarine = ship.GetId()
		return tx.AddResource(ResourceOil, 5000)
	})
	client := fakeClient(c.ID)
	if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(304), Fleet: &protobuf.FLEET_INFO{
		Id:            proto.Uint32(1),
		MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: fleet}},
		SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{submarine}}},
	}}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_13102](t, client, 13102); r.GetResult() != 0 || r.GetCurrentChapter().GetIsSubmarineAutoAttack() != 0 {
		t.Fatalf("sortie: %d, mode %d", r.GetResult(), r.GetCurrentChapter().GetIsSubmarineAutoAttack())
	}
	ctx := context.Background()
	session, _ := loadChapter(ctx, game.DB.Queries, c.ID)
	// it starts in support (the game's default mode); the player picks attack
	session.info.IsSubmarineAutoAttack = proto.Uint32(1)
	sub := session.submarineGroup()
	hunter, err := readSubHunter(ctx, game.DB.Queries, c.ID, sub)
	if err != nil {
		t.Fatal(err)
	}
	ships, _ := shipsByID(ctx, game.DB.Queries, c.ID, []uint32{submarine})
	theShip := ships[submarine]
	if want := huntingRangeCells(theShip, shipHuntingLv(theShip, nil, make([]uint32, shipEquipSlots), 1), sub.GetStartPos()); len(hunter.cells) != len(want) || hunter.level != float64(theShip.Level) || hunter.power <= 0 {
		t.Errorf("readSubHunter: %d cells (the client %d), level %.0f, power %.0f", len(hunter.cells), len(want), hunter.level, hunter.power)
	}
	// a single enemy, in range and off the submarine's cell
	start := [2]uint32{sub.GetPos().GetRow(), sub.GetPos().GetColumn()}
	expedition := uint32(0)
	for _, cell := range session.info.GetCellList() {
		if isEnemyCell(cell) {
			expedition = cell.GetItemId()
			setCell(cell, attachNone, 0, 0)
		}
	}
	placed := false
	for _, cc := range hunter.cells {
		theCell := [2]uint32{uint32(cc[0]), uint32(cc[1])}
		if cc[0] < 0 || cc[1] < 0 || theCell == start || session.occupied(theCell[0], theCell[1]) || session.cell(theCell[0], theCell[1]) == nil || session.submarinePath(start, theCell) == nil {
			continue
		}
		setCell(session.cell(theCell[0], theCell[1]), attachEnemy, expedition, cellFlagActive)
		placed = true
		break
	}
	// the surface fleet goes to a free neighboring cell
	main := session.info.GetMainGroupList()[0]
	var destination [2]uint32
	for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		theCell := [2]uint32{uint32(int(main.GetPos().GetRow()) + d[0]), uint32(int(main.GetPos().GetColumn()) + d[1])}
		if cell := session.cell(theCell[0], theCell[1]); cell != nil && session.walkableCell(theCell[0], theCell[1]) && cell.GetItemType() == attachNone && theCell != start {
			destination = theCell
			break
		}
	}
	if !placed || destination == ([2]uint32{}) {
		t.Fatalf("the map could not be built: enemy %v, destination %v", placed, destination)
	}
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	r := operation(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opMove), GroupId: proto.Uint32(main.GetId()), ActArg_1: proto.Uint32(destination[0]), ActArg_2: proto.Uint32(destination[1])})
	if r.GetResult() != 0 {
		t.Fatalf("OpMove: %d", r.GetResult())
	}
	acts := r.GetSubmarineActList()
	if len(acts) == 0 || acts[0].GetAiPos().GetRow() != start[0] || acts[0].GetAiPos().GetColumn() != start[1] {
		t.Fatalf("submarine_act_list %v, the submarine at %v", acts, start)
	}
	saved, _ := loadChapter(ctx, game.DB.Queries, c.ID)
	if g := saved.submarineGroup(); g.GetPos().GetRow() == start[0] && g.GetPos().GetColumn() == start[1] && len(acts[0].GetMovePath()) > 0 {
		t.Errorf("the submarine moved in the answer but was saved at %v", g.GetPos())
	}

	// in support mode (OpSubState 0) there is no turn
	if r := operation(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opSubState), ActArg_1: proto.Uint32(0)}); r.GetResult() != 0 {
		t.Fatalf("OpSubState: %d", r.GetResult())
	}
	r = operation(t, game, c.ID, &protobuf.CS_13103{Act: proto.Uint32(opMove), GroupId: proto.Uint32(main.GetId()), ActArg_1: proto.Uint32(main.GetPos().GetRow()), ActArg_2: proto.Uint32(main.GetPos().GetColumn())})
	if r.GetResult() == 0 && len(r.GetSubmarineActList()) != 0 {
		t.Errorf("in support mode: submarine_act_list %v", r.GetSubmarineActList())
	}
}

// TestEngine_Map_SubmarineStaysInItsZone (a play report: "the submarine
// leaves its control zone"): standing on an enemy it already attacked,
// without another target, the submarine moves one cell, but only to one in
// its range (the one the game draws around start_pos); before it went to
// any free neighbor and, turn after turn, drifted away. And the map starts
// in support mode, the game's default.
func TestEngine_Map_SubmarineStaysInItsZone(t *testing.T) {
	if newChapter(chapterTemplates[304], sortieFleets{}, 0).GetIsSubmarineAutoAttack() != 0 {
		t.Error("the map starts in attack mode")
	}
	session, expedition := mapWithSubmarine(t)
	for _, cell := range session.info.GetCellList() {
		if isEnemyCell(cell) {
			setCell(cell, attachNone, 0, 0)
		}
	}
	sub := session.submarineGroup()
	kind := submarineOfTest(t)
	hunter := subHunter{cells: huntingRangeCells(db.Ship{TemplateID: kind}, 1, sub.GetStartPos()), power: 2500, level: 100}
	radio := map[[2]uint32]bool{}
	for _, c := range hunter.cells {
		if c[0] >= 0 && c[1] >= 0 {
			radio[[2]uint32{uint32(c[0]), uint32(c[1])}] = true
		}
	}
	tested := 0
	for theCell := range radio {
		cell := session.cell(theCell[0], theCell[1])
		if cell == nil || !session.walkableCell(theCell[0], theCell[1]) || session.occupied(theCell[0], theCell[1]) {
			continue
		}
		outside := false
		for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			v := [2]uint32{uint32(int(theCell[0]) + d[0]), uint32(int(theCell[1]) + d[1])}
			if session.walkableCell(v[0], v[1]) && !radio[v] && !session.occupied(v[0], v[1]) {
				outside = true
			}
		}
		if !outside {
			continue
		}
		setCell(cell, attachEnemy, expedition, cellFlagActive)
		cell.ItemData = proto.Uint32(500)
		for pick := 0; pick < 4; pick++ {
			sub.Pos = cellPos(theCell[0], theCell[1])
			session.subTurn(hunter, func(n int) int { return pick % n })
			if at := [2]uint32{sub.GetPos().GetRow(), sub.GetPos().GetColumn()}; !radio[at] && at != theCell {
				t.Errorf("from %v it moved to %v, out of its range", theCell, at)
			}
		}
		setCell(cell, attachNone, 0, 0)
		tested++
	}
	if tested == 0 {
		t.Skip("no cell on the range's edge with a free neighbor outside")
	}
}
