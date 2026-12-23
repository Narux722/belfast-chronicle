package game

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// The client's medals the server counts from what the commander does
// (medal_template).
const (
	medalVictories = 10011 // Naval Service Medal
	dailyMedal     = 10021 // Naval Devotion Medal
	medalShipsMap  = 10031 // Seaborne Explorer Medal
	medalAffinity  = 10051 // Rose Vows Award
)

// progressMedal is the progress the game would receive for a medal level.
func progressMedal(t *testing.T, game *Game, commanderID, id uint32) uint32 {
	t.Helper()
	state, err := loadTrophyState(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	return state.info(id).GetProgress()
}

// TestOracle_Medals_Types: the four general medals have in the client the
// target type and the target the server counts. Of count_inherit, a field
// no client script reads, only that it does not contradict the wikis' rules
// is checked: it names the next level in the daily-mission and map-ship
// ones and is 0 in the faction EXP ones; it is also 0 in the victories and
// affinity ones, which keep their count, so the rule does not come from that
// field.
func TestOracle_Medals_Types(t *testing.T) {
	client := tableClient(t, "medal_template")
	theRow := func(id string) map[string]any {
		row, _ := client[id].(map[string]any)
		if row == nil {
			t.Fatalf("medal_template %s: not in the client", id)
		}
		return row
	}
	number := func(v any) float64 {
		switch n := v.(type) {
		case float64:
			return n
		case string:
			var f float64
			for _, c := range n {
				if c < '0' || c > '9' {
					return -1
				}
				f = f*10 + float64(c-'0')
			}
			return f
		}
		return -1
	}
	for id, want := range map[string][3]float64{
		"10011": {medalTargetSortieWins, 0, 2000},
		"10021": {medalTargetDailyTasks, 0, 100},
		"10031": {medalTargetStageShips, 5, 1},
		"10051": {medalTargetAffinity, 10000, 10},
	} {
		row := theRow(id)
		if number(row["target_type"]) != want[0] || number(row["target_id"]) != want[1] || number(row["target_num"]) != want[2] {
			t.Errorf("medal_template %s: type %v, target %v, amount %v; wanted %v", id, row["target_type"], row["target_id"], row["target_num"], want)
		}
	}
	if number(theRow("10021")["count_inherit"]) != 10022 || number(theRow("10031")["count_inherit"]) != 10032 {
		t.Error("the daily-mission and map-ship medals inherit the count to the next level")
	}
	for _, id := range []string{"100631", "100632", "100731", "100931"} {
		if row := theRow(id); number(row["target_type"]) != medalTargetNationExp || number(row["count_inherit"]) != 0 {
			t.Errorf("medal_template %s: type %v, count_inherit %v", id, row["target_type"], row["count_inherit"])
		}
	}
	if number(theRow("10011")["count_inherit"]) != 0 || number(theRow("10051")["count_inherit"]) != 0 {
		t.Error("count_inherit stopped being 0 in the victories and affinity medals: check what the field says")
	}
	// the server found them all
	views := map[uint32]bool{}
	for _, medal := range countedMedals() {
		views[medal.id] = true
	}
	for _, id := range []uint32{medalVictories, dailyMedal, medalShipsMap, medalAffinity} {
		if !views[id] {
			t.Errorf("medal %d is not among those the server counts: %v", id, countedMedals())
		}
	}
	// SSR is rarity 5 of the ships
	if got := countedMedals(); len(got) == 0 {
		t.Fatal("no medals")
	}
}

// TestEngine_Medals_Counted: the sorties' victories, the claimed daily
// missions (not an event's) and the SSR ships a map drops (not those of
// another rarity) advance their medal, and the game receives the progress
// (SC_17002).
func TestEngine_Medals_Counted(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())

	ssr, rare := uint32(0), uint32(0)
	for id, template := range shipTemplates {
		if _, ok := ownableShips[id]; !ok {
			continue
		}
		switch {
		case template.Rarity == 5 && (ssr == 0 || id < ssr):
			ssr = id
		case template.Rarity == 3 && (rare == 0 || id < rare):
			rare = id
		}
	}
	if ssr == 0 || rare == 0 {
		t.Fatal("no ships of rarity 5 and 3 in the data")
	}
	ship := func(id uint32) []*protobuf.DROPINFO {
		return []*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeShip), Id: proto.Uint32(id), Number: proto.Uint32(1)}}
	}

	_, pushes := inTx(t, game, commander.ID, func(tx *Tx) error {
		tx.event(sortieEvents(systemScenario, true)...)
		tx.event(sortieEvents(systemScenario, true)...)
		tx.event(sortieEvents(systemRoutine, false)...)                         // lost: not a victory
		tx.event(TaskEvent{SubType: TaskSubWin, Count: 1})                      // Operation Siren: not a sortie
		tx.event(taskClaimEvents(7203)...)                                      // a daily mission
		tx.event(taskClaimEvents(7201)...)                                      // another
		tx.event(TaskEvent{SubType: TaskSubClaimTask, Target: 31013, Count: 1}) // an event one: does not count for the medal
		tx.event(stageShipEvents(ship(ssr), ship(rare))...)
		return nil
	})
	for id, want := range map[uint32]uint32{medalVictories: 2, dailyMedal: 2, medalShipsMap: 1} {
		if got := progressMedal(t, game, commander.ID, id); got != want {
			t.Errorf("medal %d: %d, wanted %d", id, got, want)
		}
	}
	notified := map[uint32]uint32{}
	for _, push := range pushes {
		if msg, ok := push.(*protobuf.SC_17002); ok {
			for _, info := range msg.GetProgressList() {
				notified[info.GetId()] = info.GetProgress()
			}
		}
	}
	if notified[medalVictories] != 2 || notified[dailyMedal] != 2 || notified[medalShipsMap] != 1 {
		t.Errorf("SC_17002: %v", notified)
	}
	// the three medals that changed go in a single notice
	notices := 0
	for _, push := range pushes {
		if _, ok := push.(*protobuf.SC_17002); ok {
			notices++
		}
	}
	if notices != 1 {
		t.Errorf("%d SC_17002 for one request, wanted 1", notices)
	}
}

// TestEngine_Medals_ExpOfAnyStar: a battle's EXP carries the ship's faction
// whatever its stars (a template that is not the 1-star one, a retrofit),
// and the Archive knows a group's faction even if it has no 1-star template.
func TestEngine_Medals_ExpOfAnyStar(t *testing.T) {
	official(t)
	var other uint32 // a Royal Navy template that is not the first star
	for _, id := range slices.Sorted(maps.Keys(ownableShips)) {
		if id%10 != 1 && ownableShips[id].Nationality == 2 {
			other = id
			break
		}
	}
	if other == 0 {
		t.Fatal("no Royal Navy templates of more than one star")
	}
	if _, first := shipTemplates[other]; first {
		t.Fatalf("template %d is a first star", other)
	}
	ship := db.Ship{ID: 7, TemplateID: other, Level: 10, MaxLevel: 70, Energy: 150}
	stats := []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(7)}}
	got := settleBattleShips(stats, map[uint32]db.Ship{7: ship}, func(db.Ship) uint32 { return 120 }, true, 7, 7)
	if len(got.events) != 1 || got.events[0].SubType != TaskSubSortieExp || got.events[0].Count != 120 || got.events[0].Nation != 2 {
		t.Fatalf("EXP event of template %d: %+v", other, got.events)
	}
	// the Archive gives each group's faction: the game's Archive's
	client := tableClient(t, "ship_data_group")
	seen := 0
	for _, theRow := range client {
		row, _ := theRow.(map[string]any)
		group, _ := row["group_type"].(float64)
		nation, _ := row["nationality"].(float64)
		if row == nil || group == 0 {
			continue
		}
		seen++
		if got := groupNationalities()[uint32(group)]; float64(got) != nation {
			t.Fatalf("group %v: faction %d on the server, %v in the client", group, got, nation)
		}
	}
	if seen < 500 {
		t.Fatalf("only %d groups in ship_data_group", seen)
	}
}

// shipsOfNation are Archive groups of a nationality, in order.
func shipsOfNation(t *testing.T, nationID uint32, howMany int) []uint32 {
	t.Helper()
	var groups []uint32
	for group := uint32(10000); group < 100000 && len(groups) < howMany; group++ {
		if archiveGroups[group] && groupNationalities()[group] == nationID {
			groups = append(groups, group)
		}
	}
	if len(groups) < howMany {
		t.Fatalf("only %d groups of nationality %d", len(groups), nationID)
	}
	return groups
}

// TestEngine_Medals_Archive: affinity 100 and the faction medals come from
// the Archive: each ship once, with its best level and affinity, even if the
// commander no longer has it.
func TestEngine_Medals_Archive(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	var nation nationTrophy
	for _, n := range nationTrophies {
		if n.nationality == 2 { // Royal Navy: the test's starter ship is from another
			nation = n
		}
	}
	if nation.level120 == 0 || nation.intimacy == 0 || nation.level == 0 {
		t.Fatalf("no faction medal for nationality 2: %+v", nation)
	}
	groups := shipsOfNation(t, 2, 3)
	// three ships in the Archive (none in the dock): two with affinity 100 or
	// more, two at the medal's level
	for i, login := range []struct{ affinity, theLevel uint32 }{{10000, nation.level}, {15000, nation.level + 5}, {9999, 1}} {
		if _, err := game.DB.AddShipGroup(ctx, db.AddShipGroupParams{CommanderID: commander.ID, GroupID: groups[i], IntimacyMax: login.affinity, LvMax: login.theLevel, Star: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := refreshTrophies(ctx, game.DB.Queries, commander.ID); err != nil {
		t.Fatal(err)
	}
	if got := progressMedal(t, game, commander.ID, medalAffinity); got != 2 {
		t.Errorf("ships with affinity 100: %d, wanted 2", got)
	}
	if got := progressMedal(t, game, commander.ID, nation.level120); got != 2 {
		t.Errorf("faction ships at level %d: %d, wanted 2", nation.level, got)
	}
	if got := progressMedal(t, game, commander.ID, nation.intimacy); got != 10000+15000+9999 {
		t.Errorf("faction affinity: %d", got)
	}
}

// TestEngine_Medals_ArchiveAtOnce: what raises the Archive outside of a battle
// (a new ship, a gift, EXP Data Packs) tells the client of the medals counted
// from it in the same request, and what doesn't raise it tells of none.
func TestEngine_Medals_ArchiveAtOnce(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	var nation nationTrophy
	for _, n := range nationTrophies {
		if n.nationality == 2 {
			nation = n
		}
	}
	told := func(name string, fn func(tx *Tx) error) map[uint32]uint32 {
		t.Helper()
		tx, pushes := inTx(t, game, commander.ID, fn)
		progress := map[uint32]uint32{}
		for _, push := range append(pushes, tx.pushes...) {
			if medals, ok := push.(*protobuf.SC_17002); ok {
				for _, info := range medals.GetProgressList() {
					progress[info.GetId()] = info.GetProgress()
				}
			}
		}
		if len(progress) > 0 {
			state, err := loadTrophyState(ctx, game.DB.Queries, commander.ID)
			if err != nil {
				t.Fatal(err)
			}
			for id, got := range progress {
				if want := state.info(id).GetProgress(); got != want {
					t.Errorf("%s: medal %d told %d, kept %d", name, id, got, want)
				}
			}
		}
		return progress
	}
	template := shipsOfNation(t, 2, 1)[0]*10 + 1
	var ship db.Ship
	got := told("a new ship", func(tx *Tx) error {
		info, err := tx.AddShip(template)
		if err != nil {
			return err
		}
		ship, err = tx.GetShip(ctx, db.GetShipParams{ID: info.GetId(), CommanderID: commander.ID})
		return err
	})
	if got[nation.intimacy] != ship.Intimacy || ship.Intimacy == 0 {
		t.Errorf("a new ship: the faction's affinity told %v, the ship has %d", got, ship.Intimacy)
	}
	ship.Intimacy = 10000
	got = told("affinity", func(tx *Tx) error { return tx.saveDormShip(ship) })
	if got[nation.intimacy] != 10000 || got[medalAffinity] != 1 {
		t.Errorf("affinity 100: told %v", got)
	}
	ship.Level = nation.level
	got = told("a level", func(tx *Tx) error { return tx.saveShipGrowth(ship) })
	if got[nation.level120] != 1 {
		t.Errorf("level %d: told %v", nation.level, got)
	}
	if got = told("the same ship again", func(tx *Tx) error { return tx.saveDormShip(ship) }); len(got) != 0 {
		t.Errorf("nothing rose and it told %v", got)
	}
}

// TestEngine_Medals_ExpByLevel: the battle EXP of a faction's ships goes to
// the medal of the level being earned, and the next level starts from zero
// when the previous one is claimed.
func TestEngine_Medals_ExpByLevel(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	levels := nationExpMedals()[2]
	if len(levels) < 2 {
		t.Fatalf("nationality 2's faction medal has %d levels", len(levels))
	}
	win := func(exp uint32) {
		t.Helper()
		inTx(t, game, commander.ID, func(tx *Tx) error {
			tx.event(TaskEvent{SubType: TaskSubSortieExp, Count: exp, Nation: 2})
			tx.event(TaskEvent{SubType: TaskSubSortieExp, Count: 7, Nation: 3}) // another faction
			return nil
		})
	}
	win(1000)
	win(500)
	if got := progressMedal(t, game, commander.ID, levels[0][1]); got != 1500 {
		t.Fatalf("EXP of the first level: %d, wanted 1500", got)
	}
	if got := progressMedal(t, game, commander.ID, levels[1][1]); got != 0 {
		t.Fatalf("the second level already has EXP without the first claimed: %d", got)
	}
	// with the first level claimed, the new EXP is the second's
	if _, err := game.DB.ClaimTrophy(ctx, db.ClaimTrophyParams{CommanderID: commander.ID, TrophyID: levels[0][0], ClaimedAt: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	win(300)
	if got := progressMedal(t, game, commander.ID, levels[0][1]); got != 1500 {
		t.Errorf("EXP of the first level after claiming it: %d, wanted 1500", got)
	}
	if got := progressMedal(t, game, commander.ID, levels[1][1]); got != 300 {
		t.Errorf("EXP of the second level: %d, wanted 300", got)
	}
}

// TestEngine_Medals_BooksAndGifts: EXP Data Packs used on a ship (CS_22011) and a
// gift given to it (CS_15002) raise its entry of the Archive, and the medals
// counted from it come with the answer.
func TestEngine_Medals_BooksAndGifts(t *testing.T) {
	official(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	at := slices.IndexFunc(nationTrophies, func(n nationTrophy) bool { return n.nationality == 2 })
	if at < 0 {
		t.Fatal("no faction medal for nationality 2")
	}
	nation := nationTrophies[at]
	var ship db.Ship
	inTx(t, game, c.ID, func(tx *Tx) error {
		info, err := tx.AddShip(shipsOfNation(t, 2, 1)[0]*10 + 1)
		if err != nil {
			return err
		}
		if ship, err = tx.GetShip(tx.ctx, db.GetShipParams{ID: info.GetId(), CommanderID: c.ID}); err != nil {
			return err
		}
		curve := shipLevelExp
		if shipLevelings[ship.TemplateID].ur {
			curve = shipLevelExpUR
		}
		// one book and one gift short
		ship.Level, ship.MaxLevel, ship.Exp, ship.Intimacy = nation.level-1, nation.level+5, curve[nation.level-2]-1, maxIntimacy-1
		if err := tx.saveShipGrowth(ship); err != nil {
			return err
		}
		return tx.saveDormShip(ship)
	})
	medals := func(client *connection.Client) map[uint32]uint32 {
		progress := map[uint32]uint32{}
		for _, sent := range sentPackets(t, client) {
			if message, ok := sent.Msg.(*protobuf.SC_17002); ok {
				for _, info := range message.GetProgressList() {
					progress[info.GetId()] = info.GetProgress()
				}
			}
		}
		return progress
	}

	book := sortedKeys(shipExpBooks)[0]
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddItem(book, 1) })
	client := fakeClient(c.ID)
	if err := game.handleUseShipExpBooks(client, &protobuf.CS_22011{ShipId: proto.Uint32(ship.ID), Books: []*protobuf.ITEM_INFO{{Id: proto.Uint32(book), Num: proto.Uint32(1)}}}); err != nil {
		t.Fatal(err)
	}
	if result := firstOne[*protobuf.SC_22012](t, client, 22012).GetResult(); result != 0 {
		t.Fatalf("the book: result %d", result)
	}
	if got := medals(client); got[nation.level120] != 1 {
		t.Errorf("a book up to level %d: told %v", nation.level, got)
	}

	gift := uint32(0)
	for id, use := range itemUses {
		if use.usage == usageShipGift && use.affection > 0 && !slices.Contains(giftDislikes[ship.TemplateID], id) && (gift == 0 || id < gift) {
			gift = id
		}
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddItem(gift, 1) })
	client = fakeClient(c.ID)
	if err := game.handleUseItem(client, &protobuf.CS_15002{Id: proto.Uint32(gift), Count: proto.Uint32(1), Arg: []uint32{ship.ID}}); err != nil {
		t.Fatal(err)
	}
	if result := firstOne[*protobuf.SC_15003](t, client, 15003).GetResult(); result != 0 {
		t.Fatalf("the gift: result %d", result)
	}
	if got := medals(client); got[medalAffinity] != 1 {
		t.Errorf("a gift up to affinity 100: told %v", got)
	}
}
