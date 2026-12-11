package game

// Oracles and tests of the campaign map: what the client computes or reads
// from the map, with its code ported and quoted, against the engine.

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// elementLua is element i (from 1) of a normalized Lua table (a map "1",
// "2"... or a list), if present.
func elementLua(v any, i int) (float64, bool) {
	switch list := v.(type) {
	case map[string]any:
		n, ok := list[strconv.Itoa(i)].(float64)
		return n, ok
	case []any:
		if i <= len(list) {
			n, ok := list[i-1].(float64)
			return n, ok
		}
	}
	return 0, false
}

// TestOracle_Map_AmmoOfShip: the ammunition a ship adds to its fleet is
// Ship:getShipAmmo (model/vo/ship.lua): its sheet's
// (ship_data_statistics.ammo), plus effect[1] of the skill_benefit_template
// row of each skill (id = skill .. "%.2d" level) of type BENEFIT_SKILL (2)
// or BENEFIT_EQUIP (3) that is active (IsBenefitSkillActive: type 2 without
// limit[1] or with limit[1] equal to the ships of its type in the team; type
// 3 with a limit gear equipped), plus equip_parameters.ammo of its active
// gear. The skills are its own and its gear's (getAllSkills,
// GetEquipmentSkills: Round Shot, 3740, brings 60120).
func TestOracle_Map_AmmoOfShip(t *testing.T) {
	stats := tableClient(t, "ship_data_statistics")
	benefits := tableClient(t, "skill_benefit_template")
	// each ship's sheet, without skills
	checked := 0
	for id := range ownableShips {
		row, ok := stats[strconv.Itoa(int(id))]
		if !ok {
			continue
		}
		if got := shipAmmo(db.Ship{TemplateID: id}, nil, nil, 1); float64(got) != number(t, row, "ammo") {
			t.Errorf("ship %d: ammunition %d, the client %v", id, got, number(t, row, "ammo"))
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no ship checked")
	}
	// each skill row, with 1 to 3 ships of its type in the team
	const laffey = 101171
	base := number(t, stats[strconv.Itoa(laffey)], "ammo")
	expected := func(skill, level float64, ships int, gears []float64) float64 {
		row, ok := benefits[fmt.Sprintf("%d%02d", int(skill), int(level))].(map[string]any)
		if !ok {
			return base
		}
		kind := number(t, row, "type")
		active := false
		switch kind {
		case 2:
			limit, there := elementLua(row["limit"], 1)
			active = !there || int(limit) == ships
		case 3:
			for i := 1; ; i++ {
				gear, there := elementLua(row["limit"], i)
				if !there {
					break
				}
				active = active || slices.Contains(gears, gear)
			}
		}
		if !active || (kind != 2 && kind != 3) {
			return base
		}
		effect, _ := elementLua(row["effect"], 1)
		return base + effect
	}
	rows := 0
	for _, id := range numericKeys(benefits) {
		row := benefits[strconv.Itoa(id)].(map[string]any)
		skill, level := number(t, row, "skill_id"), number(t, row, "lv")
		var gears []float64
		if limit, there := elementLua(row["limit"], 1); there && number(t, row, "type") == 3 {
			gears = []float64{limit}
		}
		for ships := 1; ships <= 3; ships++ {
			got := shipAmmo(db.Ship{TemplateID: laffey}, []db.ShipSkill{{SkillID: uint32(skill), Level: uint32(level)}}, nil, ships)
			if want := expected(skill, level, ships, nil); float64(got) != want {
				t.Errorf("skill %v level %v with %d ships: ammunition %d, the client %v", skill, level, ships, got, want)
			}
			if len(gears) > 0 { // type 3 with its gear equipped
				slots := []uint32{uint32(gears[0]), 0, 0, 0, 0}
				got := shipAmmo(db.Ship{TemplateID: laffey}, []db.ShipSkill{{SkillID: uint32(skill), Level: uint32(level)}}, slots, ships)
				if want := expected(skill, level, ships, gears); float64(got) != want {
					t.Errorf("skill %v level %v with gear %v: ammunition %d, the client %v", skill, level, gears[0], got, want)
				}
			}
		}
		rows++
	}
	if rows < 400 {
		t.Fatalf("only %d rows of skill_benefit_template", rows)
	}
	// Round Shot (3740): its skill 60120 level 1 is row 6012001 (+1)
	if got, want := shipAmmo(db.Ship{TemplateID: laffey}, nil, []uint32{3740, 0, 0, 0, 0}, 1), expected(60120, 1, 1, nil); float64(got) != want || want != base+1 {
		t.Errorf("Laffey with Round Shot: ammunition %d, the client %v (sheet %v)", got, want, base)
	}
}

// submarineOfTest is the first submarine ship that can be owned.
func submarineOfTest(t *testing.T) uint32 {
	t.Helper()
	var ids []uint32
	for id, ship := range ownableShips {
		if slices.Contains(subShipTypes, ship.Type) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Fatal("no submarine ship")
	}
	return slices.Min(ids)
}

// TestEngine_Map_FleetSubmarine: a sortie to 3-4 (submarine_num 1) with a
// submarine fleet puts it on the map (submarine_group_list) on the
// submarine's sortie cell (grids type 16), with ammo_submarine + the sum of
// its ships' getShipAmmo (getFleetAmmo); the surface fleet, with ammo_total
// + the largest. In a battle where the submarine supports (its ships come in
// CS_40003's stats), the fleet pays the end oil of its ships afloat before
// the battle (getShips(false): a sunk one does not pay) and the submarine
// adds its own, x GetExtraCostRate; the submarine takes the HP it ended with
// and spends one ammunition (battlegatescenario.lua Exit,
// chapterleveldata.lua writeBack).
func TestEngine_Map_FleetSubmarine(t *testing.T) {
	ctx := context.Background()
	templates := tableClient(t, "ship_data_template")
	theStats := tableClient(t, "ship_data_statistics")
	levels := tableClient(t, "ship_level")
	chapters := tableClient(t, "chapter_template")
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	const laffey = 101171
	sub := submarineOfTest(t)
	var fleet []uint32
	var submarine uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(laffey)
			if err != nil {
				return err
			}
			fleet = append(fleet, ship.GetId())
		}
		ship, err := tx.AddShip(sub)
		if err != nil {
			return err
		}
		submarine = ship.GetId()
		return tx.AddResource(ResourceOil, 5000)
	})
	client := fakeClient(c.ID)
	sortie := &protobuf.CS_13101{Id: proto.Uint32(304), Fleet: &protobuf.FLEET_INFO{
		Id:            proto.Uint32(1),
		MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: fleet}},
		SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{submarine}}},
	}}
	before := resources(t, game, c.ID)[ResourceOil]
	if err := game.handleTracking13101(client, sortie); err != nil {
		t.Fatal(err)
	}
	r := firstOne[*protobuf.SC_13102](t, client, 13102)
	if r.GetResult() != 0 {
		t.Fatalf("sortie to 3-4 with a submarine refused: %d", r.GetResult())
	}
	chapter := chapters["304"].(map[string]any)
	if got, want := before-resources(t, game, c.ID)[ResourceOil], number(t, chapter, "oil"); float64(got) != want {
		t.Errorf("the sortie charged %d oil, the client %v", got, want)
	}
	info := r.GetCurrentChapter()
	if len(info.GetSubmarineGroupList()) != 1 {
		t.Fatalf("submarine_group_list with %d fleets, the client expects 1", len(info.GetSubmarineGroupList()))
	}
	group := info.GetSubmarineGroupList()[0]
	var sortieSub []uint32
	for _, cell := range chapterTemplates[304].grids {
		if cell.kind == gridBornSub {
			sortieSub = append(sortieSub, cell.row, cell.column)
		}
	}
	if len(sortieSub) < 2 || group.GetPos().GetRow() != sortieSub[0] || group.GetPos().GetColumn() != sortieSub[1] {
		t.Errorf("the submarine enters at %v, the submarine's sortie cell is %v", group.GetPos(), sortieSub)
	}
	if got, want := group.GetBullet(), number(t, chapter, "ammo_submarine")+number(t, theStats[strconv.Itoa(int(sub))], "ammo"); float64(got) != want {
		t.Errorf("the submarine enters with %d ammunition, the client %v", got, want)
	}
	if got, want := info.GetMainGroupList()[0].GetBullet(), number(t, chapter, "ammo_total")+number(t, theStats[strconv.Itoa(laffey)], "ammo"); float64(got) != want {
		t.Errorf("the fleet enters with %d ammunition, the client %v", got, want)
	}

	// a battle with submarine support; the second Laffey, sunk before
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
		t.Fatal("3-4 without enemies on entering")
	}
	session.info.MainGroupList[0].Pos = cellPos(enemy.GetPos().GetRow(), enemy.GetPos().GetColumn())
	session.info.MainGroupList[0].ShipList[1].HpRant = proto.Uint32(0)
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: enemy.ItemId, ShipIdList: fleet[:1]}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
		t.Fatalf("CS_40001 refused: %d", r.GetResult())
	}
	ammo := group.GetBullet()
	end := func(template uint32) float64 {
		return math.Floor(number(t, templates[strconv.Itoa(int(template))], "oil_at_end") * number(t, levels["1"], "fight_oil_ratio") / 10000)
	}
	expected := end(laffey) + end(sub) // level 1, out of clearing mode (no cap)
	afterStart := resources(t, game, c.ID)[ResourceOil]
	stats := []*protobuf.STATISTICSINFO{
		{ShipId: proto.Uint32(fleet[0]), HpRest: proto.Uint32(10000)},
		{ShipId: proto.Uint32(fleet[1]), HpRest: proto.Uint32(0)},
		{ShipId: proto.Uint32(submarine), HpRest: proto.Uint32(4321)},
	}
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: enemy.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	if got := float64(afterStart - resources(t, game, c.ID)[ResourceOil]); got != expected {
		t.Errorf("on winning %v oil was charged, the client deducts %v (the Laffey afloat and the submarine)", got, expected)
	}
	session, err = loadChapter(ctx, game.DB.Queries, c.ID)
	if err != nil || session == nil {
		t.Fatalf("no active chapter after the battle: %v", err)
	}
	support := session.info.GetSubmarineGroupList()[0]
	if support.GetBullet() != ammo-1 {
		t.Errorf("the submarine was left with %d ammunition, the client takes 1 from %d", support.GetBullet(), ammo)
	}
	if hp := support.GetShipList()[0].GetHpRant(); hp != 4321 {
		t.Errorf("the submarine was left with %d HP, it ended the battle with 4321", hp)
	}
}

// TestEngine_Map_OilSupportSubmarine: a submarine_support stage (misc_arg;
// 1601 and 1602) charges gameset submarine_support_oil_consume more on
// sortie if it brings a support fleet (TrackingCommand:
// IsSupportSubmarineStage); another stage with support does not.
func TestEngine_Map_OilSupportSubmarine(t *testing.T) {
	theSupport := sortieFleets{support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{1}}}}}
	gameset := tableClient(t, "gameset")
	extra := number(t, gameset["submarine_support_oil_consume"], "key_value")
	if got := supportSubmarineOil(chapterTemplates[1601], theSupport); float64(got) != extra || extra == 0 {
		t.Errorf("1601 with support: %d more oil, the client %v", got, extra)
	}
	if got := supportSubmarineOil(chapterTemplates[1601], sortieFleets{}); got != 0 {
		t.Errorf("1601 without support: %d more oil", got)
	}
	if got := supportSubmarineOil(chapterTemplates[1501], theSupport); got != 0 {
		t.Errorf("1501 (support without submarine_support): %d more oil", got)
	}
}

// configClear is Chapter:getConfig with isLoop (model/vo/chapter.lua): the
// chapter_template_loop field unless it is missing or "&&", otherwise
// chapter_template's.
func configClear(base, loop map[string]any, field string) any {
	if v, ok := loop[field]; ok && v != "&&" {
		return v
	}
	return base[field]
}

// listNormal is an engine list of integers as normalizeTest leaves it.
func normalList[T ~int | ~uint32](list []T) map[string]any {
	m := map[string]any{}
	for i, v := range list {
		m[strconv.Itoa(i+1)] = float64(v)
	}
	return m
}

// TestOracle_Map_ModeClear: each chapter with a chapter_template_loop row
// has its clearing-mode template and in it each field the engine uses is
// worth what Chapter:getConfig returns with isLoop: cells, waves, boss,
// ambushes and evasion.
func TestOracle_Map_ModeClear(t *testing.T) {
	bases := tableClient(t, "chapter_template")
	loops := tableClient(t, "chapter_template_loop")
	checked := 0
	for _, id := range numericKeys(loops) {
		key := strconv.Itoa(id)
		base, ok := bases[key].(map[string]any)
		if !ok {
			continue // a chapter the client no longer has
		}
		loop := loops[key].(map[string]any)
		template := chapterLoopTemplates[uint32(id)]
		if template == nil {
			t.Errorf("%d: no clearing-mode template", id)
			continue
		}
		checked++
		cells := map[string]any{}
		for i, g := range template.grids {
			cells[strconv.Itoa(i+1)] = map[string]any{"1": float64(g.row), "2": float64(g.column), "3": g.walkable, "4": float64(g.kind)}
		}
		weights := map[string]any{}
		for i, e := range template.enemies {
			weights[strconv.Itoa(i+1)] = map[string]any{"1": float64(e.id), "2": float64(e.weight)}
		}
		expected := func(field string) any {
			v := configClear(base, loop, field)
			switch field {
			case "grids": // the client's walkable is a boolean or 0/1
				cells := map[string]any{}
				for k, g := range v.(map[string]any) {
					theRow := g.(map[string]any)
					dup := map[string]any{"1": theRow["1"], "2": theRow["2"], "3": theRow["3"], "4": theRow["4"]}
					if n, ok := theRow["3"].(float64); ok {
						dup["3"] = n != 0
					}
					cells[k] = dup
				}
				return cells
			case "expedition_id_weight_list": // the engine keeps id and weight
				weights := map[string]any{}
				for k, e := range v.(map[string]any) {
					theRow := e.(map[string]any)
					weights[k] = map[string]any{"1": theRow["1"], "2": theRow["2"]}
				}
				return weights
			}
			return v
		}
		ambush := 0.0
		if template.isAmbush {
			ambush = 1
		}
		for _, c := range []struct {
			field  string
			engine any
		}{
			{"grids", cells},
			{"expedition_id_weight_list", weights},
			{"enemy_refresh", normalList(template.enemyRefresh)},
			{"elite_refresh", normalList(template.eliteRefresh)},
			{"elite_expedition_list", normalList(template.elites)},
			{"boss_expedition_id", normalList(template.bosses)},
			{"boss_refresh", float64(template.bossRefresh)},
			{"is_ambush", ambush},
			{"ambush_expedition_list", normalList(template.ambushes)},
			{"avoid_ratio", float64(template.avoidRatio)},
			{"ammo_total", float64(template.ammoTotal)},
		} {
			if !normalEqual(c.engine, expected(c.field)) {
				t.Errorf("%d %s: the engine has %v, the client reads %v", id, c.field, c.engine, expected(c.field))
			}
		}
	}
	if checked < 1000 {
		t.Fatalf("only %d chapters with clearing mode (the client has 1015)", checked)
	}
}

// TestEngine_Map_ModeClear_Sortie: a sortie with loop_flag 1 to a finished
// chapter runs on its clearing-mode row, also when loaded again; without
// finishing it, on chapter_template and with loop_flag 0. On hard (10101,
// hard 1-1: enemy_refresh [0], boss_refresh 0) the boss is there from the
// start and there are no other enemies.
func TestEngine_Map_ModeClear_Sortie(t *testing.T) {
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	var ids []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		ids = append(ids, ship.GetId())
		return tx.AddResource(ResourceOil, 1000)
	})
	leave := func(loop uint32) (*protobuf.SC_13102, *chapterSession) {
		t.Helper()
		client := fakeClient(c.ID)
		request := &protobuf.CS_13101{Id: proto.Uint32(101), LoopFlag: proto.Uint32(loop), Fleet: &protobuf.FLEET_INFO{
			Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}},
		}}
		if err := game.handleTracking13101(client, request); err != nil {
			t.Fatal(err)
		}
		r := firstOne[*protobuf.SC_13102](t, client, 13102)
		session, err := loadChapter(ctx, game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := game.DB.Queries.DeleteChapterState(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
		return r, session
	}

	r, session := leave(1)
	if r.GetResult() != 0 || r.GetCurrentChapter().GetLoopFlag() != 0 || session.template != chapterTemplates[101] {
		t.Fatalf("unfinished 1-1 with loop_flag 1: result %d, loop_flag %d, clearing template %v",
			r.GetResult(), r.GetCurrentChapter().GetLoopFlag(), session.template == chapterLoopTemplates[101])
	}
	if err := game.DB.Queries.SaveChapterProgress(ctx, db.SaveChapterProgressParams{CommanderID: c.ID, ChapterID: 101, Progress: 100}); err != nil {
		t.Fatal(err)
	}
	r, session = leave(1)
	if r.GetResult() != 0 || r.GetCurrentChapter().GetLoopFlag() != 1 {
		t.Fatalf("finished 1-1 with loop_flag 1: result %d, loop_flag %d", r.GetResult(), r.GetCurrentChapter().GetLoopFlag())
	}
	if session.template != chapterLoopTemplates[101] || session.template.isAmbush {
		t.Errorf("the loaded sortie does not run on 1-1's clearing-mode row (no ambushes)")
	}
	if _, session = leave(0); session.template != chapterTemplates[101] {
		t.Errorf("a normal sortie to a finished 1-1 does not run on chapter_template")
	}

	// hard 1-1
	countSQL := func(info *protobuf.CURRENTCHAPTERINFO) (enemies, bosses int) {
		for _, cell := range info.GetCellList() {
			switch cell.GetItemType() {
			case attachEnemy, attachElite:
				enemies++
			case attachBoss:
				bosses++
			}
		}
		return
	}
	gear := []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}}
	if e, j := countSQL(newChapter(chapterTemplateFor(10101, true), mainFleets(gear), 0)); e != 0 || j != 1 {
		t.Errorf("hard 1-1 in clearing mode: %d enemies and %d bosses on entering, the client expects only the boss", e, j)
	}
	if e, j := countSQL(newChapter(chapterTemplateFor(10101, false), mainFleets(gear), 0)); e == 0 || j != 0 {
		t.Errorf("normal hard 1-1: %d enemies and %d bosses on entering", e, j)
	}
}

// benefitOfItem is ActivityBuff.GetBenefitCondition for a "desc": the item
// of its benefit_condition (a number), 0 without it.
func benefitOfItem(row map[string]any) float64 {
	switch v := row["benefit_condition"].(type) {
	case string:
		n, err := strconv.Atoi(v)
		if err == nil {
			return float64(n)
		}
	case float64:
		return v
	}
	return 0
}

// TestOracle_Map_ItemOfOperation (part C): which stages accept the high
// efficiency plan (61001) is Chapter:GetSpItems (model/vo/chapter.lua): a
// "desc" row of benefit_buff_template in its special_operation_list (read
// with getConfig: in clearing mode, chapter_template_loop's) whose
// benefit_condition is the item. Its buffs, those of usage_arg (the ones
// TrackingCommand.CalculateSpItemMoreCostRate reads).
func TestOracle_Map_ItemOfOperation(t *testing.T) {
	const plan = 61001
	bases := tableClient(t, "chapter_template")
	loops := tableClient(t, "chapter_template_loop")
	buffs := tableClient(t, "benefit_buff_template")
	items := tableClient(t, "item_data_statistics")
	accepts := func(list any) bool {
		for i := 1; ; i++ {
			id, there := elementLua(list, i)
			if !there {
				return false
			}
			row, ok := buffs[strconv.Itoa(int(id))].(map[string]any)
			if ok && row["benefit_type"] == "desc" && benefitOfItem(row) == plan {
				return true
			}
		}
	}
	withPlan := 0
	for _, id := range numericKeys(bases) {
		base := bases[strconv.Itoa(id)].(map[string]any)
		if got, want := stageTakesItem(chapterTemplates[uint32(id)], plan), accepts(base["special_operation_list"]); got != want {
			t.Errorf("%d normal: the engine accepts the plan %v, the client %v", id, got, want)
		}
		loop, ok := loops[strconv.Itoa(id)].(map[string]any)
		if !ok || chapterLoopTemplates[uint32(id)] == nil {
			continue
		}
		want := accepts(configClear(base, loop, "special_operation_list"))
		if got := stageTakesItem(chapterLoopTemplates[uint32(id)], plan); got != want {
			t.Errorf("%d clearing: the engine accepts the plan %v, the client %v", id, got, want)
		}
		if want {
			withPlan++
		}
	}
	if withPlan < 800 { // 879 in 9.3.397: the 1155 rows with [47, 48] minus those of chapters the client no longer has
		t.Errorf("only %d stages accept the plan in clearing mode", withPlan)
	}
	row := items[strconv.Itoa(plan)].(map[string]any)
	if got, want := fmt.Sprint(operationItems()[plan]), fmt.Sprint([]uint32{5, 8, 9, 47, 48}); got != want || row["usage_arg"] != "[5,8,9,47,48]" {
		t.Errorf("the plan's buffs: %s, the client %v", got, row["usage_arg"])
	}
}

// TestEngine_Map_PlanHighEfficiency (part C): a clearing-mode sortie with
// the plan (operation_item 61001) answers operation_buff with its buffs,
// spends a plan (removeItemById, 1) and the sortie's oil × GetExtraCostRate
// (1 + more_oil 100 %); its battles charge the start and end oil × 2 (the
// end one, with the clearing cap) and morale × 2 (Entrance:
// battle_consume_energy × GetExtraCostRate). Without clearing mode, or
// without plans in the bag, the sortie is refused without charging anything.
func TestEngine_Map_PlanHighEfficiency(t *testing.T) {
	ctx := context.Background()
	const plan, laffey = 61001, 101171
	templates := tableClient(t, "ship_data_template")
	levels := tableClient(t, "ship_level")
	chapter := tableClient(t, "chapter_template")["101"].(map[string]any)
	gameset := tableClient(t, "gameset")
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	var ids []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(laffey)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		if err := tx.AddItem(plan, 1); err != nil {
			return err
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	if err := game.DB.Queries.SaveChapterProgress(ctx, db.SaveChapterProgressParams{CommanderID: c.ID, ChapterID: 101, Progress: 100}); err != nil {
		t.Fatal(err)
	}
	planes := func() uint32 {
		rows, err := game.DB.Queries.ListItems(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.ItemID == plan {
				return row.Count
			}
		}
		return 0
	}
	var client *connection.Client
	leave := func(loop uint32) *protobuf.SC_13102 {
		t.Helper()
		client = fakeClient(c.ID)
		request := &protobuf.CS_13101{Id: proto.Uint32(101), LoopFlag: proto.Uint32(loop), OperationItem: proto.Uint32(plan), Fleet: &protobuf.FLEET_INFO{
			Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}},
		}}
		if err := game.handleTracking13101(client, request); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_13102](t, client, 13102)
	}

	before := resources(t, game, c.ID)[ResourceOil]
	if r := leave(0); r.GetResult() == 0 || resources(t, game, c.ID)[ResourceOil] != before || planes() != 1 {
		t.Fatalf("normal sortie with the plan: result %d, oil %d of %d, plans %d (the client does not send it: the normal stage does not accept it)",
			r.GetResult(), resources(t, game, c.ID)[ResourceOil], before, planes())
	}
	r := leave(1)
	if r.GetResult() != 0 {
		t.Fatalf("clearing sortie with the plan refused: %d", r.GetResult())
	}
	if got := fmt.Sprint(r.GetCurrentChapter().GetOperationBuff()); got != "[5 8 9 47 48]" {
		t.Errorf("operation_buff %s, the client expects the plan's [5 8 9 47 48]", got)
	}
	if got, want := before-resources(t, game, c.ID)[ResourceOil], 2*number(t, chapter, "oil"); float64(got) != want {
		t.Errorf("the sortie charged %d oil, the client %v (× 2)", got, want)
	}
	if planes() != 0 {
		t.Errorf("%d plans left, the client spends 1", planes())
	}

	// a battle
	session, err := loadChapter(ctx, game.DB.Queries, c.ID)
	if err != nil || session == nil {
		t.Fatalf("no active chapter: %v", err)
	}
	var enemy *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) && !expeditionTemplates[cell.GetItemId()].isBoss() {
			enemy = cell
			break
		}
	}
	if enemy == nil {
		t.Fatal("1-1 in clearing mode without common enemies on entering")
	}
	session.info.MainGroupList[0].Pos = cellPos(enemy.GetPos().GetRow(), enemy.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	morale := func() []uint32 {
		ships, err := shipsByID(ctx, game.DB.Queries, c.ID, ids)
		if err != nil {
			t.Fatal(err)
		}
		return []uint32{ships[ids[0]].Energy, ships[ids[1]].Energy}
	}
	moraleBefore := morale()
	before = resources(t, game, c.ID)[ResourceOil]
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: enemy.ItemId, ShipIdList: ids}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
		t.Fatalf("CS_40001 refused: %d", r.GetResult())
	}
	start := 2 * number(t, templates[strconv.Itoa(laffey)], "oil_at_start")
	rawEnd := 2 * math.Floor(number(t, templates[strconv.Itoa(laffey)], "oil_at_end")*number(t, levels["1"], "fight_oil_ratio")/10000)
	limitCap := 9999.0
	if limit, there := elementLua(chapter["use_oil_limit"], 1); there {
		limitCap = limit
	}
	end := 2 * math.Max(0, math.Min(limitCap-start, rawEnd)) // getFleetCost: math.clamp(cap - start, 0, end), all × 2
	start *= 2
	afterStart := resources(t, game, c.ID)[ResourceOil]
	if got := float64(before - afterStart); got != start {
		t.Errorf("on starting %v oil was charged, the client %v (× 2)", got, start)
	}
	byBattle := 2 * number(t, gameset["battle_consume_energy"], "key_value")
	for i, m := range morale() {
		if float64(moraleBefore[i]-m) != byBattle {
			t.Errorf("ship %d lost %d morale, the client %v (× 2)", i, moraleBefore[i]-m, byBattle)
		}
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range ids {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000)})
	}
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: enemy.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	if got := float64(afterStart - resources(t, game, c.ID)[ResourceOil]); got != end {
		t.Errorf("on winning %v oil was charged, the client %v (× 2, with the clearing cap %v)", got, end, limitCap)
	}

	// without plans in the bag
	if err := game.DB.Queries.DeleteChapterState(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	before = resources(t, game, c.ID)[ResourceOil]
	if r := leave(1); r.GetResult() == 0 || resources(t, game, c.ID)[ResourceOil] != before {
		t.Errorf("sortie with the plan without having it: result %d, oil %d of %d", r.GetResult(), resources(t, game, c.ID)[ResourceOil], before)
	}
}

// TestOracle_Map_WindowOfEvent: the client does not sortie to a stage of an
// event map (Map:isActivity, expedition_data_by_map type 3, 4, 5 or 8) that
// is not the Archive's (isRemaster) outside inActTime (act_id 0, or its
// activity open: chapterleveldata.lua). For each stage, with the map type
// and act_id from the client's tables and the server's open activities (the
// ones it lists), the engine refuses the same ones; and a sortie to one of
// them is refused without charging.
func TestOracle_Map_WindowOfEvent(t *testing.T) {
	chapters := tableClient(t, "chapter_template")
	maps := tableClient(t, "expedition_data_by_map")
	now := time.Now()
	// the test needs open and closed event stages: if no event is open today,
	// it opens the one of the first event stage
	var first uint32
	someOpen := false
	for _, id := range numericKeys(chapters) {
		if chapterTemplates[uint32(id)] == nil || isRemasterChapter(uint32(id)) {
			continue
		}
		row := chapters[strconv.Itoa(id)].(map[string]any)
		kind := number(t, maps[strconv.Itoa(int(number(t, row, "map")))], "type")
		act := uint32(number(t, row, "act_id"))
		if !slices.Contains([]float64{3, 4, 5, 8}, kind) || act == 0 {
			continue
		}
		if _, theOpen := openActivity(act, now); theOpen {
			someOpen = true
			break
		}
		if _, exists := activityConfigs[act]; exists && first == 0 {
			first = act
		}
	}
	if !someOpen && first != 0 {
		old := activityConfigs[first]
		theOpen := old
		theOpen.Time = gamedata.Window{Always: true}
		activityConfigs[first] = theOpen
		t.Cleanup(func() { activityConfigs[first] = old })
	}
	var theClosed uint32
	theOpen2, theClosed2 := 0, 0
	for _, id := range numericKeys(chapters) {
		template := chapterTemplates[uint32(id)]
		if template == nil {
			continue
		}
		row := chapters[strconv.Itoa(id)].(map[string]any)
		kind := number(t, maps[strconv.Itoa(int(number(t, row, "map")))], "type")
		act := number(t, row, "act_id")
		want := false
		if slices.Contains([]float64{3, 4, 5, 8}, kind) && !isRemasterChapter(uint32(id)) && act != 0 {
			_, theOpen := openActivity(uint32(act), now)
			want = !theOpen
			if theOpen {
				theOpen2++
			} else {
				theClosed2++
				if theClosed == 0 {
					theClosed = uint32(id)
				}
			}
		}
		if got := eventStageClosed(template, now); got != want {
			t.Errorf("%d (map type %v, act_id %v): closed %v, the client %v", id, kind, act, got, want)
		}
	}
	if theOpen2 == 0 || theClosed2 == 0 {
		t.Fatalf("event stages: %d open and %d closed; the test needs both", theOpen2, theClosed2)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	var ids []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(101171)
		if err != nil {
			return err
		}
		ids = append(ids, ship.GetId())
		return tx.AddResource(ResourceOil, 1000)
	})
	before := resources(t, game, c.ID)[ResourceOil]
	client := fakeClient(c.ID)
	if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(theClosed), Fleet: &protobuf.FLEET_INFO{
		Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ids}},
	}}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_13102](t, client, 13102); r.GetResult() == 0 || resources(t, game, c.ID)[ResourceOil] != before {
		t.Errorf("sortie to %d (event closed): result %d, oil %d of %d", theClosed, r.GetResult(), resources(t, game, c.ID)[ResourceOil], before)
	}
}

// TestEngine_Map_SortieWithShipInCommission: with a ship of the fleet on a
// commission the official server answers 3010 (trackingcommand.lua:
// "levelScene_tracking_error_3001") and charges nothing; without it, it sorties.
func TestEngine_Map_SortieWithShipInCommission(t *testing.T) {
	ctx := context.Background()
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	var ids []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			ids = append(ids, ship.GetId())
		}
		return tx.AddResource(ResourceOil, 1000)
	})
	if err := game.DB.Queries.AddCommission(ctx, db.AddCommissionParams{CommanderID: c.ID, CollectionID: 1}); err != nil {
		t.Fatal(err)
	}
	if err := game.DB.Queries.AddCommissionShip(ctx, db.AddCommissionShipParams{CommanderID: c.ID, CollectionID: 1, Pos: 1, ShipID: ids[1]}); err != nil {
		t.Fatal(err)
	}
	leave := func(ships []uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(101), Fleet: &protobuf.FLEET_INFO{
			Id: proto.Uint32(1), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: ships}},
		}}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_13102](t, client, 13102).GetResult()
	}
	before := resources(t, game, c.ID)[ResourceOil]
	if r := leave(ids); r != 3010 || resources(t, game, c.ID)[ResourceOil] != before {
		t.Errorf("sortie with a ship on a commission: result %d (official 3010), oil %d of %d", r, resources(t, game, c.ID)[ResourceOil], before)
	}
	if r := leave(ids[:1]); r != 0 {
		t.Errorf("sortie without the ship on a commission: result %d", r)
	}
}

// TestEngine_Map_PlanWithBonusOfDay (part C): the client does not let the
// plan be used on a stage with day bonus left (GetActiveSPItemID:
// GetRestDailyBonus > 0); with the bonus spent, it does.
func TestEngine_Map_PlanWithBonusOfDay(t *testing.T) {
	ctx := context.Background()
	var stage *chapterTemplate
	var times uint32
	for _, id := range slices.Sorted(maps.Keys(chapterLoopTemplates)) {
		template := chapterLoopTemplates[id]
		if rest, _ := chapterDailyBonus(template, 0); rest > 0 && stageTakesItem(template, 61001) {
			stage, times = template, rest
			break
		}
	}
	if stage == nil {
		t.Fatal("no stage with a day bonus that accepts the plan")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	if _, err := sortieOperationBuffs(ctx, game.DB.Queries, c.ID, stage, 61001); !refused(err) {
		t.Errorf("%d with a day bonus: the plan goes in (%v), the client does not allow it", stage.id, err)
	}
	progress, err := chapterProgress(ctx, game.DB.Queries, c.ID, stage.id)
	if err != nil {
		t.Fatal(err)
	}
	progress.TodayDefeatCount = times
	if err := game.DB.Queries.SaveChapterProgress(ctx, db.SaveChapterProgressParams(progress)); err != nil {
		t.Fatal(err)
	}
	if buffs, err := sortieOperationBuffs(ctx, game.DB.Queries, c.ID, stage, 61001); err != nil || len(buffs) == 0 {
		t.Errorf("%d with the bonus spent: %v, %v; the client allows the plan", stage.id, buffs, err)
	}
}
