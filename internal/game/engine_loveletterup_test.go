package game

// The Sweet Memories delegation (type 133): the character it opens with.

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const loveLetterPage = 50400

// setMainSecretary gives the commander a ship and makes it the main secretary.
func setMainSecretary(t *testing.T, game *Game, commanderID, template uint32) {
	t.Helper()
	inTx(t, game, commanderID, func(tx *Tx) error {
		ship, err := tx.AddShip(template)
		if err != nil {
			return err
		}
		if err := tx.DeleteSecretaries(tx.ctx, commanderID); err != nil {
			return err
		}
		return tx.SetSecretary(tx.ctx, db.SetSecretaryParams{CommanderID: commanderID, Position: 1, ShipID: ship.GetId()})
	})
}

// templateOfGroup is a ship of a group, the least enhanced.
func templateOfGroup(t *testing.T, group uint32) uint32 {
	t.Helper()
	var templates []uint32
	for id := range shipTemplates {
		if shipGroup(id) == group {
			templates = append(templates, id)
		}
	}
	if len(templates) == 0 {
		t.Fatalf("no ship of group %d", group)
	}
	return slices.Min(templates)
}

// TestEngine_LoveLetterUp_OpensWithTheSecretary: "your main secretary will be
// selected by default", the standard form of a Muse or Type II ship, and Akashi
// for a collab's or a special secretary.
func TestEngine_LoveLetterUp_OpensWithTheSecretary(t *testing.T) {
	openTestActivity(t, loveLetterPage, activityTypeLoveLetterUp)
	game := newGame(t)
	var related, standard, without uint32
	groups := map[uint32]bool{}
	for group, character := range loverCharacters {
		groups[group] = true
		for _, other := range character.RelateGroupID {
			groups[other] = true
		}
		if len(character.RelateGroupID) > 0 && (standard == 0 || group < standard) {
			standard, related = group, character.RelateGroupID[0]
		}
	}
	for id := range shipTemplates {
		if group := shipGroup(id); !groups[group] && groups[31201] && group > 10000 && (without == 0 || group < without) {
			without = group
		}
	}
	for _, check := range []struct {
		name          string
		group, target uint32
		special       bool
	}{
		{"a ship with a medal", 20121, 20121, false},
		{"its standard form", related, standard, false},
		{"one without a medal", without, loveLetterAkashi, false},
		{"a special secretary", 20121, loveLetterAkashi, true},
	} {
		t.Run(check.name, func(t *testing.T) {
			c := newTestCommander(t, game.DB, time.Now())
			setMainSecretary(t, game, c.ID, templateOfGroup(t, check.group))
			if check.special {
				if err := game.DB.SetChildDisplay(t.Context(), db.SetChildDisplayParams{ChildDisplay: 1000, ID: c.ID}); err != nil {
					t.Fatal(err)
				}
			}
			info := loginInfo(t, game, c.ID, loveLetterPage)
			if info.GetData1() != check.target || info.GetData3() != 0 {
				t.Errorf("group %d: %d chosen, want %d; %d changes used", check.group, info.GetData1(), check.target, info.GetData3())
			}
		})
	}
}

// TestEngine_LoveLetterUp_ChosenOnce: an account that had nobody gets one, which
// a new secretary doesn't change, and the exp earned before it goes to its medal.
func TestEngine_LoveLetterUp_ChosenOnce(t *testing.T) {
	openTestActivity(t, loveLetterPage, activityTypeLoveLetterUp)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	setMainSecretary(t, game, c.ID, templateOfGroup(t, 20121))
	state := newActivityState(activityConfigs[loveLetterPage])
	state.CommanderID = c.ID
	if err := game.DB.SaveActivity(t.Context(), db.SaveActivityParams(state)); err != nil {
		t.Fatal(err)
	}
	const memories = 120002 // the ones without a daily limit
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddVirtualItem(memories, 30) })
	inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.convertMysteryItems(); return err })
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.addLoveLetterExp(memories, 12, time.Now()) })
	medals, err := game.DB.ListLoveLetterMedals(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(medals) != 1 || medals[0].GroupID != 20121 || medals[0].Exp != 42 {
		t.Errorf("medals %+v, want 42 of 20121", medals)
	}
	setMainSecretary(t, game, c.ID, templateOfGroup(t, 10117))
	if info := loginInfo(t, game, c.ID, loveLetterPage); info.GetData1() != 20121 || info.GetData3() != 0 {
		t.Errorf("another secretary: %d chosen, %d changes used", info.GetData1(), info.GetData3())
	}
}

// sweetMemories are the two items of the page: the one the bosses give, up to a
// number a day, and the one of its daily missions.
const (
	sweetMemories      = 120001
	sweetMemoriesDaily = 120002
)

// memoriesIn is how many of an item a reply's drops have.
func memoriesIn(drops []*protobuf.DROPINFO, item uint32) uint32 {
	total := uint32(0)
	for _, drop := range drops {
		if drop.GetType() == dropTypeVItem && drop.GetId() == item {
			total += drop.GetNumber()
		}
	}
	return total
}

// medalExp is the exp of a character's medal.
func medalExp(t *testing.T, game *Game, commanderID, group uint32) uint32 {
	t.Helper()
	medals, err := game.DB.ListLoveLetterMedals(t.Context(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, medal := range medals {
		if medal.GroupID == group {
			return medal.Exp
		}
	}
	return 0
}

// TestEngine_LoveLetterUp_WhatBossesGive: 14 on chapter 3 to 40 on 16, two more a
// chapter, on the hard maps too, and 2, 4, 6 and 8 on the stages of the boss battle
// that ran with it; twice with the character chosen afloat, in any of its forms.
// Chapters 1 and 2, the other enemies, the Custom Challenge and the page closed
// give none.
func TestEngine_LoveLetterUp_WhatBossesGive(t *testing.T) {
	official(t)
	now := time.Now()
	// the boss of a stage, the last one of the stages with several
	bossOf := func(stage uint32) uint32 {
		template := chapterTemplates[stage]
		switch {
		case template == nil:
			return 0
		case len(template.stageBosses) > 0:
			return template.stageBosses[len(template.stageBosses)-1].expedition
		case len(template.bosses) > 0:
			return template.bosses[0]
		}
		return 0
	}
	gives := func(stage uint32, boss bool, fleet companionFleet) uint32 {
		return memoriesIn(companionTrustDrops(chapterTemplates[stage], bossOf(stage), boss, fleet, now), sweetMemories)
	}
	closeTestActivity(t, loveLetterPage)
	if n := gives(301, true, companionFleet{}); n != 0 {
		t.Errorf("with the page closed, 3-1 gives %d", n)
	}
	openTestActivity(t, loveLetterPage, activityTypeLoveLetterUp)
	for chapter := uint32(1); chapter <= 16; chapter++ {
		want := uint32(0)
		if chapter >= 3 {
			want = 2 * (chapter + 4)
		}
		for stage := uint32(1); stage <= 4; stage++ {
			for _, id := range []uint32{100*chapter + stage, 10000 + 100*chapter + stage} {
				if bossOf(id) == 0 {
					if id < 10000 || chapter <= 14 { // no hard maps from 15 on
						t.Errorf("the stage %d has no boss", id)
					}
					continue
				}
				if n := gives(id, true, companionFleet{}); n != want {
					t.Errorf("stage %d gives %d, want %d", id, n, want)
				}
			}
		}
	}
	if n := gives(301, false, companionFleet{}); n != 0 {
		t.Errorf("an enemy that isn't the boss gives %d", n)
	}

	var standard, related uint32
	for group, character := range loverCharacters {
		if len(character.RelateGroupID) > 0 && character.ExpUp > 0 && (standard == 0 || group < standard) {
			standard, related = group, character.RelateGroupID[0]
		}
	}
	for _, check := range []struct {
		name         string
		group, hp, n uint32
	}{
		{"her", standard, fullHP, 2}, {"another of her forms", related, fullHP, 2}, {"her, sunk", standard, 0, 1}, {"somebody else", 20121, fullHP, 1},
	} {
		fleet := companionFleet{
			stats:  []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(1), HpRest: proto.Uint32(check.hp)}},
			byID:   map[uint32]db.Ship{1: {ID: 1, TemplateID: templateOfGroup(t, check.group)}},
			chosen: map[uint32]uint32{loveLetterPage: standard},
		}
		if n := gives(1201, true, fleet); n != 32*check.n {
			t.Errorf("12-1 with %s gives %d, want %d", check.name, n, 32*check.n)
		}
		for stage, amount := range map[uint32]uint32{1999901: 2, 1999902: 4, 1999903: 6, 1999904: 8, 1999905: 0} {
			if n := memoriesIn(companionBossDrops(stage, fleet, now), sweetMemories); n != amount*check.n {
				t.Errorf("the stage %d with %s gives %d, want %d", stage, check.name, n, amount*check.n)
			}
		}
	}
}

// TestEngine_LoveLetterUp_BattleFillsTheMedal: the boss of 3-1 beaten with the
// character chosen says 28 and its medal has them, and the page, today's count,
// also at the next login. Near the day's limit the medal takes what is left.
func TestEngine_LoveLetterUp_BattleFillsTheMedal(t *testing.T) {
	official(t)
	const laffey = 10117
	config := openTestActivity(t, loveLetterPage, activityTypeLoveLetterUp)
	limit := loveLetterUpRulesOf(config).perDay * uint32(max(activityDayIndex(config, time.Now()), 1))
	for _, check := range []struct{ before, adds uint32 }{{0, 28}, {limit - 5, 5}, {limit, 0}} {
		game, cid, reply := beatBossOf(t, 301, []uint32{templateOfGroup(t, laffey), 101171}, func(game *Game, cid uint32) {
			state := newActivityState(config)
			state.CommanderID, state.Data1, state.Data2 = cid, laffey, check.before
			if err := game.DB.SaveActivity(t.Context(), db.SaveActivityParams(state)); err != nil {
				t.Fatal(err)
			}
		})
		if said := memoriesIn(reply.GetDropInfo(), sweetMemories); said != 28 {
			t.Errorf("with %d today: the battle says %d, want 28", check.before, said)
		}
		if exp := medalExp(t, game, cid, laffey); exp != check.adds {
			t.Errorf("with %d today: the medal has %d, want %d", check.before, exp, check.adds)
		}
		if today := loginInfo(t, game, cid, loveLetterPage).GetData2(); today != check.before+check.adds {
			t.Errorf("with %d today: the next login says %d of %d", check.before, today, limit)
		}
	}
}

// TestEngine_LoveLetterUp_EventBossFillsTheMedal: the Easy stage of Spring Auction
// Adventure won with the character chosen gives 4, which her medal has.
func TestEngine_LoveLetterUp_EventBossFillsTheMedal(t *testing.T) {
	official(t)
	const laffey, event = 10117, 50408
	config := openTestActivity(t, loveLetterPage, activityTypeLoveLetterUp)
	openTestActivity(t, event, activityTypeBossBattleMark2)
	stage := actBossConfigs()[activityConfigs[event].ConfigID].NormalStages[0]
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	state := newActivityState(config)
	state.CommanderID, state.Data1 = c.ID, laffey
	if err := game.DB.SaveActivity(t.Context(), db.SaveActivityParams(state)); err != nil {
		t.Fatal(err)
	}
	var fleet []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, template := range []uint32{templateOfGroup(t, laffey), 101171, 101171} {
			ship, err := tx.AddShip(template)
			if err != nil {
				return err
			}
			fleet = append(fleet, ship.GetId())
		}
		return tx.AddResource(ResourceOil, 1000)
	})
	client := fakeClient(c.ID)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemActBoss), Data: proto.Uint32(stage), ShipIdList: fleet}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
		t.Fatalf("the battle doesn't start: %d", r.GetResult())
	}
	finish := &protobuf.CS_40003{System: proto.Uint32(systemActBoss), Data: proto.Uint32(stage), Score: proto.Uint32(scoreS)}
	for _, id := range fleet {
		finish.Statistics = append(finish.Statistics, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
	}
	client = fakeClient(c.ID)
	if err := game.handleFinishStage(client, finish); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_40004](t, client, 40004)
	if said, exp := memoriesIn(reply.GetDropInfo(), sweetMemories), medalExp(t, game, c.ID, laffey); reply.GetResult() != 0 || said != 4 || exp != 4 {
		t.Errorf("the stage %d answers %d, says %d and the medal has %d, want 4", stage, reply.GetResult(), said, exp)
	}
}

// TestEngine_LoveLetterUp_DailyRewards: the three daily missions give what the
// page says before giving them, 500, 800 and 1500, and the medal has them: they
// don't count for the day's limit.
func TestEngine_LoveLetterUp_DailyRewards(t *testing.T) {
	const laffey, missions = 10117, 50401
	config := openTestActivity(t, loveLetterPage, activityTypeLoveLetterUp)
	daily := openTestActivity(t, missions, activityConfigs[missions].Type)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	state := newActivityState(config)
	state.CommanderID, state.Data1 = c.ID, laffey
	if err := game.DB.SaveActivity(t.Context(), db.SaveActivityParams(state)); err != nil {
		t.Fatal(err)
	}
	total := uint32(0)
	for i, want := range []uint32{500, 800, 1500} {
		mission := gamedata.IDs(daily.ConfigData)[i]
		inTx(t, game, c.ID, func(tx *Tx) error {
			drops := configDrops(taskConfigs[mission].awards)
			if n := memoriesIn(drops, sweetMemoriesDaily); n != want || len(drops) != 1 {
				t.Errorf("the mission of the day %d gives %v, want %d", i+1, drops, want)
			}
			return tx.grantDrops(drops)
		})
		if total += want; medalExp(t, game, c.ID, laffey) != total {
			t.Errorf("after the day %d the medal has %d, want %d", i+1, medalExp(t, game, c.ID, laffey), total)
		}
	}
	if today := stateOf(t, game, c.ID, config).Data2; today != 0 {
		t.Errorf("the daily missions count %d for the bosses' limit", today)
	}
}
