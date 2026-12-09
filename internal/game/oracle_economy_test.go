package game

// Economy oracles: what the client adds by itself on dismantling and
// reverting gear, and the cost of building, against the engine, on every
// row. The three computations read the same tables as the engine; the oracle
// checks the engine reads them like the client (the fields a +N row inherits
// from its +0, the order of the gear tables).

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"testing"
)

// gearClient is the client's Equipment.getConfigData
// (model/vo/equipment.lua): a field is looked up first in
// equip_data_statistics and then in equip_data_template, and a row that has
// a base inherits from it the fields it does not have (pg.base).
type gearClient struct {
	tables [2]map[string]any
}

func newGearClient(t *testing.T) gearClient {
	t.Helper()
	return gearClient{[2]map[string]any{tableClient(t, "equip_data_statistics"), tableClient(t, "equip_data_template")}}
}

func (e gearClient) field(id, name string) (any, bool) {
	for _, table := range e.tables {
		for theRow, seen := id, 0; theRow != "" && seen < 4; seen++ {
			row, ok := table[theRow].(map[string]any)
			if !ok {
				break
			}
			if v, ok := row[name]; ok {
				return v, true
			}
			base, ok := row["base"].(float64)
			if !ok || base == 0 {
				break
			}
			theRow = strconv.FormatFloat(base, 'f', -1, 64)
		}
	}
	return nil, false
}

func (e gearClient) whole(id, name string) uint32 {
	v, _ := e.field(id, name)
	f, _ := v.(float64)
	return uint32(f)
}

// list is a normalized [[id, amount], ...] field ("1".."n").
func (e gearClient) list(id, name string) [][2]uint32 {
	v, _ := e.field(id, name)
	m, _ := v.(map[string]any)
	var out [][2]uint32
	for i := 1; ; i++ {
		pair, ok := m[strconv.Itoa(i)].(map[string]any)
		if !ok {
			return out
		}
		a, _ := pair["1"].(float64)
		b, _ := pair["2"].(float64)
		out = append(out, [2]uint32{uint32(a), uint32(b)})
	}
}

// TestOracle_Economy_DismantleGear: DestroyEquipmentsCommand adds per piece
// the client sheet's destory_gold and destory_item; equipReturns must give
// the same on each equip_data_template row.
func TestOracle_Economy_DismantleGear(t *testing.T) {
	client := newGearClient(t)
	ids := slices.Sorted(maps.Keys(client.tables[1]))
	var failures []string
	for _, id := range ids {
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil {
			continue
		}
		engine := equipReturns[uint32(n)]
		gold, items := client.whole(id, "destory_gold"), client.list(id, "destory_item")
		if engine.Gold != gold || fmt.Sprint(engine.Items) != fmt.Sprint(items) {
			failures = append(failures, fmt.Sprintf("%s: engine %d %v, client %d %v", id, engine.Gold, engine.Items, gold, items))
		}
	}
	if len(failures) > 0 {
		t.Errorf("%d of %d rows different; the first:\n%s", len(failures), len(ids), firstOnes(failures, 10))
	}
}

// TestOracle_Economy_RevertGear: Equipment.GetRevertRewardsStatic adds
// trans_use_gold and trans_use_item of each previous level (prev) down to
// +0; equipRevertReturns must give the same for each piece with prev.
func TestOracle_Economy_RevertGear(t *testing.T) {
	client := newGearClient(t)
	var failures []string
	checked := 0
	for _, id := range slices.Sorted(maps.Keys(client.tables[1])) {
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil || client.whole(id, "prev") == 0 {
			continue
		}
		checked++
		gold, items := uint32(0), map[uint32]uint32{}
		for row := id; client.whole(row, "prev") != 0; {
			row = strconv.FormatUint(uint64(client.whole(row, "prev")), 10)
			gold += client.whole(row, "trans_use_gold")
			for _, pair := range client.list(row, "trans_use_item") {
				items[pair[0]] += pair[1]
			}
		}
		engineGold, engineItems := equipRevertReturns(uint32(n))
		if engineGold != gold || !maps.Equal(engineItems, items) {
			failures = append(failures, fmt.Sprintf("%s: engine %d %v, client %d %v", id, engineGold, engineItems, gold, items))
		}
	}
	if checked == 0 {
		t.Fatal("no piece with prev in the client's table")
	}
	if len(failures) > 0 {
		t.Errorf("%d of %d pieces different; the first:\n%s", len(failures), checked, firstOnes(failures, 10))
	}
}

// TestOracle_Economy_CostOfBuild: BuildShipCommand charges use_gold gold and
// number_1 of use_item per construction (ship_data_create_material); the
// permanent pool and those of the event banners must have the same values on
// each client row.
func TestOracle_Economy_CostOfBuild(t *testing.T) {
	client := tableClient(t, "ship_data_create_material")
	if len(client) == 0 {
		t.Fatal("client table empty")
	}
	for id, theRow := range client {
		row, _ := theRow.(map[string]any)
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil || row == nil {
			continue
		}
		// the permanent pool (1 to 3) or that of each event banner that builds in
		// it (buildPoolAt)
		var pools []buildPool
		if pool, ok := buildPools[uint32(n)]; ok {
			pools = append(pools, pool)
		}
		for _, banner := range buildBanners[uint32(n)] {
			pools = append(pools, banner.pool)
		}
		for _, pray := range prayPools() { // the Wishing Well builds in 6 to 8 (prayBuildPool)
			if pray.CreateID == uint32(n) {
				pools = append(pools, prayMaterials()[uint32(n)])
				break
			}
		}
		if len(pools) == 0 {
			t.Logf("pool %s: no activity builds in it", id)
			continue
		}
		gold, item, amount := row["use_gold"].(float64), row["use_item"].(float64), row["number_1"].(float64)
		for _, pool := range pools {
			if pool.Gold != uint32(gold) || pool.Item != uint32(item) || pool.ItemCount != uint32(amount) {
				t.Errorf("pool %s: engine %d gold + %d×%d, client %v gold + %v×%v", id, pool.Gold, pool.ItemCount, pool.Item, gold, amount, item)
			}
		}
	}
}

// firstOnes joins the first n lines of a list of failures.
func firstOnes(failures []string, n int) string {
	out := ""
	for i, f := range failures {
		if i == n {
			break
		}
		out += "  " + f + "\n"
	}
	return out
}
