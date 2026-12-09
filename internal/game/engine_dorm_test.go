package game

// The dorm's EXP bonuses (playerbuffs.go): the meals give their buff through
// SC_11015, the login sends it, and the settlement (SC_19027) multiplies each
// tick by 1 + Σ benefit_effect/100 of the active dorm_exp buffs, like
// BackYardShipCard:GetBaseExp [client: useitemcommand.lua,
// addfoodcommand.lua, playerproxy.lua on(11015), commonbuff.lua,
// activitybuff.lua, buffhelper.lua, backyardshipcard.lua].

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// useTestItem sends CS_15002 and returns what the server sent.
func useTestItem(t *testing.T, game *Game, commanderID, item, count uint32) []sentOne {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleUseItem(client, &protobuf.CS_15002{Id: proto.Uint32(item), Count: proto.Uint32(count)}); err != nil {
		t.Fatal(err)
	}
	return sentPackets(t, client)
}

// buffOf is the buff's timestamp in an SC_11015 (0 if absent).
func buffOf(msg *protobuf.SC_11015, id uint32) uint32 {
	for _, buff := range msg.GetBuffList() {
		if buff.GetId() == id {
			return buff.GetTimestamp()
		}
	}
	return 0
}

// TestEngine_Dorm_FoodGivesItsBuff: Naval Curry (50004, usage_arg [5000, 1,
// 3600]) gives buff 1 for one hour per curry, added to what is left, capped
// at max_time (86400) from now; Oxy-cola (50001, no buff) sends no SC_11015.
func TestEngine_Dorm_FoodGivesItsBuff(t *testing.T) {
	if use := itemUses[50004]; use.mealBuff != 1 || use.mealTime != 3600 {
		t.Fatalf("50004: buff %d for %d s, the client says usage_arg [5000, 1, 3600]", use.mealBuff, use.mealTime)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.AddItem(50004, 40); err != nil {
			return err
		}
		return tx.AddItem(50001, 1)
	})
	timestamp := func(sortie []sentOne) uint32 {
		t.Helper()
		var ts uint32
		result := uint32(99)
		for _, e := range sortie {
			switch msg := e.Msg.(type) {
			case *protobuf.SC_11015:
				ts = buffOf(msg, 1)
			case *protobuf.SC_15003:
				result = msg.GetResult()
			}
		}
		if result != 0 {
			t.Fatalf("SC_15003 result %d", result)
		}
		return ts
	}
	near := func(got uint32, want int64) bool { return math.Abs(float64(int64(got)-want)) <= 5 }

	before := time.Now().Unix()
	if got := timestamp(useTestItem(t, game, c.ID, 50004, 2)); !near(got, before+2*3600) {
		t.Fatalf("2 curries: buff until %d, expected now + 7200 (%d)", got, before+7200)
	}
	if got := timestamp(useTestItem(t, game, c.ID, 50004, 1)); !near(got, before+3*3600) {
		t.Fatalf("one more curry: buff until %d, expected one more hour (%d)", got, before+3*3600)
	}
	if got := timestamp(useTestItem(t, game, c.ID, 50004, 30)); !near(got, time.Now().Unix()+86400) {
		t.Fatalf("30 curries: buff until %d, expected max_time's cap (now + 86400)", got)
	}
	for _, e := range useTestItem(t, game, c.ID, 50001, 1) {
		if e.ID == 11015 {
			t.Fatalf("Oxy-cola has no buff and sent SC_11015: %v", e.Msg)
		}
	}

	// the login sends it (it used to go empty) and leaves out the expired ones
	commander, err := game.DB.Queries.GetCommander(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := loginBurst[2](game, &login{ctx: context.Background(), queries: game.DB.Queries, commander: commander, now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	onEnter, ok := msg.(*protobuf.SC_11015)
	if !ok || buffOf(onEnter, 1) == 0 {
		t.Fatalf("the login does not send the meal's buff: %T %v", msg, msg)
	}
	tarde, err := playerBuffInfo(context.Background(), game.DB.Queries, c.ID, time.Now().Add(25*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(tarde.GetBuffList()) != 0 {
		t.Fatalf("an expired buff is still in SC_11015: %v", tarde.GetBuffList())
	}
}

// dormOfTest leaves the commander with its starter ship training, plenty of
// food and the last settlement ticks ticks before now. Returns the dorm, the
// per-tick term without buffs (the client's formula with the engine's data)
// and now.
func dormOfTest(t *testing.T, game *Game, c db.Commander, ticks int64) (db.CommanderDorm, float64, int64) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().Unix()
	var dorm db.CommanderDorm
	var base float64
	inTx(t, game, c.ID, func(tx *Tx) error {
		ships, err := tx.ListShipsByCommander(ctx, c.ID)
		if err != nil || len(ships) == 0 {
			t.Fatalf("no starter ship: %v", err)
		}
		if dorm, err = tx.dorm(now); err != nil {
			return err
		}
		if err := tx.AddDormShip(ctx, db.AddDormShipParams{ShipID: ships[0].ID, CommanderID: c.ID, Floor: dormFloorTrain, PopAt: now + 3600}); err != nil {
			return err
		}
		if err := tx.SetDormFood(ctx, db.SetDormFoodParams{DormFood: 30000, ID: c.ID}); err != nil {
			return err
		}
		period := int64(dormLevels[dorm.Level].Time)
		if err := tx.SetDormSettlement(ctx, db.SetDormSettlementParams{LoadTime: now - ticks*period, NextTimestamp: now, CommanderID: c.ID}); err != nil {
			return err
		}
		owned, err := tx.ListFurniture(ctx, c.ID)
		if err != nil {
			return err
		}
		if dorm, err = tx.dorm(now); err != nil {
			return err
		}
		// GetBaseExp with one ship: ratio_by_1 × (dorm_exp_base + exp × C/(C+100)) × (1 + 0.05 × level)
		comfort := float64(dormComfort(dorm, owned))
		level := dormLevels[dorm.Level]
		base = float64(dormSettings.expRatio[0]) / 100 * (float64(dormSettings.expBase) + float64(level.Exp)*comfort/(comfort+float64(dormSettings.comfortDegree))) * (1 + 0.05*float64(c.Level))
		return nil
	})
	return dorm, base, now
}

// settleNow is the EXP of a CS_19026 at now.
func settleNow(t *testing.T, game *Game, commanderID uint32, now int64) uint32 {
	t.Helper()
	var reply *protobuf.SC_19027
	inTx(t, game, commanderID, func(tx *Tx) (err error) {
		reply, err = tx.settleDorm(now)
		return err
	})
	return reply.GetExp()
}

// TestEngine_Dorm_SettlementWithBuffs: 40 ticks with Full Course's buff 3
// (+20 %) in the first 10: EXP = base × (40 + 0.2 × 10); without buffs, base
// × 40.
func TestEngine_Dorm_SettlementWithBuffs(t *testing.T) {
	official(t)
	game := newGame(t)

	without := newTestCommander(t, game.DB, time.Now())
	_, base, now := dormOfTest(t, game, without, 40)
	if got, want := settleNow(t, game, without.ID, now), uint32(math.Floor(base*40)); got != want {
		t.Fatalf("without buffs: EXP %d, expected %d", got, want)
	}

	with := newTestCommander(t, game.DB, time.Now())
	dorm, base, now := dormOfTest(t, game, with, 40)
	period := int64(dormLevels[dorm.Level].Time)
	inTx(t, game, with.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, with.ID, playerBuffStore, playerBuffList, 3, uint32(dorm.LoadTime+10*period))
	})
	if got, want := settleNow(t, game, with.ID, now), uint32(math.Floor(base*(40+0.2*10))); got != want {
		t.Fatalf("with Full Course in 10 of 40 ticks: EXP %d, expected %d", got, want)
	}
}

// TestEngine_Dorm_BuffOfActivity: an open BUFF activity (30) with a dorm_exp
// buff counts in the ticks inside its window; a building's buff counts only
// if its benefit_condition's activity runs.
func TestEngine_Dorm_BuffOfActivity(t *testing.T) {
	official(t)
	const act, other = 990990001, 990990002
	defer delete(activityConfigs, act)
	defer delete(activityConfigs, other)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	dorm, base, now := dormOfTest(t, game, c, 40)
	period := int64(dormLevels[dorm.Level].Time)
	// buff 2 (+10 %), from tick 21: 20 ticks
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeBuff, ConfigID: 2,
		Time: gamedata.Window{Start: time.Unix(dorm.LoadTime+20*period+1, 0), End: time.Unix(now+86400, 0)}}
	if got, want := settleNow(t, game, c.ID, now), uint32(math.Floor(base*(40+0.1*20))); got != want {
		t.Fatalf("activity buff in 20 of 40 ticks: EXP %d, expected %d", got, want)
	}

	// benefit_condition, like ActivityBuff:isActivate
	runs := func(id uint32) bool { return id == 4532 }
	building := activityConfig{Type: activityTypeBuildingBuff}
	cases := []struct {
		cond   string
		config activityConfig
		lv     uint32
		want   bool
	}{
		{`""`, activityConfig{}, 1, true},
		{`["activity", 4532, [22, 1]]`, building, 1, true},
		{`["activity", 4532, 0]`, building, 1, false},
		{`["activity", 30770, 0]`, activityConfig{}, 1, false},
		{`["activity", 4532, 0]`, activityConfig{}, 1, true},
		{`["lv", ">=", 50]`, activityConfig{}, 49, false},
		{`["lv", ">=", 50]`, activityConfig{}, 50, true},
		{`["chapter", [101]]`, activityConfig{}, 1, true},
		{`"20001"`, activityConfig{}, 1, false},
	}
	for _, tc := range cases {
		if got := benefitConditionHolds(json.RawMessage(tc.cond), tc.config, db.Commander{Level: tc.lv}, runs, nil); got != tc.want {
			t.Errorf("condition %s (type %d, level %d): %v, expected %v", tc.cond, tc.config.Type, tc.lv, got, tc.want)
		}
	}
}

// TestEngine_Dorm_TicksOfABuff: ticks i (first..last) end at load + i ×
// period and count inside [from, to].
func TestEngine_Dorm_TicksOfABuff(t *testing.T) {
	const load, period, fed = 1000, 15, 40
	cases := []struct {
		buff dormBuff
		want float64
	}{
		{dormBuff{effect: 100, to: load + 10*period}, 10},
		{dormBuff{effect: 100, to: load + 10*period - 1}, 9},
		{dormBuff{effect: 100, to: load - 1}, 0},
		{dormBuff{effect: 100}, 40},
		{dormBuff{effect: 100, from: load + 20*period}, 21},
		{dormBuff{effect: 100, from: load + 20*period + 1, to: load + 30*period}, 10},
		{dormBuff{effect: 50, to: load + 2000*period}, 20},
	}
	for _, tc := range cases {
		if got := dormBuffTicks([]dormBuff{tc.buff}, load, period, 1, fed); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%+v: %v, expected %v", tc.buff, got, tc.want)
		}
	}
	if got := dormBuffTicks([]dormBuff{{effect: 100, to: load + 10*period}}, load, period, 5, 8); got != 4 {
		t.Errorf("ticks 5..8 with the buff until 10: %v, expected 4", got)
	}
	if got := dormBuffTicks([]dormBuff{{effect: 100}}, load, period, 41, 40); got != 0 {
		t.Errorf("without ticks: %v", got)
	}
}

// TestEngine_Dorm_WithoutFood: the ticks the food does not cover give a
// quarter [EN wiki: Dorm § Training: "EXP per hour × 0.25"], with their
// buffs: food for 10 of 40 ticks and Full Course in the 40: base × (10 × 1.2
// + 0.25 × 30 × 1.2); without food, base × 0.25 × 40 and it eats nothing.
func TestEngine_Dorm_WithoutFood(t *testing.T) {
	official(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	dorm, base, now := dormOfTest(t, game, c, 40)
	perTick := dormTickFood(dorm, 1)
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.SetDormFood(tx.ctx, db.SetDormFoodParams{DormFood: 10 * perTick, ID: c.ID}); err != nil {
			return err
		}
		return tx.SetActivityKeyValue(tx.ctx, c.ID, playerBuffStore, playerBuffList, 3, uint32(now+3600))
	})
	var reply *protobuf.SC_19027
	inTx(t, game, c.ID, func(tx *Tx) (err error) {
		reply, err = tx.settleDorm(now)
		return err
	})
	if want := uint32(math.Floor(base * (10*1.2 + 0.25*30*1.2))); reply.GetExp() != want || reply.GetFood() != 10*perTick {
		t.Fatalf("food for 10 of 40 ticks: EXP %d and food %d, expected %d and %d", reply.GetExp(), reply.GetFood(), want, 10*perTick)
	}

	without := newTestCommander(t, game.DB, time.Now())
	_, base, now = dormOfTest(t, game, without, 40)
	inTx(t, game, without.ID, func(tx *Tx) error { return tx.SetDormFood(tx.ctx, db.SetDormFoodParams{DormFood: 0, ID: without.ID}) })
	inTx(t, game, without.ID, func(tx *Tx) (err error) {
		reply, err = tx.settleDorm(now)
		return err
	})
	if want := uint32(math.Floor(base * 0.25 * 40)); reply.GetExp() != want || reply.GetFood() != 0 {
		t.Fatalf("without food: EXP %d and food %d, expected %d and 0", reply.GetExp(), reply.GetFood(), want)
	}
}
