package game

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// The events of the maps, map_event_list and map_event_template
// (chapterevents.go).

// eachStage runs check on every stage the server has, in the modes it has.
func eachStage(check func(id uint32, loop bool, template *chapterTemplate)) {
	for _, loop := range []bool{false, true} {
		templates := chapterTemplates
		if loop {
			templates = chapterLoopTemplates
		}
		for _, id := range slices.Sorted(maps.Keys(templates)) {
			check(id, loop, templates[id])
		}
	}
}

// TestOracle_Map_EventTables: the two tables are the client's.
func TestOracle_Map_EventTables(t *testing.T) {
	for _, name := range []string{"map_event_list", "map_event_template"} {
		if engine, client := tableEngine(t, name), tableClient(t, name); !normalEqual(engine, client) {
			t.Errorf("%s isn't the client's", name)
		}
	}
	if len(mapEvents()) < 800 {
		t.Errorf("only %d events read", len(mapEvents()))
	}
}

// TestEngine_Map_EventMoments: every event a stage has, without a cell and
// whose status needs another before, has its moment in map_events.json: none
// is left where it would never spring without anybody knowing. The fleets the
// moments wait for are the stage's.
func TestEngine_Map_EventMoments(t *testing.T) {
	official(t)
	eachStage(func(id uint32, loop bool, template *chapterTemplate) {
		for _, event := range template.events {
			needs := slices.ContainsFunc(event.status, func(change statusChange) bool { return change.from != 0 })
			if event.spring.when == springOpen && needs {
				t.Errorf("%d loop %v: event %d changes a status another one gives and has no moment", id, loop, event.id)
			}
			if event.spring.when == springStand && !event.hasCell {
				t.Errorf("%d loop %v: event %d springs on a cell it doesn't have", id, loop, event.id)
			}
			for _, expedition := range event.spring.expeditions {
				of := slices.ContainsFunc(template.events, func(other *stageEvent) bool {
					return slices.ContainsFunc(other.fleets, func(fleet eventFleet) bool { return slices.Contains(fleet.expeditions, expedition) })
				}) || slices.ContainsFunc(template.stageBosses, func(boss stageBoss) bool { return boss.expedition == expedition })
				if !of {
					t.Errorf("%d loop %v: event %d waits for fleet %d, which the stage doesn't have", id, loop, event.id, expedition)
				}
			}
		}
	})
	springs, err := mapEventSprings()
	if err != nil {
		t.Fatal(err)
	}
	known := []string{springBattles, springBattle, springDown, springEach, springStand, springNever, springCells}
	for id, spring := range springs {
		if mapEvents()[id] == nil || !slices.Contains(known, spring.when) || spring.when == springBattles && spring.count == 0 ||
			(spring.when == springDown || spring.when == springEach) == (len(spring.expeditions) == 0) ||
			(spring.when == springCells) == (len(spring.cells) == 0) {
			t.Errorf("map_events.json, event %d: %+v", id, spring)
		}
	}
}

// TestEngine_Map_EventFleets: as a stage opens, the fleets of its opening
// events stand on their cells, one of their expeditions each.
func TestEngine_Map_EventFleets(t *testing.T) {
	official(t)
	stages, fleets := 0, 0
	eachStage(func(id uint32, loop bool, template *chapterTemplate) {
		if !slices.ContainsFunc(template.events, func(event *stageEvent) bool { return len(event.fleets) > 0 }) {
			return
		}
		stages++
		session := stageLaidOut(t, id, loop)
		for _, event := range template.events {
			for _, fleet := range event.fleets {
				cell := session.fleetAt(fleet.at[0], fleet.at[1])
				if !session.walkableCell(fleet.at[0], fleet.at[1]) {
					t.Errorf("%d loop %v: event %d's fleet on %v, which isn't walkable", id, loop, event.id, fleet.at)
				}
				there := isFleetCell(cell) && slices.Contains(fleet.expeditions, cell.GetItemId())
				if there != (event.spring.when == springOpen) {
					t.Errorf("%d loop %v: event %d (%q), its fleet on %v: %v", id, loop, event.id, event.spring.when, fleet.at, cell)
				}
				if there {
					fleets++
				}
				for _, expedition := range fleet.expeditions {
					if _, ok := expeditionTemplates[expedition]; !ok {
						t.Errorf("%d loop %v: event %d brings %d, which isn't an expedition", id, loop, event.id, expedition)
					}
				}
			}
		}
	})
	if stages < 60 || fleets < 100 {
		t.Errorf("only %d stages and %d fleets checked", stages, fleets)
	}
}

// TestEngine_Map_SirensBeforeTheWave: an SP stage opens with its Siren fleets,
// as many as battles its wave of common fleets waits for, and has the
// battles its boss asks for.
func TestEngine_Map_SirensBeforeTheWave(t *testing.T) {
	official(t)
	for id, sirens := range map[uint32]int{1450041: 3, 1540041: 3, 1710041: 4, 1720041: 4, 1760041: 3, 1750041: 3, 1500041: 3, 1800041: 4, 1890041: 4, 2080041: 4} {
		for _, loop := range []bool{false, true} {
			template := chapterTemplateFor(id, loop)
			if template == nil || len(template.events) == 0 {
				continue
			}
			session := stageLaidOut(t, id, loop)
			standing := len(escortCells(session))
			for _, fleet := range session.info.GetAiList() { // the ones that move, but the waves' Siren fleets
				if isFleetCell(fleet) && !slices.Contains(template.champions, fleet.GetItemId()) {
					standing++
				}
			}
			if want := sirens + template.escortsOf(0); standing != want {
				t.Errorf("%d loop %v: opens with %d fleets (%d)", id, loop, standing, want)
			}
		}
	}
	session := stageLaidOut(t, 1710041, false)
	group := session.info.MainGroupList[0]
	for battle := 1; battle <= 4; battle++ {
		at := escortCells(session)[0]
		came := beatCell(t, session, group, at[0], at[1])
		if want := map[bool]int{true: 9, false: 0}[battle == 4]; len(came) != want {
			t.Errorf("1710041, battle %d: %d fleets came (%d)", battle, len(came), want)
		}
	}
}

// statusesAfter are the sortie's statuses as it opens and after each of n
// battles, the events' fleets of first (their expeditions) beaten in that
// order and then whatever stands.
func statusesAfter(t *testing.T, id uint32, loop bool, n int, first ...uint32) [][]uint32 {
	t.Helper()
	session := stageLaidOut(t, id, loop)
	list := [][]uint32{slices.Clone(session.info.GetExtraFlagList())}
	for battle := range n {
		var at [2]uint32
		for _, fleet := range session.fleetsOnMap() {
			id := fleet.GetItemId()
			wanted := !isDecoy(id) && !slices.Contains(session.eventExpeditions(), id)
			if battle < len(first) {
				wanted = id == first[battle] && session.broughtTo([2]uint32{fleet.GetPos().GetRow(), fleet.GetPos().GetColumn()})
			}
			if isFleetCell(fleet) && wanted {
				at = [2]uint32{fleet.GetPos().GetRow(), fleet.GetPos().GetColumn()}
			}
		}
		beatCell(t, session, session.info.MainGroupList[0], at[0], at[1])
		list = append(list, slices.Clone(session.info.GetExtraFlagList()))
	}
	return list
}

// broughtTo is whether an event of the stage brings a fleet to a cell: the
// common fleets may be of the same expedition.
func (session *chapterSession) broughtTo(at [2]uint32) bool {
	return slices.ContainsFunc(session.template.events, func(event *stageEvent) bool {
		return slices.ContainsFunc(event.fleets, func(fleet eventFleet) bool { return fleet.at == at })
	})
}

// eventExpeditions are the fleets the stage's events bring.
func (session *chapterSession) eventExpeditions() []uint32 {
	var list []uint32
	for _, event := range session.template.events {
		for _, fleet := range event.fleets {
			list = append(list, fleet.expeditions...)
		}
	}
	return list
}

// TestEngine_Map_EventStatuses: the statuses of the events that follow the
// battles, one stage of each kind.
func TestEngine_Map_EventStatuses(t *testing.T) {
	official(t)
	for name, check := range map[string]struct {
		id    uint32
		loop  bool
		first []uint32
		want  [][]uint32
	}{
		"Land Pulse Device, taken first":          {1770001, false, []uint32{1770302}, [][]uint32{{61}, {62}, {62}}},
		"Land Pulse Device, left standing":        {1770001, false, nil, [][]uint32{{61}, {61}, {61}}},
		"Dragon Palace's Boon":                    {2100382, false, []uint32{1560401}, [][]uint32{{12}, {13}}},
		"the four boons, one by one":              {2100386, false, []uint32{1561404, 1561403}, [][]uint32{{12, 14, 16, 18}, {12, 16, 18, 15}, {16, 18, 15, 13}}},
		"Floating Fortress":                       {1460001, false, []uint32{1490005, 1490008}, [][]uint32{{5}, {5}, {6}}},
		"Radiance, Afterglow from the 4th battle": {2100364, false, nil, [][]uint32{{7}, {7}, {7}, {8}, {8}}},
		"corrosion":                             {2100582, false, nil, [][]uint32{{55}, {56}, {57}, {58}}},
		"corrosion in Clearing Mode, at most 1": {2100582, true, nil, [][]uint32{{55}, {56}, {56}}},
	} {
		if chapterTemplateFor(check.id, check.loop) == nil {
			t.Logf("%s: no stage %d here", name, check.id)
			continue
		}
		got := statusesAfter(t, check.id, check.loop, len(check.want)-1, check.first...)
		for battle, want := range check.want {
			if !slices.Equal(got[battle], want) {
				t.Errorf("%s: after %d battles the statuses %v (%v)", name, battle, got[battle], want)
			}
		}
	}
}

// TestEngine_Map_EventStatusDrawn: the maps of Violet Tempest have the
// mechanic of their own on a first clear and one drawn from their list in
// Clearing Mode [W EN: "the second mechanic is randomized"].
func TestEngine_Map_EventStatusDrawn(t *testing.T) {
	official(t)
	if got := stageLaidOut(t, 2100526, false).info.GetExtraFlagList(); !slices.Equal(got, []uint32{46}) {
		t.Errorf("B3 opens with the statuses %v", got)
	}
	drawn := map[uint32]bool{}
	for range 400 {
		got := stageLaidOut(t, 2100526, true).info.GetExtraFlagList()
		if len(got) != 1 {
			t.Fatalf("B3 cleared opens with the statuses %v", got)
		}
		drawn[got[0]] = true
	}
	if got := slices.Sorted(maps.Keys(drawn)); !slices.Equal(got, []uint32{42, 43, 44, 45, 46, 47, 48, 49}) {
		t.Errorf("B3 cleared draws %v", got)
	}
}

// TestEngine_Map_Lighthouse: a fleet that ends its move on the lighthouse of
// 14-1, 14-3 and 14-4 takes it, in both modes: its cell goes out, which is
// when the client says so, and the sortie gets the status with its buff (20,
// strategy 14). It is taken once.
func TestEngine_Map_Lighthouse(t *testing.T) {
	official(t)
	for id, at := range map[uint32][2]uint32{1401: {4, 5}, 1403: {8, 10}, 1404: {9, 1}, 11401: {4, 5}, 11403: {8, 10}, 11404: {9, 1}} {
		for _, loop := range []bool{false, true} {
			if chapterTemplateFor(id, loop) == nil {
				continue
			}
			session := stageLaidOut(t, id, loop)
			var light *protobuf.CHAPTERCELLINFO_P13
			for _, cell := range session.info.GetCellList() {
				if cell.GetItemType() == attachStory && cell.GetItemData() == eventTrigger && cell.GetPos().GetRow() == at[0] && cell.GetPos().GetColumn() == at[1] {
					light = cell
				}
			}
			if light == nil || light.GetItemFlag() != cellFlagTriggerActive {
				t.Fatalf("%d loop %v: no lighthouse on %v: %v", id, loop, at, light)
			}
			if cell := session.cell(at[0], at[1]); cell == nil || cell == light {
				t.Fatalf("%d loop %v: the lighthouse stands in place of its cell", id, loop)
			}
			group := session.info.MainGroupList[0]
			session.standOnEvent(group)
			if len(session.takeNewCells()) != 0 || slices.Contains(session.info.GetExtraFlagList(), 20) {
				t.Errorf("%d loop %v: taken from the fleet's start", id, loop)
			}
			group.Pos = cellPos(at[0], at[1])
			for range 2 {
				session.standOnEvent(group)
			}
			cells := session.takeNewCells()
			if len(cells) != 1 || cells[0].GetItemFlag() != cellFlagTriggerDisabled || !slices.Equal(session.info.GetExtraFlagList(), []uint32{20}) {
				t.Errorf("%d loop %v: on it, the cells %v and the statuses %v", id, loop, cells, session.info.GetExtraFlagList())
			}
		}
	}
}

// TestEngine_Map_Decoys: the decoys of Rondo at Rainbow's End, five in the
// sortie [W EN], leave the map without a battle; nothing else does.
func TestEngine_Map_Decoys(t *testing.T) {
	official(t)
	for _, id := range []uint32{2100501, 2100504, 2100511, 2100514} {
		session := stageLaidOut(t, id, false)
		group, decoys, battles := session.info.MainGroupList[0], 0, 0
		for ; battles < 30; battles++ {
			var fight *[2]uint32
			for _, at := range escortCells(session) {
				if isDecoy(session.cell(at[0], at[1]).GetItemId()) {
					decoys++
					beatCell(t, session, group, at[0], at[1])
				} else {
					fight = &at
				}
			}
			if fight == nil {
				break
			}
			group.Pos = cellPos(fight[0], fight[1])
			if reply := session.clearDecoy(group.GetId()); reply.GetResult() == 0 {
				t.Fatalf("%d: a fleet to fight cleared as a decoy", id)
			}
			beatCell(t, session, group, fight[0], fight[1])
		}
		if decoys != 5 || session.info.GetKillCount() != uint32(battles) {
			t.Errorf("%d: %d decoys (5), %d battles counted of %d", id, decoys, session.info.GetKillCount(), battles)
		}
	}
}

// TestEngine_Map_EventsSavedSortie: a sortie saved before the server had the
// events gets them once: the fleets it lacks, not the ones it had, and what
// the login tells is what is kept.
func TestEngine_Map_EventsSavedSortie(t *testing.T) {
	official(t)
	ctx := context.Background()
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	// old lays a stage out as it was, without its events.
	old := func(id uint32) *chapterSession {
		session := stageLaidOut(t, id, false)
		for _, event := range session.template.events {
			for _, fleet := range event.fleets {
				setCell(session.cell(fleet.at[0], fleet.at[1]), attachNone, 0, cellFlagActive)
			}
		}
		session.info.CellList = slices.DeleteFunc(session.info.CellList, func(cell *protobuf.CHAPTERCELLINFO_P13) bool { return cell.GetItemType() == attachStory })
		session.info.ExtraFlagList = nil
		session.ambushed = slices.DeleteFunc(session.ambushed, func(pair [2]uint32) bool { return pair[0] == markEvents || pair[0]&markSprung != 0 })
		return session
	}
	back := func(session *chapterSession) *chapterSession {
		t.Helper()
		if err := session.save(ctx, game.DB.Queries, cmd); err != nil {
			t.Fatal(err)
		}
		told, err := currentChapter(ctx, game.DB.Queries, cmd)
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := loadChapter(ctx, game.DB.Queries, cmd)
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(told.GetCurrentChapter(), loaded.info) {
			t.Error("the login tells one map and the server keeps another")
		}
		return loaded
	}

	if got := escortCells(back(old(1710041))); len(got) != 4 {
		t.Errorf("1710041 saved without its Siren fleets comes back with %v", got)
	}

	// 15-4 with one of its aviation fleets down and the statuses of before
	session := old(1504)
	setCell(session.cell(8, 10), attachEnemy, 154030, cellFlagActive)
	setCell(session.cell(1, 1), attachEnemy, 154310, cellFlagDisabled)
	setCell(session.cell(9, 11), attachEnemy, 154310, cellFlagActive)
	session.info.ExtraFlagList = []uint32{101}
	fleets := escortCells(session)
	loaded := back(session)
	if got := escortCells(loaded); !slices.Equal(got, fleets) {
		t.Errorf("15-4 comes back with fleets on %v (%v)", got, fleets)
	}
	if got := loaded.info.GetExtraFlagList(); !slices.Equal(got, []uint32{103}) {
		t.Errorf("15-4 with one aviation fleet down: the statuses %v", got)
	}

	// 16-3 with its twelve fleets there from the start, two of them down
	session = old(1603)
	for _, event := range session.template.events {
		for _, fleet := range event.fleets {
			setCell(session.cell(fleet.at[0], fleet.at[1]), attachEnemy, 162002, cellFlagActive)
		}
	}
	for _, at := range [][2]uint32{{1, 1}, {5, 3}} {
		session.cell(at[0], at[1]).ItemFlag = proto.Uint32(cellFlagDisabled)
	}
	session.info.KillCount = proto.Uint32(2)
	session.setMarker(markBattles, 2)
	if got := escortCells(back(session)); len(got) != 10 {
		t.Errorf("16-3 comes back with %d fleets (10)", len(got))
	}
}

// TestEngine_Map_BossComesOut: with its battles won, the boss comes out on its
// only cell over a wreck and under a fleet that waits for it there, and beside
// it with an enemy on it. The SP of Effulgence Before Eclipse opens with a
// fleet on that cell.
func TestEngine_Map_BossComesOut(t *testing.T) {
	official(t)
	for _, loop := range []bool{false, true} {
		for _, there := range []string{"a wreck", "a fleet", "an enemy"} {
			session := stageLaidOut(t, 1750041, loop)
			enemy := session.enemyAt(2, 2)
			if enemy.GetItemId() != 1754301 {
				t.Fatalf("loop %v: %v on the boss's cell as the map opens", loop, enemy)
			}
			if there != "an enemy" {
				enemy.ItemFlag = proto.Uint32(cellFlagDisabled)
			}
			if there == "a fleet" {
				session.info.MainGroupList[0].Pos = cellPos(2, 2)
			}
			if boss := session.spawnBoss(); boss != nil {
				t.Fatalf("loop %v: the boss is out before its battles", loop)
			}
			session.info.KillCount = proto.Uint32(session.template.bossRefresh)
			boss := session.spawnBoss()
			if boss == nil {
				t.Fatalf("loop %v, with %s on its cell: no boss", loop, there)
			}
			away := absDiff(boss.GetPos().GetRow(), 2) + absDiff(boss.GetPos().GetColumn(), 2)
			if boss.GetItemType() != attachBoss || there == "an enemy" && away != 1 || there != "an enemy" && away != 0 {
				t.Errorf("loop %v, with %s on its cell: the boss on %v", loop, there, boss.GetPos())
			}
			if there == "an enemy" && session.enemyAt(2, 2) != enemy {
				t.Errorf("loop %v: the enemy of the boss's cell is gone", loop)
			}
			if session.spawnBoss() != nil {
				t.Errorf("loop %v, with %s on its cell: two bosses", loop, there)
			}
		}
	}
}

// TestEngine_Map_Portals: each portal of the maps stands on its cell as the
// client reads it and takes a fleet that ends its move on it to the other
// side, a cell it can stand on, unless another fleet is there; the submarine
// fleet sent to one goes through too. One it only passes over doesn't.
func TestEngine_Map_Portals(t *testing.T) {
	official(t)
	portals := 0
	eachStage(func(id uint32, loop bool, template *chapterTemplate) {
		for _, event := range template.events {
			if event.kind != eventPortal || !event.hasCell { // the zones of a map are of the kind too, without a cell
				continue
			}
			portals++
			session := stageLaidOut(t, id, loop)
			cell := session.cell(event.at[0], event.at[1])
			if cell.GetItemType() != attachStory || cell.GetItemId() != event.id || cell.GetItemData() != eventPortal || cell.GetItemFlag() != cellFlagTriggerActive {
				t.Fatalf("%d: portal %d on the map as %v", id, event.id, cell)
			}
			if event.jump == nil || event.jumpSub == nil || !session.walkableCell(event.jump[0], event.jump[1]) || !session.walkableCell(event.at[0], event.at[1]) {
				t.Fatalf("%d: portal %d leads to %v", id, event.id, event.jump)
			}
			group, other := session.info.MainGroupList[0], session.info.MainGroupList[1]
			group.Pos = cellPos(event.at[0], event.at[1])
			other.Pos = cellPos(event.jump[0], event.jump[1])
			if session.jumpPortal(group); group.GetPos().GetRow() != event.at[0] || group.GetPos().GetColumn() != event.at[1] {
				t.Errorf("%d: portal %d takes a fleet onto another", id, event.id)
			}
			other.Pos = cellPos(event.at[0], event.at[1])
			if session.jumpPortal(group); group.GetPos().GetRow() != event.jump[0] || group.GetPos().GetColumn() != event.jump[1] {
				t.Errorf("%d: portal %d leaves a fleet on %v", id, event.id, group.GetPos())
			}
		}
	})
	if portals < 30 {
		t.Errorf("only %d portals", portals)
	}
}
