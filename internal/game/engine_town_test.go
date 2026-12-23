package game

// The Springtide Inn (type 135).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openInn opens 50434 during the test, started three hours ago.
func openInn(t *testing.T) activityConfig {
	t.Helper()
	const act = 50434
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeTown2 {
		t.Fatalf("50434: %+v, the client says type 135", old)
	}
	start := time.Now().Add(-3 * time.Hour)
	open := old
	open.Time = gamedata.Window{Start: start, End: start.Add(30 * day)}
	activityConfigs[act] = open
	t.Cleanup(func() { activityConfigs[act] = old })
	return open
}

// operateInn sends a CS_11202 to the inn.
func operateInn(t *testing.T, game *Game, commanderID uint32, req *protobuf.CS_11202) *protobuf.SC_11203 {
	t.Helper()
	req.ActivityId = proto.Uint32(50434)
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, req); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_11203](t, client, 11203)
}

func innOf(t *testing.T, game *Game, commanderID uint32, config activityConfig) townState {
	t.Helper()
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	return townStateOf(config, lists[config.ID], tables.places)
}

// TestOracle_Town_Level: the inn's level is TownActivity2:TownLevel (copied
// step by step), with its edges: the first level whose level_up_gold sum
// does not reach the gold earned; past the last, one more; exactly at the
// last, 0.
func TestOracle_Town_Level(t *testing.T) {
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	town := tables.configs[50434]
	client := func(gold uint64) uint32 {
		var list []uint64
		adds := uint64(0)
		for _, g := range town.LevelUpGold {
			adds += g
			list = append(list, adds)
		}
		level, i := uint32(0), 0
		for {
			if gold < list[i] {
				level = uint32(i + 1)
				break
			} else if i+1 < len(list) {
				i++
			} else {
				break
			}
		}
		if gold > list[len(list)-1] {
			level = uint32(len(list) + 1)
		}
		return level
	}
	total := uint64(0)
	for _, g := range town.LevelUpGold {
		total += g
	}
	for _, gold := range []uint64{0, 7999, 8000, 23999, 24000, 1_000_000, total - 1, total, total + 1, 99_999_999_999} {
		if got, want := town.townLevel(gold), client(gold); got != want {
			t.Errorf("gold %d: level %d, the client says %d", gold, got, want)
		}
	}
}

// TestOracle_Town_Production: a place produces type_param per second from
// its start up to gold_time_limit (6 h; TownWorkplace2:OnStartTime); the
// usable gold is the stored one up to the storage's cap (GetTotalGold).
func TestOracle_Town_Production(t *testing.T) {
	tables, err := townTables()
	if err != nil {
		t.Fatal(err)
	}
	town, rows := tables.configs[50434], tables.places
	now := time.Now()
	s := townState{places: map[uint32]uint32{1: 2, 2: 21}, starts: map[uint32]uint32{1: uint32(now.Add(-10 * time.Hour).Unix())}, stored: 50000}
	if got := s.produced(1, town, rows, now); got != 100*21600 {
		t.Errorf("10 h of restaurant 2: %d (100 × 21,600, the 6 h cap)", got)
	}
	s.starts[1] = uint32(now.Add(-time.Hour).Unix())
	if got := s.produced(1, town, rows, now); got != 100*3600 {
		t.Errorf("1 h: %d (360.000)", got)
	}
	if got := s.usable(rows); got != 20000 {
		t.Errorf("usable with 50,000 stored and storage 1: %d (20,000)", got)
	}
}

// TestEngine_Town_Inn: a new commander has each place at its first level;
// the event gold that drops adds to the stored and to the earned; upgrading
// asks for the inn's level and pays the row's cost; a place produces
// type_param per second up to 6 h and collecting it gives its gold in
// award_list; with the storage full it is not collected; the hall opens
// spots for ships; the bubbles are counted per hour, and three give 3000,
// 2700 and 2400 gold.
func TestEngine_Town_Inn(t *testing.T) {
	official(t)
	const goldOfThreeBubbles = 3000 + 2700 + 2400
	config := openInn(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	s := innOf(t, game, c.ID, config)
	if len(s.places) != 6 || s.places[1] != 1 || s.places[2] != 21 || s.places[3] != 36 {
		t.Fatalf("new commander: places %v (6, the first level of each group)", s.places)
	}
	list, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetActivityList() {
		if info.GetId() == 50434 && (len(info.GetDate1KeyValueList()) != 5 || len(info.GetDate1KeyValueList()[0].GetValueList()) != 6) {
			t.Errorf("SC_11200: %v (lists 1 to 5, the 6 places in 1)", info.GetDate1KeyValueList())
		}
	}
	if r := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(1)}); r.GetResult() == 0 {
		t.Error("upgraded without gold")
	}
	// with gold to pay but the inn at level 1 (5000 earned): restaurant 2 asks
	// for level 2
	level1 := innOf(t, game, c.ID, config)
	level1.places[1], level1.stored, level1.earned = 2, 5000, 5000
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.saveTown(config, level1) })
	if r := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(2)}); r.GetResult() == 0 {
		t.Error("upgraded with the inn at a level below the row's")
	}
	level1.places[1], level1.stored, level1.earned = 1, 0, 0
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.saveTown(config, level1) })
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 66011, 10000}})) })
	if s := innOf(t, game, c.ID, config); s.stored != 10000 || s.earned != 10000 {
		t.Fatalf("10000 gold: stored %d earned %d", s.stored, s.earned)
	}
	if r := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(2)}); r.GetResult() == 0 {
		t.Error("upgraded a level it does not have")
	}
	upgrade := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(1)})
	if upgrade.GetResult() != 0 || len(upgrade.GetNumber()) != 1 {
		t.Fatalf("upgrading the restaurant: result %d number %v", upgrade.GetResult(), upgrade.GetNumber())
	}
	if s := innOf(t, game, c.ID, config); s.places[1] != 2 || s.stored != 9000 {
		t.Errorf("after upgrading: place %d stored %d (2 and 9000)", s.places[1], s.stored)
	}

	// "Collect Old Coins" is always lit: with nothing to collect, an empty answer
	// (it makes 100 a second: what a second gave meanwhile is taken first)
	var empty *protobuf.SC_11203
	for range 5 {
		if empty = operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(6)}); len(empty.GetAwardList()) == 0 {
			break
		}
	}
	if empty.GetResult() != 0 || len(empty.GetNumber()) != 0 || len(empty.GetAwardList()) != 0 {
		t.Errorf("nothing to collect: %v", empty)
	}

	// two hours of production: 100 per second
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50434, townPlaceStart, 1, uint32(time.Now().Add(-2*time.Hour).Unix()))
	})
	claim := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(5), Arg1: proto.Uint32(2)})
	if claim.GetResult() != 0 || len(claim.GetAwardList()) != 1 || claim.GetAwardList()[0].GetNumber() < 719_000 || claim.GetAwardList()[0].GetNumber() > 721_000 || len(claim.GetNumber()) != 2 {
		t.Fatalf("claiming: result %d rewards %v number %v (about 720,000)", claim.GetResult(), claim.GetAwardList(), claim.GetNumber())
	}
	// with production pending, the full storage does not allow collecting
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50434, townPlaceStart, 1, uint32(time.Now().Add(-time.Hour).Unix()))
	})
	if r := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(6)}); r.GetResult() == 0 {
		t.Error("collected with the storage full (cap 20,000)")
	}

	// the hall: no spots at level 0, one at 1
	var ship *protobuf.SHIPINFO
	inTx(t, game, c.ID, func(tx *Tx) (err error) {
		ship, err = tx.AddShip(101031)
		return err
	})
	place := []*protobuf.KVDATA{{Key: proto.Uint32(1), Value: proto.Uint32(ship.GetId())}}
	if r := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3), Kvargs1: place}); r.GetResult() == 0 {
		t.Error("placed a ship without spots in the hall")
	}
	if r := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(36)}); r.GetResult() != 0 {
		t.Fatalf("upgrading the hall: result %d", r.GetResult())
	}
	if r := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3), Kvargs1: place}); r.GetResult() != 0 {
		t.Fatalf("placing the ship: result %d", r.GetResult())
	}
	second := []*protobuf.KVDATA{{Key: proto.Uint32(2), Value: proto.Uint32(ship.GetId())}}
	if r := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(3), Kvargs1: second}); r.GetResult() == 0 {
		t.Error("used spot 2 with one open")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 50434, townSlotStart, 1, uint32(time.Now().Add(-3*time.Hour-time.Minute).Unix()))
	})
	bubbles := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(4), ArgList: []uint32{1}})
	if bubbles.GetResult() != 0 || len(bubbles.GetNumber()) != 1 {
		t.Fatalf("bubbles: result %d number %v", bubbles.GetResult(), bubbles.GetNumber())
	}
	if d := bubbles.GetAwardList(); len(d) != 1 || d[0].GetNumber() != goldOfThreeBubbles {
		t.Errorf("three bubbles: %v (%d)", d, goldOfThreeBubbles)
	}
}

// TestEngine_Town_RaiseCollects: raising a place that produced for an hour
// first collects its 360,000 gold, in award_list, rather than losing it with
// the clock the client starts again.
func TestEngine_Town_RaiseCollects(t *testing.T) {
	official(t)
	config := openInn(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 66011, 10000}}))
	})
	s := innOf(t, game, c.ID, config)
	s.places[1], s.starts[1] = 2, uint32(time.Now().Add(-time.Hour).Unix())
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.saveTown(config, s) })
	raised := operateInn(t, game, c.ID, &protobuf.CS_11202{Cmd: proto.Uint32(2), Arg1: proto.Uint32(2)})
	collected := uint32(0)
	for _, d := range raised.GetAwardList() {
		collected += d.GetNumber()
	}
	if raised.GetResult() != 0 || collected < 359_000 || collected > 361_000 {
		t.Errorf("result %d, it collected %d (about 360,000)", raised.GetResult(), collected)
	}
}
