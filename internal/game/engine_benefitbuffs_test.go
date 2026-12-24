package game

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Buffs_BuildingByLevel (an audit of buffs): an event building
// gives its level's buff (Manjuu Café: Combat Insight I, II or III), not the
// three added up; without a saved level, 1.
func TestEngine_Buffs_BuildingByLevel(t *testing.T) {
	buffs := buildingConfigs()[1].Buff
	if len(buffs) != 3 {
		t.Fatalf("building 1: %v", buffs)
	}
	level := func(n uint32) map[uint32][]*protobuf.KEYVALUE_P11 {
		return map[uint32][]*protobuf.KEYVALUE_P11{buildingLevelList: {{Key: proto.Uint32(1), Value: proto.Uint32(n)}}}
	}
	for _, tc := range []struct {
		lists map[uint32][]*protobuf.KEYVALUE_P11
		want  uint32
	}{{nil, buffs[0]}, {level(2), buffs[1]}, {level(3), buffs[2]}, {level(9), buffs[2]}} {
		if got := buildingLevelBuff(1, tc.lists); len(got) != 1 || got[0] != tc.want {
			t.Errorf("%v: %v, expected [%d]", tc.lists, got, tc.want)
		}
	}
}

// TestEngine_Buffs_CampByLevel: the Base Camp of Uncharted Summer (27) gives at
// each level its four kinds, as its page and the wiki list them: the EXP of the
// sorties, their damage, the Tactical Class and the Dorm. And every building with
// one kind, the buff in its level's place.
func TestEngine_Buffs_CampByLevel(t *testing.T) {
	// the client deleted the page of 2023; its building and its buffs are still there
	old, existed := activityConfigs[4850]
	activityConfigs[4850] = activityConfig{ID: 4850, Type: activityTypeBuildingBuff2, ConfigID: 27, ConfigData: json.RawMessage(`[[23,24,25,26],[[1002,1,100],[1002,3,10]]]`), Time: gamedata.Window{Always: true}}
	t.Cleanup(func() {
		if delete(activityConfigs, 4850); existed {
			activityConfigs[4850] = old
		}
	})
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx, now := context.Background(), time.Now()
	for level, percent := range []float64{2, 2, 3, 4, 5} { // 0, none saved yet
		if level > 0 {
			if err := game.DB.SetActivityKeyValue(ctx, c.ID, 4850, buildingLevelList, 27, uint32(level)); err != nil {
				t.Fatal(err)
			}
		}
		for kind, want := range map[string]float64{benefitShipBattleExp: percent, benefitSkillLearnCostUp: percent * 100, benefitDormExp: percent} {
			if got, err := benefitSum(ctx, game.DB.Queries, c.ID, kind, 0, now); err != nil || got != want {
				t.Errorf("the camp at level %d: %s %v %v, want %v", level, kind, got, err, want)
			}
		}
	}
	for id, building := range buildingConfigs() {
		kinds := map[string]int{}
		for _, buff := range building.Buff {
			kinds[benefitBuffs()[buff].kind]++
		}
		if id == 27 {
			continue
		}
		for level := uint32(1); int(level) <= len(building.Buff); level++ {
			lists := map[uint32][]*protobuf.KEYVALUE_P11{buildingLevelList: {{Key: proto.Uint32(id), Value: proto.Uint32(level)}}}
			if got := buildingLevelBuff(id, lists); len(got) != 1 || got[0] != building.Buff[level-1] {
				t.Errorf("building %d (%v) at level %d: %v of %v", id, kinds, level, got, building.Buff)
			}
		}
	}
}

// TestEngine_Buffs_AddsActive: the player's buffs count until they expire,
// by type, and one with a chapter condition only in its chapters
// (ActivityBuff:checkChaper).
func TestEngine_Buffs_AddsActive(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	now := time.Now()
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.addPlayerBuff(7, 3600, now); err != nil { // ship_battle_exp 100
			return err
		}
		return tx.addPlayerBuff(300204, 3600, now) // ship_battle_intimacy 1, chapter 1940021
	})
	ctx := context.Background()
	exp, err := benefitSum(ctx, game.DB.Queries, c.ID, benefitShipBattleExp, 0, now)
	if err != nil || exp != 100 {
		t.Errorf("ship_battle_exp: %v %v, expected 100", exp, err)
	}
	for chapter, want := range map[uint32]float64{1940021: 1, 1940022: 0, 0: 0} {
		if got, _ := benefitSum(ctx, game.DB.Queries, c.ID, benefitShipBattleIntimacy, chapter, now); got != want {
			t.Errorf("ship_battle_intimacy in %d: %v, expected %v", chapter, got, want)
		}
	}
	if got, _ := benefitSum(ctx, game.DB.Queries, c.ID, benefitShipBattleExp, 0, now.Add(2*time.Hour)); got != 0 {
		t.Errorf("expired: %v", got)
	}
}

// TestEngine_Buffs_ConditionPT: a buff with the condition ["pt", resource,
// from, to] is valid with the commander's resource in [from, to)
// (ActivityBuff:isActivate); and the academy's buff (skill_learncost_up,
// Academic Achievement, 300 = 3 %) adds up by type.
func TestEngine_Buffs_ConditionPT(t *testing.T) {
	resources := map[uint32]uint32{522: 1500}
	for cond, want := range map[string]bool{`["pt", 522, 1000, 2000]`: true, `["pt", 522, 0, 1000]`: false, `["pt", 522, 1500, 3500]`: true, `["pt", 381, 0, 10]`: true, `["pt", 381, 15, 30]`: false} {
		if got := benefitConditionHolds([]byte(cond), activityConfig{}, db.Commander{}, func(uint32) bool { return true }, resources); got != want {
			t.Errorf("%s with %v: %v, expected %v", cond, resources, got, want)
		}
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	now := time.Now()
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.addPlayerBuff(10, 3600, now) })
	if got, err := benefitSum(context.Background(), game.DB.Queries, c.ID, benefitSkillLearnCostUp, 0, now); err != nil || got != 300 {
		t.Errorf("skill_learncost_up: %v %v, expected 300", got, err)
	}
}

// TestEngine_Buffs_NewCommandersQuickFinishes: the instant finishes of the
// Tactical Class count the commander's own activities, as the game does
// (NavalAcademyProxy.getDailyFinishCnt): ten a day of the new commanders' (buff 103).
func TestEngine_Buffs_NewCommandersQuickFinishes(t *testing.T) {
	const newCommanders, ten = 30902, 10
	game := newGame(t)
	ctx, now := context.Background(), time.Now()
	c := newTestCommander(t, game.DB, now)
	before, err := quickFinishesAllowed(ctx, game.DB.Queries, c.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := game.DB.StartPermanentActivity(ctx, db.StartPermanentActivityParams{CommanderID: c.ID, ActivityID: newCommanders}); err != nil {
		t.Fatal(err)
	}
	if got, err := quickFinishesAllowed(ctx, game.DB.Queries, c.ID, now); err != nil || got != before+ten {
		t.Errorf("%d a day with the new commanders' activity, %v; expected %d", got, err, before+ten)
	}
}
