package game

// The event's loaned ship (type 15).

import (
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// loanOfTest opens 50832 (Musashi-chan, config_id 305171, the client's) and
// leaves it as it was at the end; npcLoans stays empty.
func loanOfTest(t *testing.T) activityConfig {
	t.Helper()
	const act = 50832
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeNpcCollection || old.ConfigID != 305171 {
		t.Fatalf("50832: %+v, the client says type 15 and config_id 305171", old)
	}
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeNpcCollection, ConfigID: 305171, Time: gamedata.Window{Always: true}}
	t.Cleanup(func() {
		activityConfigs[act] = old
		npcLoans.Clear()
	})
	return activityConfigs[act]
}

// loan sends the game's CS_11202 cmd 1 and returns the answer and the new
// ship (SC_12042).
func loan(t *testing.T, game *Game, commanderID uint32) (*protobuf.SC_11203, *protobuf.SHIPINFO) {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(50832), Cmd: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_11203](t, client, 11203)
	var ship *protobuf.SHIPINFO
	for _, e := range sentPackets(t, client) {
		if push, ok := e.Msg.(*protobuf.SC_12042); ok && len(push.GetShipList()) > 0 {
			ship = push.GetShipList()[0]
		}
	}
	return reply, ship
}

// shipsOf counts the commander's ships of a template.
func shipsOf(t *testing.T, game *Game, commanderID, template uint32) []db.Ship {
	t.Helper()
	ships, err := game.DB.ListShipsByCommander(t.Context(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	var out []db.Ship
	for _, s := range ships {
		if s.TemplateID == template {
			out = append(out, s)
		}
	}
	return out
}

// TestEngine_NPC_Loan: cmd 1 loans 305171 with activity_npc 50832 (in
// SC_12042 and in every SHIPINFO afterwards), leaves data1 1 and data2 the
// ship, and does not loan twice [client: fetchnpcshipactivitycommand.lua,
// bayproxy.lua].
func TestEngine_NPC_Loan(t *testing.T) {
	config := loanOfTest(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	reply, ship := loan(t, game, c.ID)
	if reply.GetResult() != 0 || len(reply.GetAwardList()) != 1 || reply.GetAwardList()[0].GetId() != 305171 {
		t.Fatalf("cmd 1: result %d, award_list %v", reply.GetResult(), reply.GetAwardList())
	}
	if ship == nil || ship.GetTemplateId() != 305171 || ship.GetActivityNpc() != 50832 {
		t.Fatalf("SC_12042: %v, expected 305171 with activity_npc 50832", ship)
	}
	state, err := activityState(t.Context(), game.DB.Queries, c.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != 1 || state.Data2 != ship.GetId() {
		t.Errorf("data1 %d data2 %d, the game sets 1 and ship %d", state.Data1, state.Data2, ship.GetId())
	}
	ships := shipsOf(t, game, c.ID, 305171)
	if len(ships) != 1 || shipInfo(ships[0]).GetActivityNpc() != 50832 {
		t.Errorf("the loaned ship's SHIPINFO without the mark: %v", ships)
	}
	if again, _ := loan(t, game, c.ID); again.GetResult() == 0 || len(shipsOf(t, game, c.ID, 305171)) != 1 {
		t.Error("loaned twice")
	}
}

// TestEngine_NPC_EndOfEvent: logging in with the event over, the loaned ship
// leaves (and the fleets too); while it runs, it stays marked.
func TestEngine_NPC_EndOfEvent(t *testing.T) {
	config := loanOfTest(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	_, ship := loan(t, game, c.ID)
	npcLoans.Clear() // a server restart: the mark is loaded on login
	if err := game.syncNpcLoans(t.Context(), c.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if npcLoanOf(c.ID, ship.GetId()) != 50832 {
		t.Fatal("logging in with the event open, the loaned ship was not marked")
	}
	activityConfigs[config.ID] = activityConfig{ID: config.ID, Type: config.Type, ConfigID: config.ConfigID, Time: gamedata.Window{Start: time.Unix(1, 0), End: time.Unix(2, 0)}}
	if err := game.syncNpcLoans(t.Context(), c.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := shipsOf(t, game, c.ID, 305171); len(got) != 0 || npcLoanOf(c.ID, ship.GetId()) != 0 {
		t.Errorf("with the event over %v are left (mark %d)", got, npcLoanOf(c.ID, ship.GetId()))
	}
}

// TestEngine_NPC_Gift: 50832's virtual item 17 (66022) makes the loaned ship
// one's own (without another copy); before a loan it gives the ship [client:
// drop.lua TransCase virtual_type 17].
func TestEngine_NPC_Gift(t *testing.T) {
	if npcGiftItems()[66022] != 50832 {
		t.Fatalf("66022 -> %d, the client ties it to 50832", npcGiftItems()[66022])
	}
	loanOfTest(t)
	game := newGame(t)
	gift := func(commanderID uint32) {
		inTx(t, game, commanderID, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(66022), Number: proto.Uint32(1)}})
		})
	}
	c := newTestCommander(t, game.DB, dayShop)
	_, ship := loan(t, game, c.ID)
	gift(c.ID)
	ships := shipsOf(t, game, c.ID, 305171)
	if len(ships) != 1 || ships[0].ID != ship.GetId() || shipInfo(ships[0]).GetActivityNpc() != 0 {
		t.Errorf("after the gift: %v (mark %d), expected the same ship, owned", ships, npcLoanOf(c.ID, ship.GetId()))
	}
	other := newTestCommander(t, game.DB, dayShop)
	gift(other.ID)
	if ships := shipsOf(t, game, other.ID, 305171); len(ships) != 1 || shipInfo(ships[0]).GetActivityNpc() != 0 {
		t.Errorf("gift without a loan: %v, expected an owned ship", ships)
	}
}

// groupArchived is a group's Archive entry, if present.
func groupArchived(t *testing.T, game *Game, commanderID, group uint32) (db.CommanderShipGroup, bool) {
	t.Helper()
	groups, err := game.DB.ListShipGroups(t.Context(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.GroupID == group {
			return g, true
		}
	}
	return db.CommanderShipGroup{}, false
}

// TestEngine_NPC_OutsideTheArchive: a loaned ship does not enter the Archive
// nor count in what comes out of it (the entries medal, the Fleet Technology
// points): not on loaning it, not on leveling up, not on building the
// Archive from all the ships after a server restart, which is the first
// thing a login does. When it becomes one's own it enters with what it
// reached on loan and notifies the entries medal [client: bayproxy.lua
// addShip and updateShip, without flushCollection with isActivityNpc;
// drop.lua AddItemCase DROP_TYPE_OPERATION, with flushCollection after
// unlockActivityNpc(0)].
func TestEngine_NPC_OutsideTheArchive(t *testing.T) {
	loanOfTest(t)
	const group = 30517
	if shipGroup(305171) != group || !archiveGroups[group] {
		t.Fatalf("305171: group %d (in the Archive: %v), expected %d in the Archive", shipGroup(305171), archiveGroups[shipGroup(305171)], group)
	}
	ctx := t.Context()
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	logins := func() int64 {
		n, err := game.DB.CountShipGroups(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := logins()
	pointsBefore, err := techPoints(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}

	_, theShip := loan(t, game, c.ID)
	if theShip == nil || theShip.GetActivityNpc() != 50832 {
		t.Fatalf("the loaned ship without its mark: %v", theShip)
	}
	if _, this := groupArchived(t, game, c.ID, group); this || logins() != before {
		t.Fatalf("on loaning it group %d entered the Archive (%d entries, there were %d)", group, logins(), before)
	}

	// it levels up and gains affinity while on loan, as a battle leaves it
	ship := shipsOf(t, game, c.ID, 305171)[0]
	ship.Level, ship.Intimacy = 30, 6000
	inTx(t, game, c.ID, func(tx *Tx) error { return saveShipBattleState(tx, ship) })
	if _, this := groupArchived(t, game, c.ID, group); this {
		t.Fatal("a battle put the loaned ship in the Archive")
	}
	// a server restart: what is saved is enough to leave it out
	npcLoans.Clear()
	if err := raiseShipGroups(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, this := groupArchived(t, game, c.ID, group); this {
		t.Fatal("after a restart, building the Archive from the ships put the loaned ship in")
	}
	if npcLoanOf(c.ID, ship.ID) != 50832 {
		t.Error("building the Archive did not leave the loaned ship marked")
	}
	points, err := techPoints(ctx, game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(points, pointsBefore) {
		t.Errorf("the Fleet Technology points changed with a loaned ship: %v, before %v", points, pointsBefore)
	}
	// a panel edit does not either, even if the commander has not logged in
	npcLoans.Clear()
	if _, err := game.AdminWrite(ctx, c.ID, func(tx *Tx) error {
		_, err := raiseShipGroup(ctx, tx.Queries, ship)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, this := groupArchived(t, game, c.ID, group); this {
		t.Fatal("an edit put the loaned ship in the Archive")
	}

	// the gift makes it one's own: it enters with the level it has
	tx, _ := inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(66022), Number: proto.Uint32(1)}})
	})
	login, this := groupArchived(t, game, c.ID, group)
	if !this || login.LvMax != 30 || logins() != before+1 {
		t.Fatalf("owned: entry %+v (present: %v), %d entries; expected level 30 and one entry more than %d", login, this, logins(), before)
	}
	notified := false
	for _, push := range tx.pushes {
		if medals, ok := push.(*protobuf.SC_17002); ok {
			for _, info := range medals.GetProgressList() {
				if info.GetProgress() == uint32(before+1) {
					notified = true
				}
			}
		}
	}
	if !notified {
		t.Errorf("the new entry did not notify the Archive entries medal: %v", tx.pushes)
	}
}

// TestEngine_NPC_PrizeKeepsTheLent: the ship drop of the lent ship makes the
// lent one the commander's own and gives no other copy, and the prize is
// answered as the client's unlock of that ship (DROP_TYPE_OPERATION), which
// also enters it in its Archive. The next ones are copies [wiki JP, event
// 521: Shizuku joins with the 7th mission, the 8th to 10th give more of her;
// wiki CN: the reward turns the temporary character into a permanent one].
func TestEngine_NPC_PrizeKeepsTheLent(t *testing.T) {
	loanOfTest(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	_, ship := loan(t, game, c.ID)
	mark := func() uint32 { return npcLoanOf(c.ID, ship.GetId()) }
	grant := func(drops []*protobuf.DROPINFO) *Tx {
		tx, _ := inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
		return tx
	}
	// two in one prize, which no table has: two copies, and the loan goes on
	drops := configDrops([][]uint32{{dropTypeShip, 305171, 2}})
	grant(drops)
	if n := len(shipsOf(t, game, c.ID, 305171)); n != 3 || mark() != 50832 || drops[0].GetType() != dropTypeShip || drops[0].GetNumber() != 2 {
		t.Errorf("a prize of two copies: %d ships, mark %d, answered %v; the lent one and two copies were expected", n, mark(), drops[0])
	}

	other := newTestCommander(t, game.DB, dayShop)
	c, ship = other, nil
	_, ship = loan(t, game, c.ID)
	drops = configDrops([][]uint32{{dropTypeShip, 305171, 1}})
	tx := grant(drops)
	if n := len(shipsOf(t, game, c.ID, 305171)); n != 1 || mark() != 0 || len(tx.pushesAfterReply) != 0 || len(tx.newShips) != 0 {
		t.Errorf("the prize: %d ships, mark %d, %d notices, %d new ships; one, unmarked, and nothing besides the prize were expected", n, mark(), len(tx.pushesAfterReply), len(tx.newShips))
	}
	if got, want := [3]uint32{drops[0].GetType(), drops[0].GetId(), drops[0].GetNumber()}, [3]uint32{10, 3, ship.GetId()}; got != want {
		t.Errorf("the prize is answered as %v, the client's unlock of the lent ship is %v", got, want)
	}
	if _, archived := groupArchived(t, game, c.ID, shipGroup(305171)); !archived {
		t.Error("the ship is owned now and its group did not enter the Archive")
	}
	// the event's further ones
	drops = configDrops([][]uint32{{dropTypeShip, 305171, 1}})
	if tx := grant(drops); len(shipsOf(t, game, c.ID, 305171)) != 2 || len(tx.newShips) != 1 || drops[0].GetType() != dropTypeShip {
		t.Errorf("the next one: %d ships, %d new, answered %v; a copy was expected", len(shipsOf(t, game, c.ID, 305171)), len(tx.newShips), drops[0])
	}
	// a mail's drops are merged once given: the ship an operation names isn't an amount
	merged := mergeDrops([]*protobuf.DROPINFO{dropInfo(10, 3, 7), dropInfo(10, 3, 9)})
	if len(merged) != 2 || merged[0].GetNumber() != 7 || merged[1].GetNumber() != 9 {
		t.Errorf("two unlocked ships merged into %v", merged)
	}
}

// TestEngine_NPC_CopyFromBefore: a commander whose event already gave the
// copy apart, before the prize kept the lent ship, doesn't lose the lent one
// at the event's end: the login makes it its own, and takes nothing. A copy
// owned from before the loan says nothing of the event's prize.
func TestEngine_NPC_CopyFromBefore(t *testing.T) {
	for _, before := range []bool{false, true} {
		config := loanOfTest(t)
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		addCopy := func() {
			inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.AddShip(305171); return err })
		}
		if before {
			addCopy()
		}
		_, ship := loan(t, game, c.ID)
		if !before {
			addCopy()
		}
		npcLoans.Clear()
		activityConfigs[config.ID] = activityConfig{ID: config.ID, Type: config.Type, ConfigID: config.ConfigID, Time: gamedata.Window{Start: time.Unix(1, 0), End: time.Unix(2, 0)}}
		for range 2 { // and the next login changes nothing more
			if err := game.syncNpcLoans(t.Context(), c.ID, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		ships := shipsOf(t, game, c.ID, 305171)
		kept := slices.ContainsFunc(ships, func(s db.Ship) bool { return s.ID == ship.GetId() })
		if kept == before || npcLoanOf(c.ID, ship.GetId()) != 0 || len(ships) != map[bool]int{false: 2, true: 1}[before] {
			t.Errorf("copy from before the loan %v: the lent ship stays %v, %d ships, mark %d", before, kept, len(ships), npcLoanOf(c.ID, ship.GetId()))
		}
	}
}

// TestEngine_NPC_CopyBuiltApart: a copy the commander gets by itself while the ship
// is lent doesn't make the lent one its own: she leaves as her event ends.
func TestEngine_NPC_CopyBuiltApart(t *testing.T) {
	config := loanOfTest(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	if err := game.syncNpcLoans(t.Context(), c.ID, time.Now().Add(-time.Hour)); err != nil { // an earlier login
		t.Fatal(err)
	}
	_, ship := loan(t, game, c.ID)
	inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.AddShip(305171); return err })
	npcLoans.Clear()
	activityConfigs[config.ID] = activityConfig{ID: config.ID, Type: config.Type, ConfigID: config.ConfigID, Time: gamedata.Window{Start: time.Unix(1, 0), End: time.Unix(2, 0)}}
	if err := game.syncNpcLoans(t.Context(), c.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if ships := shipsOf(t, game, c.ID, 305171); len(ships) != 1 || ships[0].ID == ship.GetId() {
		t.Errorf("%d ships stay, want the built one alone (the lent one is %d)", len(ships), ship.GetId())
	}
}

// TestEngine_NPC_LoanMovesItsMissions: the missions of the event on the lent
// ship's level and stars ("Get Musashi-chan to Level 10") count the ship as
// it comes, as the next login does: the game showed them at 0 until then.
func TestEngine_NPC_LoanMovesItsMissions(t *testing.T) {
	loanOfTest(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	want := map[uint32]int{25581: 1, 25589: int(shipTemplates[305171].Star)}
	for task := range want {
		startTask(t, game, c.ID, task)
	}
	client := fakeClient(c.ID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(50832), Cmd: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	var pushes []proto.Message
	for _, packet := range sentPackets(t, client) {
		if push, ok := packet.Msg.(*protobuf.SC_20002); ok {
			pushes = append(pushes, push)
		}
	}
	for task, progress := range want {
		if got := taskPushed(pushes, task); got != progress {
			t.Errorf("the ship lent, mission %d (%d) is told at %d, %d was expected", task, taskConfigs[task].SubType, got, progress)
		}
	}
}
