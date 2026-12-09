package game

// Oracles and tests of the map's operations (batch 2): what
// ChapterOpRoutine expects from each CS_13103, with the client's constants
// and tables.

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// luaClient reads a script of the client's Lua (sourceLuaClient; the path,
// without ".lua.lua"); without it, the test is skipped.
func luaClient(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(sourceLuaClient(), filepath.FromSlash(path)+".lua.lua"))
	if err != nil {
		t.Skipf("no client Lua (%s): %v", path, err)
	}
	return string(raw)
}

// constantsLua are the numbers a client function without arguments returns
// ("return 1, 3, 100").
func constantsLua(t *testing.T, source, funcion string) []uint32 {
	t.Helper()
	m := regexp.MustCompile(`function var_0_0\.` + funcion + `\(\)\s*return ([0-9, ]+)`).FindStringSubmatch(source)
	if m == nil {
		t.Fatalf("%s is not in the client", funcion)
	}
	var values []uint32
	for _, part := range regexp.MustCompile(`[0-9]+`).FindAllString(m[1], -1) {
		n, _ := strconv.Atoi(part)
		values = append(values, uint32(n))
	}
	return values
}

// hpInMap sets the HP of the active sortie's ships (id -> hp_rant).
func hpInMap(t *testing.T, game *Game, commanderID uint32, theHp map[uint32]uint32) {
	t.Helper()
	ctx := context.Background()
	session, err := loadChapter(ctx, game.DB.Queries, commanderID)
	if err != nil || session == nil {
		t.Fatalf("no active sortie: %v", err)
	}
	for _, group := range session.info.MainGroupList {
		for _, ship := range group.ShipList {
			if hp, ok := theHp[ship.GetId()]; ok {
				ship.HpRant = proto.Uint32(hp)
			}
		}
	}
	if err := session.save(ctx, game.DB.Queries, commanderID); err != nil {
		t.Fatal(err)
	}
}

func gemsOf(t *testing.T, game *Game, commanderID uint32) uint32 {
	t.Helper()
	r := resources(t, game, commanderID)
	return r[ResourceGem] + r[ResourceFreeGem]
}

// TestOracle_Map_RepairOfPort: OpRepair repairs act_arg_1's ship, sunk or
// not, to 10000; ChapterConst.GetRepairParams gives the free ones per day,
// the paid ones and their price in gems (the client charges them in doRepair
// and the server too); SC_13000.daily_repair_count carries the day's and goes
// back to 0 when the day changes.
func TestOracle_Map_RepairOfPort(t *testing.T) {
	params := constantsLua(t, luaClient(t, "model/const/chapterconst"), "GetRepairParams")
	if len(params) != 3 {
		t.Fatalf("GetRepairParams: %v", params)
	}
	free, paidRepairs, price := params[0], params[1], params[2]
	const laffey = 101171
	game, cid, fleet := sortieOfTest(t, 102, []uint32{laffey, laffey}, 1000)
	ctx := context.Background()
	for i := uint32(1); i <= free+paidRepairs; i++ {
		hpInMap(t, game, cid, map[uint32]uint32{fleet[0]: 0, fleet[1]: 3000})
		before := gemsOf(t, game, cid)
		r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRepair), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(fleet[0])})
		if r.GetResult() != 0 {
			t.Fatalf("repair %d refused: %d", i, r.GetResult())
		}
		if len(r.GetShipUpdate()) != 1 || r.GetShipUpdate()[0].GetId() != fleet[0] || r.GetShipUpdate()[0].GetHpRant() != fullHP {
			t.Errorf("repair %d: ship_update %v, the client expects only ship %d at 10000", i, r.GetShipUpdate(), fleet[0])
		}
		claim := uint32(0)
		if i > free {
			claim = price
		}
		if got := before - gemsOf(t, game, cid); got != claim {
			t.Errorf("repair %d charged %d gems, doRepair %d", i, got, claim)
		}
		msg, err := currentChapter(ctx, game.DB.Queries, cid)
		if err != nil {
			t.Fatal(err)
		}
		if msg.GetDailyRepairCount() != i {
			t.Errorf("daily_repair_count %d after %d repairs", msg.GetDailyRepairCount(), i)
		}
		session, _ := loadChapter(ctx, game.DB.Queries, cid)
		for _, ship := range session.info.MainGroupList[0].ShipList {
			if ship.GetId() == fleet[1] && ship.GetHpRant() != 3000 {
				t.Errorf("the other ship was left with %d, it was not being repaired", ship.GetHpRant())
			}
		}
	}
	hpInMap(t, game, cid, map[uint32]uint32{fleet[0]: 0})
	if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRepair), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(fleet[0])}); r.GetResult() == 0 {
		t.Error("one repair more than the day's went through")
	}
	hpInMap(t, game, cid, map[uint32]uint32{fleet[0]: fullHP})
	// the next day
	yesterday := startOfDay(time.Now()).Add(-24 * time.Hour).Unix()
	if err := game.DB.SetChapterRepairs(ctx, cid, yesterday, free+paidRepairs); err != nil {
		t.Fatal(err)
	}
	msg, err := currentChapter(ctx, game.DB.Queries, cid)
	if err != nil {
		t.Fatal(err)
	}
	if msg.GetDailyRepairCount() != 0 {
		t.Errorf("daily_repair_count %d with yesterday's repairs", msg.GetDailyRepairCount())
	}
	hpInMap(t, game, cid, map[uint32]uint32{fleet[1]: 1})
	if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRepair), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(fleet[0])}); r.GetResult() == 0 {
		t.Error("repairing a ship with full HP went through")
	}
	before := gemsOf(t, game, cid)
	if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRepair), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(fleet[1])}); r.GetResult() != 0 || gemsOf(t, game, cid) != before {
		t.Errorf("the next day's first repair: result %d, gems %d -> %d (free)", r.GetResult(), before, gemsOf(t, game, cid))
	}
}

// shipWithStrategy is the lowest template that has strategy id in its
// strategy_list, with how many.
func shipWithStrategy(t *testing.T, id uint32) (uint32, uint32) {
	t.Helper()
	var templates []uint32
	for template := range ownableShips {
		for _, entry := range shipStatistics[template].StrategyList {
			if entry[0] == id {
				templates = append(templates, template)
			}
		}
	}
	if len(templates) == 0 {
		t.Fatalf("no ship has strategy %d", id)
	}
	template := slices.Min(templates)
	for _, entry := range shipStatistics[template].StrategyList {
		if entry[0] == id {
			return template, entry[1]
		}
	}
	return template, 0
}

// TestOracle_Map_RepairOfEmergency: strategy 4 ("Restore 10% HP to all ships
// in your current fleet", the client's arg [2]) adds to the ships afloat,
// not to the sunk ones; the fleet has it through its ships
// (ship_data_statistics strategy_list, getOwnStrategies) and each use adds
// one in ship_strategy_list (consumeOneStrategy); without uses, or with all
// full or sunk (canUseStrategy), it is refused.
func TestOracle_Map_RepairOfEmergency(t *testing.T) {
	row := tableClient(t, "strategy_data_template")["4"]
	arg, _ := row.(map[string]any)["arg"].(map[string]any)
	pct, ok := elementLua(arg, 2)
	if !ok {
		t.Fatalf("strategy_data_template[4].arg without [2]: %v", row)
	}
	heal := uint32(pct * fullHP / 100)
	reparadora, uses := shipWithStrategy(t, strategyRepair)
	const laffey = 101171
	game, cid, fleet := sortieOfTest(t, 102, []uint32{reparadora, laffey}, 0)
	use := func() *protobuf.SC_13104 {
		return operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyRepair)})
	}
	hpInMap(t, game, cid, map[uint32]uint32{fleet[0]: fullHP, fleet[1]: fullHP})
	if r := use(); r.GetResult() == 0 {
		t.Error("the emergency repair with all full went through (canUseStrategy)")
	}
	for i := uint32(1); i <= uses; i++ {
		hpInMap(t, game, cid, map[uint32]uint32{fleet[0]: 0, fleet[1]: 5000})
		r := use()
		if r.GetResult() != 0 {
			t.Fatalf("use %d of %d refused: %d", i, uses, r.GetResult())
		}
		if len(r.GetShipUpdate()) != 1 || r.GetShipUpdate()[0].GetId() != fleet[1] || r.GetShipUpdate()[0].GetHpRant() != 5000+heal {
			t.Errorf("use %d: ship_update %v, the client expects the ship afloat at %d and the sunk one the same", i, r.GetShipUpdate(), 5000+heal)
		}
		session, _ := loadChapter(context.Background(), game.DB.Queries, cid)
		if got := strategyList(session.info.MainGroupList[0].GetShipStrategyList())[strategyRepair]; got != i {
			t.Errorf("ship_strategy_list[4] = %d after %d uses", got, i)
		}
	}
	hpInMap(t, game, cid, map[uint32]uint32{fleet[1]: 5000})
	if r := use(); r.GetResult() == 0 {
		t.Error("one use more than the fleet's went through")
	}
	// HP near the cap: it does not go over 10000
	game, cid, fleet = sortieOfTest(t, 102, []uint32{reparadora}, 0)
	hpInMap(t, game, cid, map[uint32]uint32{fleet[0]: fullHP - 1})
	if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyRepair)}); r.GetResult() != 0 || r.GetShipUpdate()[0].GetHpRant() != fullHP {
		t.Errorf("with 9999: result %d, ship_update %v (cap 10000)", r.GetResult(), r.GetShipUpdate())
	}
	// a fleet without the strategy
	game, cid, fleet = sortieOfTest(t, 102, []uint32{laffey}, 0)
	hpInMap(t, game, cid, map[uint32]uint32{fleet[0]: 5000})
	if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opStrategy), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(strategyRepair)}); r.GetResult() == 0 {
		t.Error("a fleet without strategy 4 used it")
	}
}

