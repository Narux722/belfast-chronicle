package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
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
