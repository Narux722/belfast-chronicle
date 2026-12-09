package game

// Oracles of maps and battle: each computation the client makes about
// something the server decides, with the client's formula ported and quoted,
// against the engine.

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// number is a numeric field of a client row (normalized: float64).
func number(t *testing.T, row any, field string) float64 {
	t.Helper()
	m, ok := row.(map[string]any)
	if !ok {
		t.Fatalf("row without fields: %#v", row)
	}
	v, ok := m[field].(float64)
	if !ok {
		t.Fatalf("field %s not numeric: %#v", field, m[field])
	}
	return v
}

// keysNumeric are a client table's keys, sorted.
func numericKeys(table map[string]any) []int {
	var ids []int
	for k := range table {
		if id, err := strconv.Atoi(k); err == nil {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids
}

// TestOracle_Maps_OilByShip: the oil a ship costs in a battle, as the client
// computes it (model/vo/ship.lua getStartBattleExpend and
// getEndBattleExpend):
//   - on starting, oil_at_start, except submarines (ShipType.SubShipType:
//     QianTing 8, QianMu 17, FengFanS 22, from model/const/shiptype.lua),
//     which do not pay;
//   - on winning, floor(oil_at_end × fight_oil_ratio / 10000), with the
//     ship_level row of the level or the last one if the level is past it
//     (framework/levelexp.lua getConfigFromLevel1).
//
// The engine uses it in the Daily Raids (battleStartOil, battleEndOil).
func TestOracle_Maps_OilByShip(t *testing.T) {
	templates := tableClient(t, "ship_data_template")
	stats := tableClient(t, "ship_data_statistics")
	levels := tableClient(t, "ship_level")
	lastLevel := slices.Max(numericKeys(levels))
	submarines := []float64{8, 17, 22}
	ratio := func(level int) float64 {
		row, ok := levels[strconv.Itoa(level)]
		if !ok {
			row = levels[strconv.Itoa(lastLevel)]
		}
		return number(t, row, "fight_oil_ratio")
	}
	checked := 0
	for id := range ownableShips {
		template, ok := templates[strconv.Itoa(int(id))]
		if !ok {
			continue // a ship the client does not have (there should be none)
		}
		kind := number(t, stats[strconv.Itoa(int(id))], "type")
		for _, level := range []int{1, 2, 50, 70, 99, 100, 120, lastLevel, lastLevel + 5} {
			start := number(t, template, "oil_at_start")
			if slices.Contains(submarines, kind) {
				start = 0
			}
			end := math.Floor(number(t, template, "oil_at_end") * ratio(level) / 10000)
			ships := map[uint32]db.Ship{1: {TemplateID: id, Level: uint32(level)}}
			if got := battleStartOil(ships); float64(got) != start {
				t.Errorf("ship %d level %d: start %d, the client %v", id, level, got, start)
			}
			if got := battleEndOil(ships); float64(got) != end {
				t.Errorf("ship %d level %d: end %d, the client %v", id, level, got, end)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no ship checked")
	}
}

// TestOracle_Maps_OilBattleCampaign: a campaign battle costs oil twice, and
// the client deducts it itself, so the server must charge the same so the
// two do not drift apart:
//   - on starting (CS_40001), the sum of the fleet's getStartBattleExpend
//     (mod/battle/command/gate/battlegatescenario.lua Entrance: consume oil =
//     getFleetCost(...).oil, because battle_cost_template[1].oil_cost > 0);
//   - on winning (CS_40003, rank above C), the sum of getEndBattleExpend
//     (battlegatescenario.lua Exit → GeneralPlayerCosume), cut by
//     use_oil_limit only in clearing mode (chapter.lua GetLimitOilCost).
//
// Before, the engine charged neither in the campaign.
func TestOracle_Maps_OilBattleCampaign(t *testing.T) {

	templates := tableClient(t, "ship_data_template")
	levels := tableClient(t, "ship_level")
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 1, 12, 0))
	const laffey = 101171 // destroyer: pays on starting and on finishing
	var ids []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(laffey)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		return tx.AddResource(ResourceOil, 1000)
	})
	// client: level 1 for both ships
	start := 2 * number(t, templates[strconv.Itoa(laffey)], "oil_at_start")
	end := 2 * math.Floor(number(t, templates[strconv.Itoa(laffey)], "oil_at_end")*number(t, levels["1"], "fight_oil_ratio")/10000)

	client := fakeClient(c.ID)
	sortie := &protobuf.CS_13101{Id: proto.Uint32(101), Fleet: &protobuf.FLEET_INFO{
		Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}},
	}}
	if err := game.handleTracking13101(client, sortie); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_13102](t, client, 13102); r.GetResult() != 0 {
		t.Fatalf("sortie to 1-1 refused: %d", r.GetResult())
	}
	// the fleet, on an enemy
	session, err := loadChapter(ctx, game.DB.Queries, c.ID)
	if err != nil || session == nil {
		t.Fatalf("no active chapter: %v", err)
	}
	var enemy *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			enemy = cell
			break
		}
	}
	if enemy == nil {
		t.Fatal("1-1 without enemies on entering")
	}
	session.info.MainGroupList[0].Pos = cellPos(enemy.GetPos().GetRow(), enemy.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}

	before := resources(t, game, c.ID)[ResourceOil]
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: enemy.ItemId, ShipIdList: ids}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
		t.Fatalf("CS_40001 refused: %d", r.GetResult())
	}
	afterStart := resources(t, game, c.ID)[ResourceOil]
	if got := float64(before - afterStart); got != start {
		t.Errorf("on starting %v oil was charged, the client deducts %v", got, start)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range ids {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000)})
	}
	end40003 := &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: enemy.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}
	if err := game.handleFinishStage(client, end40003); err != nil {
		t.Fatal(err)
	}
	if got := float64(afterStart - resources(t, game, c.ID)[ResourceOil]); got != end {
		t.Errorf("on winning %v oil was charged, the client deducts %v", got, end)
	}
}

// TestOracle_Maps_TimeOfHandover: how long each sortie of a campaign
// Operational Handover lasts, from the best recorded time
// (model/proxy/chapterautoproxy.lua GetFixTime, TYPE.SLG): floor(record ×
// time_rate) + time_correction from chapter_auto_statistics; without a row,
// the record. The engine uses it for the day's time and for the end of each
// sortie (chapterAutoFixTime).
func TestOracle_Maps_TimeOfHandover(t *testing.T) {
	rows := tableClient(t, "chapter_auto_statistics")
	if len(rows) == 0 {
		t.Fatal("chapter_auto_statistics empty")
	}
	for _, id := range numericKeys(rows) {
		row := rows[strconv.Itoa(id)]
		for _, record := range []uint32{1, 30, 61, 95, 300, 1000, 3600} {
			want := math.Floor(float64(record)*number(t, row, "time_rate")) + number(t, row, "time_correction")
			if got := chapterAutoFixTime(uint32(id), record); float64(got) != want {
				t.Errorf("stage %d record %d: %d s, the client %v", id, record, got, want)
			}
		}
	}
	// a stage without a row: the record as is
	withoutRow := uint32(1)
	for ; ; withoutRow++ {
		if _, ok := rows[fmt.Sprint(withoutRow)]; !ok {
			break
		}
	}
	if got := chapterAutoFixTime(withoutRow, 123); got != 123 {
		t.Errorf("stage %d without a row: %d s, the client 123", withoutRow, got)
	}
}
