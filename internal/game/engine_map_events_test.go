package game

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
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
	known := []string{springBattles, springBattle, springDown, springEach, springStand, springNever, springCells, springBoss, springStory, springMoves, springStatus, springAfter, springSteps, springTool, springSite, springMove, springTurn}
	for id, spring := range springs {
		if mapEvents()[id] == nil || !slices.Contains(known, spring.when) || spring.when == springBattles && spring.count == 0 ||
			(spring.when == springDown || spring.when == springEach) == (len(spring.expeditions) == 0) ||
			(spring.when == springCells) == (len(spring.cells) == 0) || (spring.when == springStatus) == (len(spring.statuses) == 0) ||
			(spring.when == springStory) == (mapEvents()[spring.story] == nil || mapEvents()[spring.story].kind != eventStory) ||
			(spring.when == springMoves || spring.when == springSteps || spring.when == springMove) && spring.count == 0 || (spring.when == springAfter) == (mapEvents()[spring.after] == nil) || (spring.when == springTool) == (spring.tool == 0) {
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

// TestEngine_Map_ObstaclesOpen: every obstacle of every stage closes its cell
// as the client says, has a moment to open and is open when its stage is
// played to the end; no stage's boss is left behind one.
func TestEngine_Map_ObstaclesOpen(t *testing.T) {
	official(t)
	obstacles := 0
	eachStage(func(id uint32, loop bool, template *chapterTemplate) {
		stage := 0
		for _, event := range template.events {
			if event.kind == eventObstacle {
				stage++
			}
		}
		if stage == 0 {
			return
		}
		obstacles += stage
		session := stageLaidOut(t, id, loop)
		for _, event := range template.events {
			if event.kind != eventObstacle {
				continue
			}
			cell := session.cell(event.at[0], event.at[1])
			if cell.GetItemType() != attachStory || cell.GetItemId() != event.id || cell.GetItemData() != eventObstacle || cell.GetItemFlag() != event.flag {
				t.Errorf("%d loop %v: obstacle %d opens as %v", id, loop, event.id, cell)
			}
			if blocked := session.blocked(event.at[0], event.at[1]); blocked != (event.flag == cellFlagTriggerActive) {
				t.Errorf("%d loop %v: obstacle %d with flag %d blocks: %v", id, loop, event.id, event.flag, blocked)
			}
			group := session.info.MainGroupList[0]
			if path := session.findPath(group.GetPos().GetRow(), group.GetPos().GetColumn(), event.at[0], event.at[1]); event.flag == cellFlagTriggerActive && path != nil {
				t.Errorf("%d loop %v: a way into obstacle %d", id, loop, event.id)
			}
		}
	})
	if obstacles < 200 {
		t.Errorf("only %d obstacles", obstacles)
	}
}

// TestEngine_Map_Labyrinth: the walls of Daedalian Hymn change every 3 moves,
// the three sets in turn, and with them the status the client draws them by.
func TestEngine_Map_Labyrinth(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 2100404, false)
	group := session.info.MainGroupList[0]
	up := func() []uint32 {
		var list []uint32
		for _, event := range session.template.events {
			if event.kind == eventObstacle && session.blocked(event.at[0], event.at[1]) {
				list = append(list, event.id)
			}
		}
		return list
	}
	sets := map[uint32][]uint32{0: {442, 443, 444}, 10: {445, 446, 447}, 11: {448, 449, 450}, 9: {442, 443, 444}}
	for move, status := range []uint32{0, 0, 0, 10, 10, 10, 11, 11, 11, 9, 9, 9, 10} {
		if move > 0 {
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
			session.endMove(group)
			session.springAfterMove()
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
		}
		now := uint32(0)
		if list := session.info.GetExtraFlagList(); len(list) == 1 {
			now = list[0]
		}
		if got := up(); now != status || !slices.Equal(got, sets[status]) {
			t.Errorf("after %d moves: status %d (%d), the walls %v (%v)", move, now, status, got, sets[status])
		}
	}
}

// TestEngine_Map_LabyrinthHasAWay: on every stage whose walls change with the
// moves, a single fleet of the slowest, 3 cells a move, gets to each fleet of
// the map and then to the boss, with the walls the engine puts up at each move.
func TestEngine_Map_LabyrinthHasAWay(t *testing.T) {
	official(t)
	const range3, most = 3, 200
	stages := 0
	eachStage(func(id uint32, loop bool, template *chapterTemplate) {
		session := stageLaidOut(t, id, loop)
		if !session.hasWalls() {
			return
		}
		stages++
		group := session.info.MainGroupList[0]
		at := [2]uint32{group.GetPos().GetRow(), group.GetPos().GetColumn()}
		enemies, boss := map[[2]uint32]bool{}, [2]uint32{}
		for _, grid := range template.grids {
			cell := [2]uint32{grid.row, grid.column}
			switch {
			case grid.kind == gridBoss:
				boss = cell
			case grid.kind == gridEnemy || grid.kind == gridElite || grid.kind == gridChampion || session.enemyAt(grid.row, grid.column) != nil:
				enemies[cell] = true // any cell a fleet may come out on
			}
		}
		var walls []map[[2]uint32]bool // up before each move
		for range most {
			up := map[[2]uint32]bool{}
			for _, event := range template.events {
				if event.kind == eventObstacle && event.spring.when != springCells && session.blocked(event.at[0], event.at[1]) { // the seals of beaten fleets open on the way
					up[event.at] = true
				}
			}
			walls = append(walls, up)
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
			session.springAfterMove()
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
		}
		// next is the nearest goal in moves from at after moves of them: the
		// cells it can be on after each move, an enemy being where a move ends.
		next := func(at [2]uint32, moves int, goal func([2]uint32) bool) ([2]uint32, int, bool) {
			on := map[[2]uint32]bool{at: true}
			for ; moves < most; moves++ {
				after := map[[2]uint32]bool{}
				for start := range on {
					after[start] = true // the other fleet moves
					steps := map[[2]uint32]int{start: 0}
					for queue := [][2]uint32{start}; len(queue) > 0; queue = queue[1:] {
						cell := queue[0]
						if steps[cell] == range3 {
							continue
						}
						for _, delta := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
							to := [2]uint32{uint32(int(cell[0]) + delta[0]), uint32(int(cell[1]) + delta[1])}
							if _, seen := steps[to]; seen || !session.walkableCell(to[0], to[1]) || walls[moves][to] {
								continue
							}
							steps[to] = steps[cell] + 1
							if goal(to) {
								return to, moves + 1, true
							}
							if !enemies[to] {
								after[to] = true
								queue = append(queue, to)
							}
						}
					}
				}
				on = after
			}
			return at, moves, false
		}
		moves, ok := 0, true
		for len(enemies) > 0 {
			if at, moves, ok = next(at, moves, func(cell [2]uint32) bool { return enemies[cell] }); !ok {
				t.Fatalf("%d loop %v: no way to %v with the walls moving", id, loop, enemies)
			}
			delete(enemies, at)
		}
		if _, moves, ok = next(at, moves, func(cell [2]uint32) bool { return cell == boss }); !ok {
			t.Fatalf("%d loop %v: no way to the boss with the walls moving", id, loop)
		}
		t.Logf("%d loop %v: every fleet and the boss in %d moves", id, loop, moves)
	})
	if stages < 4 {
		t.Errorf("only %d stages with walls that move", stages)
	}
}

// TestEngine_Map_Strongholds: Purity takes a quarter of T4's sea with each of
// the four strongholds down (the statuses 25 to 29), and the seal opens with
// the last.
func TestEngine_Map_Strongholds(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 1590004, false)
	group := session.info.MainGroupList[0]
	for down, at := range [][2]uint32{{1, 2}, {5, 8}, {1, 8}, {5, 2}, {}} {
		got := slices.DeleteFunc(slices.Clone(session.info.GetExtraFlagList()), func(status uint32) bool { return status < 25 || status > 29 })
		if !slices.Equal(got, []uint32{25 + uint32(down)}) {
			t.Errorf("with %d strongholds down: the statuses %v", down, got)
		}
		if blocked := session.blocked(2, 5); blocked != (down < 4) {
			t.Errorf("with %d strongholds down the seal closes the way: %v", down, blocked)
		}
		if down < 4 {
			beatCell(t, session, group, at[0], at[1])
		}
	}
}

// TestEngine_Map_Missiles: on Tower of Transcendence's A2 a fleet of the
// enemy's is aimed at as the map opens; every third move the missile lands on
// the 3×3 around where it stood, 10% to every fleet there but the boss, the
// player's too, and another is aimed at. In Clearing Mode only the enemy's
// are hurt.
func TestEngine_Map_Missiles(t *testing.T) {
	official(t)
	for _, loop := range []bool{false, true} {
		session := stageLaidOut(t, 2100422, loop)
		clock := map[bool][]uint32{false: {33, 31, 32, 30, 31, 32, 30}, true: {37, 35, 36, 34, 35, 36, 34}}[loop]
		group := session.info.MainGroupList[0]
		for move, status := range clock {
			aimed := session.aimedAt()
			if len(aimed) != 1 {
				t.Fatalf("loop %v, after %d moves: %d cells aimed at", loop, move, len(aimed))
			}
			if got := session.info.GetExtraFlagList(); !slices.Equal(got, []uint32{status}) {
				t.Errorf("loop %v, after %d moves: the statuses %v (%d)", loop, move, got, status)
			}
			if move == len(clock)-1 {
				break
			}
			at := [2]uint32{aimed[0].GetPos().GetRow(), aimed[0].GetPos().GetColumn()}
			group.Pos = cellPos(at[0], at[1]) // a fleet of the player's right under it
			for _, ship := range group.GetShipList() {
				ship.HpRant = proto.Uint32(fullHP)
			}
			hurt := map[*protobuf.CHAPTERCELLINFO_P13]uint32{}
			for _, fleet := range session.fleetsOnMap() {
				hurt[fleet] = fleet.GetItemData()
			}
			session.newActs = nil
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
			session.springAfterMove()
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
			lands := (move+1)%3 == 0
			if (len(session.newActs) == 1) != lands {
				t.Fatalf("loop %v, move %d: %d impacts", loop, move+1, len(session.newActs))
			}
			for fleet, before := range hurt {
				near := absDiff(fleet.GetPos().GetRow(), at[0]) <= 1 && absDiff(fleet.GetPos().GetColumn(), at[1]) <= 1
				if want := map[bool]uint32{true: 1000, false: 0}[lands && near && strikable(fleet)]; fleet.GetItemData()-before != want {
					t.Errorf("loop %v, move %d: the fleet on %v loses %d (%d)", loop, move+1, fleet.GetPos(), fleet.GetItemData()-before, want)
				}
			}
			for _, ship := range group.GetShipList() {
				if want := map[bool]uint32{true: 9000, false: fullHP}[lands && !loop]; ship.GetHpRant() != want {
					t.Errorf("loop %v, move %d: a ship under it with %d HP (%d)", loop, move+1, ship.GetHpRant(), want)
				}
			}
			if lands {
				act := session.newActs[0]
				if act.GetActType() != 3 || len(act.GetCellFlagList()) != 2 || slices.Contains(act.GetCellFlagList()[0].GetFlagList(), flagAimed) || !slices.Contains(act.GetCellFlagList()[1].GetFlagList(), flagAimed) {
					t.Errorf("loop %v, move %d: the act %v", loop, move+1, act)
				}
			}
		}
	}
}

// TestEngine_Map_Jamming: B3 of Rondo at Rainbow's End goes from one jamming
// to the next with each move.
func TestEngine_Map_Jamming(t *testing.T) {
	official(t)
	session := stageLaidOut(t, 2100506, false)
	for move, status := range []uint32{39, 40, 41, 39, 40} {
		if move > 0 {
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
			session.springAfterMove()
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
		}
		if got := session.info.GetExtraFlagList(); !slices.Equal(got, []uint32{status}) {
			t.Errorf("after %d moves: the statuses %v (%d)", move, got, status)
		}
	}
}

// TestEngine_Map_GatheringSites: each TH map of The Archipelago of Secrets
// brings one site with its boss and it gives the map's three materials, the
// rarest only with the map's tool; the amounts are the wikis'.
func TestEngine_Map_GatheringSites(t *testing.T) {
	official(t)
	ctx := context.Background()
	game := newGame(t)
	for id, want := range map[uint32]struct {
		tool, status uint32
		sites        [2][2]uint32 // without the tool, with it
	}{
		1690021: {4, 50, [2][2]uint32{{0, 5}, {0, 8}}}, 1690022: {3, 51, [2][2]uint32{{6, 4}, {1, 4}}}, 1690023: {2, 52, [2][2]uint32{{5, 4}, {3, 4}}},
		1690024: {1, 53, [2][2]uint32{{4, 6}, {1, 8}}}, 1690025: {5, 54, [2][2]uint32{{4, 6}, {5, 5}}},
	} {
		for with, loop := range []bool{false, true} {
			cmd := newTestCommander(t, game.DB, time.Now()).ID
			if with == 1 {
				if err := game.DB.Queries.AddAtelierItem(ctx, db.AddAtelierItemParams{CommanderID: cmd, ItemID: want.tool, Count: 1}); err != nil {
					t.Fatal(err)
				}
			}
			session := stageLaidOut(t, id, loop)
			if err := session.giveTools(ctx, game.DB.Queries, cmd); err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(session.info.GetExtraFlagList(), want.status); got != (with == 1) {
				t.Errorf("%d: the status of the tool %v, with the tool %v", id, got, with == 1)
			}
			var site *protobuf.CHAPTERCELLINFO_P13
			for battle := 0; site == nil && battle < 20; battle++ {
				var at [2]uint32
				for _, fleet := range session.fleetsOnMap() {
					if isFleetCell(fleet) {
						at = [2]uint32{fleet.GetPos().GetRow(), fleet.GetPos().GetColumn()}
					}
				}
				if _, boss := session.bossCell(); boss {
					t.Fatalf("%d: the boss came without a site", id)
				}
				for _, cell := range beatCell(t, session, session.info.MainGroupList[0], at[0], at[1]) {
					if cell.GetItemType() == attachBox && cell.GetItemId() >= 10135 && cell.GetItemId() <= 10144 {
						site = cell
					}
				}
			}
			if site == nil || [2]uint32{site.GetPos().GetRow(), site.GetPos().GetColumn()} != want.sites[with] {
				t.Fatalf("%d, with the tool %v: the site %v (%v)", id, with == 1, site, want.sites[with])
			}
			if _, boss := session.bossCell(); !boss {
				t.Errorf("%d: a site without the boss", id)
			}
			for range 50 {
				drops := session.gatheringDrops(site.GetItemId())
				if len(drops) != 2+with {
					t.Fatalf("%d, with the tool %v: it gives %v", id, with == 1, drops)
				}
				for rank, limits := range [][2]uint32{{2, 4}, {1, 3}, {1, 1}}[:len(drops)] {
					if drops[rank].GetType() != dropTypeRyza || drops[rank].GetId() != session.template.materials[rank] || drops[rank].GetNumber() < limits[0] || drops[rank].GetNumber() > limits[1] {
						t.Errorf("%d: the material of rank %d: %v", id, rank+1, drops[rank])
					}
				}
			}
		}
	}
}

// TestEngine_Map_Hazard: on B3 of Tower of Transcendence a column from the left
// comes with the 3rd move and with every other one after it, the move after the
// client's notice, and a fleet in the zone as a move ends loses HP, told as the
// client reads it; none is sunk by it, and in Clearing Mode there is no zone.
func TestEngine_Map_Hazard(t *testing.T) {
	official(t)
	for _, loop := range []bool{false, true} {
		session := stageLaidOut(t, 2100427, loop)
		in, out := session.info.MainGroupList[0], session.info.MainGroupList[1]
		in.Pos, out.Pos = cellPos(0, 0), cellPos(0, 11)
		hp := uint32(fullHP)
		for move := uint32(1); move <= 26; move++ {
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
			session.springAfterMove()
			acts := session.hurtInHazard()
			session.info.Round = proto.Uint32(session.info.GetRound() + 1)
			columns := uint32(0)
			for column := range uint32(12) {
				if session.inHazard(5, column) {
					columns++
				}
			}
			want := uint32(0)
			if move >= 3 && !loop {
				want = min((move-1)/2, 12)
			}
			if columns != want || session.inHazard(0, 0) != (want > 0) {
				t.Fatalf("loop %v, after %d moves: %d columns (%d)", loop, move, columns, want)
			}
			if want == 0 {
				if len(acts) > 0 {
					t.Fatalf("loop %v, after %d moves: harm without a zone", loop, move)
				}
				continue
			}
			if hurt := 1 + want/12; uint32(len(acts)) != hurt {
				t.Fatalf("after %d moves: %d fleets hurt (%d)", move, len(acts), hurt)
			}
			hp = max(hp, hazardDamage+1) - hazardDamage
			act := acts[0]
			if act.GetActType() != actTypeHazard || act.GetTargetPos() == nil || !proto.Equal(act.GetAiPos(), in.GetPos()) || len(act.GetShipUpdate()) != len(in.GetShipList()) {
				t.Errorf("after %d moves: the act %v", move, act)
			}
			for _, ship := range in.GetShipList() {
				if ship.GetHpRant() != hp || hp == 0 {
					t.Errorf("after %d moves: a ship with %d HP (%d)", move, ship.GetHpRant(), hp)
				}
			}
		}
	}
}
