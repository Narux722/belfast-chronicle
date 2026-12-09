package game

// The cruise pass's weeks, META ships in the Tactical Class and their
// research, their repairs in the map's evasion, and the wiki's build times.

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Cruise_WeekFromStartHour: a cruise pass's week n opens n-1
// weeks after the Monday of its start at the start's time of day
// (TimeMgr:GetServerOverWeek), not at that Monday's midnight.
func TestEngine_Cruise_WeekFromStartHour(t *testing.T) {
	official(t)
	start := time.Date(2026, 12, 3, 13, 0, 0, 0, gamedata.Zone())
	config := activityConfig{Type: activityTypeCruise}
	config.Time = gamedata.Window{Start: start, End: start.AddDate(0, 2, 0)}
	anchor := start.AddDate(0, 0, 1-int(serverWeekday(start)))
	if anchor.Equal(periodStart(start, week)) {
		t.Fatal("the start has to be at another hour than the day's start")
	}
	for _, tc := range []struct {
		at   time.Time
		want uint32
	}{
		{start, 1},
		{anchor.Add(week - time.Minute), 1},
		{anchor.Add(week + time.Minute), 2},
		{periodStart(start, week).Add(week + time.Minute), 1}, // the new Monday before the start's hour
		{anchor.Add(3*week + time.Second), 4},
	} {
		if got := cruiseWeeks(config, tc.at); got != tc.want {
			t.Errorf("%v: week %d, the client counts %d", tc.at, got, tc.want)
		}
	}
}

// metaShipOf gives the commander a META ship and returns its row.
func metaShipOf(t *testing.T, game *Game, commanderID uint32) db.Ship {
	t.Helper()
	template := uint32(0)
	for id, stage := range metaBreakouts {
		if stage.BreakoutID != 0 && (template == 0 || id < template) {
			if _, ok := metaShips[id/10]; ok {
				template = id
			}
		}
	}
	if template == 0 {
		t.Skip("no META ship")
	}
	var shipID uint32
	inTx(t, game, commanderID, func(tx *Tx) error {
		info, err := tx.AddShip(template)
		if err == nil {
			shipID = info.GetId()
		}
		return err
	})
	ship, err := game.DB.Queries.GetShip(context.Background(), db.GetShipParams{ID: shipID, CommanderID: commanderID})
	if err != nil {
		t.Fatal(err)
	}
	return ship
}

// TestEngine_Meta_NotInTheClassroom: a META ship can't start an ordinary
// lesson (NewNavalTacticsMediator sends it to its Tactical Research); no
// book is spent.
func TestEngine_Meta_NotInTheClassroom(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ship := metaShipOf(t, game, commander.ID)
	book := uint32(0)
	for id := range lessonBooks {
		book = id
		break
	}
	if book == 0 {
		t.Skip("no lesson book")
	}
	inTx(t, game, commander.ID, func(tx *Tx) error { return tx.AddItem(book, 2) })
	// a skill row for the META ship, so that only the META rule refuses it
	if err := game.DB.Queries.AddShipSkill(context.Background(), db.AddShipSkillParams{ShipID: ship.ID, SkillID: 10410, Level: 1}); err != nil {
		t.Fatal(err)
	}
	skills, err := game.DB.Queries.ListShipSkillsByCommander(context.Background(), commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	// a skill of the ship below its max level, as the client sends it
	skillOf := func(shipID uint32) uint32 {
		for _, s := range skills {
			if s.ShipID == shipID && s.Level < skillMaxLevel(s.SkillID) {
				return s.SkillID
			}
		}
		return 0
	}
	lesson := func(shipID, room uint32) uint32 {
		skill := skillOf(shipID)
		if skill == 0 {
			t.Fatalf("ship %d has no skill to study", shipID)
		}
		client := fakeClient(commander.ID)
		req := &protobuf.CS_22201{ItemId: proto.Uint32(book), RoomId: proto.Uint32(room), ShipId: proto.Uint32(shipID), SkillPos: proto.Uint32(skill)}
		if err := game.handleStartLesson(client, req); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_22202](t, client, 22202).GetResult()
	}
	if r := lesson(ship.ID, 1); r == 0 {
		t.Error("a META ship started an ordinary lesson")
	}
	if got := amountItem(t, game, commander.ID, book); got != 2 {
		t.Errorf("the book was spent: %d left", got)
	}
	// the same request for an ordinary ship starts
	ordinary := uint32(0)
	for _, s := range skills {
		if s.ShipID != ship.ID {
			ordinary = s.ShipID
			break
		}
	}
	if r := lesson(ordinary, 1); r != 0 {
		t.Errorf("an ordinary ship's lesson: result %d", r)
	}
}

// TestEngine_Meta_RepairsAddToProperties: a META ship's repairs and the
// repair_effect milestones its repair rate reached add to its properties
// (MetaCharacter:getAttrAddition); before, none counted.
func TestEngine_Meta_RepairsAddToProperties(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ship := metaShipOf(t, game, commander.ID)
	ctx := context.Background()
	none, err := metaAttrAdditions(ctx, game.DB.Queries, ship)
	if err != nil {
		t.Fatal(err)
	}
	for attr, value := range none {
		if value != 0 {
			t.Errorf("without repairs %s +%v", attr, value)
		}
	}
	config := metaShips[ship.TemplateID/10]
	for _, list := range config.repairs() {
		for _, id := range list {
			if err := game.DB.Queries.AddMetaRepair(ctx, db.AddMetaRepairParams{ShipID: ship.ID, RepairID: id}); err != nil {
				t.Fatal(err)
			}
		}
	}
	all, err := metaAttrAdditions(ctx, game.DB.Queries, ship)
	if err != nil {
		t.Fatal(err)
	}
	lab, err := metaLab()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{}
	for i, list := range config.repairs() {
		for _, id := range list {
			_, value, _ := metaAttrValue(lab.steps[id].EffectAttr)
			want[metaRepairAttrs[i]] += value
		}
	}
	for _, effect := range lab.ships[ship.TemplateID/10].RepairEffect {
		if len(effect) < 2 {
			continue
		}
		for _, pair := range lab.effects[effect[1]].EffectAttr {
			if attr, value, ok := metaAttrValue(pair); ok {
				want[attr] += value
			}
		}
	}
	for attr, value := range want {
		if all[attr] != value {
			t.Errorf("fully repaired, %s +%v, the client adds %v", attr, all[attr], value)
		}
	}
	base := shipBaseProperty(reconShip{ship: ship}, propertyDodge, attributeDodge)
	with := shipBaseProperty(reconShip{ship: ship, meta: all}, propertyDodge, attributeDodge)
	if want[attributeDodge] > 0 && with <= base {
		t.Errorf("evasion %v with the milestones, %v without", with, base)
	}
}

// TestEngine_BuildTimes_WikiCorrects: the wiki's times fill the ships the
// official file lacks (the μ ships, listed with a micro sign on the EN
// wiki) and replace the two collaboration ships it gave a namesake's time.
func TestEngine_BuildTimes_WikiCorrects(t *testing.T) {
	official(t)
	for id, want := range map[uint32]uint32{102321: 4500, 207141: 16200, 10600031: 9223, 11000051: 9500, 301011: 1380} {
		if got := buildTimes[id]; got != want {
			t.Errorf("%d: %d s, the EN wiki says %d", id, got, want)
		}
	}
}

// TestEngine_Meta_NoSwitchToMaxSkill: Tactical Research doesn't switch to a
// skill at its max level (the research screen shows the max panel, not the study
// button) and spends no switch; a skill below it switches.
func TestEngine_Meta_NoSwitchToMaxSkill(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	template := uint32(0)
	for _, id := range slices.Sorted(maps.Keys(metaTacticsSkills)) {
		if len(metaTacticsSkills[id]) >= 2 {
			template = id
			break
		}
	}
	if template == 0 {
		t.Skip("no META ship with two research skills")
	}
	var shipID uint32
	inTx(t, game, commander.ID, func(tx *Tx) error {
		info, err := tx.AddShip(template)
		if err == nil {
			shipID = info.GetId()
		}
		return err
	})
	maxed, open := metaTacticsSkills[template][0], metaTacticsSkills[template][1]
	ctx := context.Background()
	for skill, level := range map[uint32]uint32{maxed: skillMaxLevel(maxed), open: 1} {
		if err := game.DB.Queries.AddShipSkill(ctx, db.AddShipSkillParams{ShipID: shipID, SkillID: skill, Level: level}); err != nil {
			t.Fatal(err)
		}
	}
	switchTo := func(skill uint32) *protobuf.SC_63308 {
		client := fakeClient(commander.ID)
		if err := game.handleMetaTacticsSwitch(client, &protobuf.CS_63307{ShipId: proto.Uint32(shipID), SkillId: proto.Uint32(skill)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_63308](t, client, 63308)
	}
	if r := switchTo(maxed); r.GetResult() == 0 {
		t.Error("switched to a skill at its max level")
	}
	if r := switchTo(open); r.GetResult() != 0 || r.GetSwitchCnt() != metaSwitchesPerDay-1 {
		t.Errorf("switching to a skill below its max: result %d, %d switches left (one spent)", r.GetResult(), r.GetSwitchCnt())
	}
}
