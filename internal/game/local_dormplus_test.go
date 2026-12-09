//go:build !core

package game

// The dorm's layer (local_dormplus.go, dorm_plus.json): on, off and with
// loose options, each in its own process (it is read at startup).

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// dormPlusTest are dorm_plus.json's values.
const dormPlusTest = `{"enabled": true,
 "slots": {"enabled": true, "per_floor": 10},
 "rest_floor_trains": {"enabled": true},
 "comfort": {"enabled": true, "divisor": 150, "count_multiplier": 3, "level_comfort": [0, 20, 40, 60]},
 "exp": {"enabled": true, "ratio_by_ships": [100, 95, 90, 85, 80, 75, 72, 70, 68, 66, 64, 62, 60, 58, 56, 54, 52, 50, 48, 46], "level_exp": [1, 2, 3, 4], "once_limit_base": 180000, "once_limit_by_level": 4800},
 "food": {"enabled": true, "capacity": [60000, 90000, 120000, 150000], "extension_multiplier": 2, "ratio_by_ships": [80, 140, 180, 220, 240, 280, 320, 340, 380, 400, 440, 480, 500, 540, 560, 600, 640, 660, 700, 720], "meal_buff_multiplier": 1.5}}`

// newShip gives the commander one more Laffey.
func newShip(t *testing.T, game *Game, commanderID uint32) uint32 {
	t.Helper()
	ship, err := game.DB.Queries.CreateShip(context.Background(), NewShip(commanderID, 101171))
	if err != nil {
		t.Fatal(err)
	}
	return ship.ID
}

// putShip sends CS_19002 and returns its result.
func putShip(t *testing.T, game *Game, commanderID, ship, floor uint32) uint32 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleDormAddShip(client, &protobuf.CS_19002{ShipId: proto.Uint32(ship), Type: proto.Uint32(floor)}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_19003](t, client, 19003).GetResult()
}

func TestLocal_DormPlus_On(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"dorm_plus.json": text(dormPlusTest)}) {
		return
	}
	if l := dormLevel(1); l.TrainingShips != 10 || l.Capacity != 60000 || l.Comfortable != 0 || l.Exp != 1 {
		t.Errorf("nivel 1: %+v", l)
	}
	if l := dormLevel(4); l.TrainingShips != 10 || l.Capacity != 150000 || l.Comfortable != 60 || l.Exp != 4 {
		t.Errorf("nivel 4: %+v", l)
	}
	for i, count := range dormLevel(2).ComfortableCount {
		if count[1] != dormLevels[2].ComfortableCount[i][1]*3 {
			t.Errorf("level 2's comfortable_count, group %d: %d, expected ×3", count[0], count[1])
		}
	}
	if dormLevels[1].TrainingShips != 6 || dormLevels[1].Capacity != 40000 || dormLevels[2].ComfortableCount[1][1] != 24 {
		t.Fatalf("the layer changed the engine's table: %+v", dormLevels[2])
	}
	rules := dormRules()
	if len(rules.expRatio) != 20 || rules.expRatio[9] != 66 || rules.foodRatio[0] != 80 || rules.onceLimitBase != 180000 || rules.onceLimitByLevel != 4800 {
		t.Errorf("gameset: %+v", rules)
	}
	if len(dormSettings.expRatio) != 6 {
		t.Fatalf("the layer changed the engine's gameset: %v", dormSettings.expRatio)
	}
	if !dormTrains(dormFloorRest) || !dormTrains(dormFloorTrain) {
		t.Error("with rest_floor_trains both floors train")
	}
	// linear comfort: level 4, C 300, 10 ships, commander 100:
	// 0.66 × (1 + 4 × 300/150) × (1 + 0.05 × 100)
	if got := dormTickExp(db.CommanderDorm{Level: 4}, 10, 300, 100); math.Abs(got-0.66*9*6) > 1e-9 {
		t.Errorf("EXP per tick: %v, expected %v", got, 0.66*9*6)
	}
	// 20 ships eat 720 × 5 / 100 per tick
	if got := dormTickFood(db.CommanderDorm{Level: 1}, 20); got != 36 {
		t.Errorf("food of 20 ships per tick: %d, expected 36", got)
	}

	// expansions
	if goods, _ := localDormExtension(shopTemplate[26], 1); !goods.countAllows(5) || !goods.countAllows(9) || goods.countAllows(10) {
		t.Errorf("shop 26: slots %d..%d, expected 5..9", goods.countMin, goods.countMax)
	}
	if goods, _ := localDormExtension(shopTemplate[3], 1); goods.countMax != shopTemplate[3].countMax {
		t.Errorf("shop 3 is not the last expansion and it changed: %d", goods.countMax)
	}
	if _, amount := localDormExtension(shopTemplate[5], 2000); amount != 4000 {
		t.Errorf("food expansion: %d, expected 4000", amount)
	}

	// the meals ×1.5, rounded; other buffs the same
	for buff, want := range map[uint32]float64{1: 8, 2: 15, 3: 30} {
		if got := localDormBuffEffect(buff, benefitBuffs()[buff].effect); got != want {
			t.Errorf("buff %d: %v, expected %v", buff, got, want)
		}
	}
	if got := localDormBuffEffect(44, 3); got != 3 {
		t.Errorf("buff 44 is not a food one and it changed: %v", got)
	}

	// what the game receives
	derived := ClientDerived(time.Now())
	field := func(table, row, name string) string {
		raw, _ := json.Marshal(derived[table][row][name])
		return string(raw)
	}
	for _, tc := range []struct{ table, row, field, want string }{
		{"dorm_data_template", "1", "training_ship_number", "10"},
		{"dorm_data_template", "1", "fix_ship_number", "10"},
		{"dorm_data_template", "4", "capacity", "150000"},
		{"dorm_data_template", "4", "exp", "4"},
		{"gameset", "dorm_exp_ratio_by_20", "key_value", "46"},
		{"gameset", "dorm_food_ratio_by_7", "key_value", "320"},
		{"gameset", "mod_dorm_rest_trains", "key_value", "1"},
		{"gameset", "mod_dorm_comfort_divisor", "key_value", "150"},
		{"shop_template", "26", "limit_args", `[["number",5,9]]`},
		{"shop_template", "5", "num", "4000"},
		{"benefit_buff_template", "1", "benefit_effect", `"8"`},
		{"benefit_buff_template", "3", "desc", `"Dorm EXP bonus +30%"`},
	} {
		if got := field(tc.table, tc.row, tc.field); got != tc.want {
			t.Errorf("%s %s.%s: %s, expected %s", tc.table, tc.row, tc.field, got, tc.want)
		}
	}
	if got := field("item_data_statistics", "50004", "display"); !strings.Contains(got, "by 8%") {
		t.Errorf("text of Naval Curry: %s", got)
	}

	// playing: 7 ships on the first floor, one on the second, and both train
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	inTx(t, game, c.ID, func(tx *Tx) error {
		if _, err := tx.dorm(time.Now().Unix()); err != nil {
			return err
		}
		if err := tx.SetDormFloorNum(ctx, db.SetDormFloorNumParams{FloorNum: 2, CommanderID: c.ID}); err != nil {
			return err
		}
		return tx.SetDormExpPos(ctx, db.SetDormExpPosParams{ExpPos: 10, CommanderID: c.ID})
	})
	var ships []uint32
	for range 8 {
		ships = append(ships, newShip(t, game, c.ID))
	}
	for _, ship := range ships[:7] {
		if got := putShip(t, game, c.ID, ship, dormFloorTrain); got != 0 {
			t.Fatalf("ship %d to the first floor: result %d", ship, got)
		}
	}
	if got := putShip(t, game, c.ID, ships[7], dormFloorRest); got != 0 {
		t.Fatalf("ship to the second floor: result %d", got)
	}
	now := time.Now().Unix()
	inTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.SetDormFood(ctx, db.SetDormFoodParams{DormFood: 30000, ID: c.ID}); err != nil {
			return err
		}
		return tx.SetDormSettlement(ctx, db.SetDormSettlementParams{LoadTime: now - 40*15, NextTimestamp: now, CommanderID: c.ID})
	})
	var reply *protobuf.SC_19027
	inTx(t, game, c.ID, func(tx *Tx) (err error) {
		reply, err = tx.settleDorm(now)
		return err
	})
	// 8 ships eat 340 × 5 / 100 = 17 per tick
	if reply.GetExp() == 0 || reply.GetFood() != 40*17 {
		t.Fatalf("settlement of 8 ships in 40 ticks: exp %d, food %d (expected 680)", reply.GetExp(), reply.GetFood())
	}
	descansa, err := game.DB.Queries.GetShip(ctx, db.GetShipParams{ID: ships[7], CommanderID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	if descansa.Level == 1 && descansa.Exp == 0 {
		t.Errorf("the second floor's ship gained no EXP (%d)", reply.GetExp())
	}
}

func TestLocal_DormPlus_Off(t *testing.T) {
	for name, contents := range map[string]*string{"off": text(`{"enabled": false}`), "without a file": absent} {
		t.Run(name, func(t *testing.T) {
			if !inProcessApart(t, map[string]*string{"dorm_plus.json": contents}) {
				return
			}
			for level := uint32(1); level <= dormMaxLevel; level++ {
				if !reflect.DeepEqual(dormLevel(level), dormLevels[level]) {
					t.Errorf("level %d: %+v, expected the official row %+v", level, dormLevel(level), dormLevels[level])
				}
			}
			if !reflect.DeepEqual(dormRules(), dormSettings) {
				t.Errorf("gameset: %+v", dormRules())
			}
			if dormTrains(dormFloorRest) {
				t.Error("the second floor does not train in the official game")
			}
			if got := localDormComfortExp(1, 100, 0.5); got != 0.5 {
				t.Errorf("comfort: %v", got)
			}
			if goods, amount := localDormExtension(shopTemplate[26], 1); goods.countMax != shopTemplate[26].countMax || amount != 1 {
				t.Errorf("shop 26 changed: %d", goods.countMax)
			}
			if _, amount := localDormExtension(shopTemplate[5], 2000); amount != 2000 {
				t.Errorf("food expansion: %d", amount)
			}
			if got := localDormBuffEffect(1, 5); got != 5 {
				t.Errorf("Naval Curry: %v", got)
			}
			derived := ClientDerived(time.Now())
			if rows := derived["dorm_data_template"]; len(rows) > 0 {
				t.Errorf("dorm_data_template for the game: %v", rows)
			}
			for row := range derived["gameset"] {
				if strings.HasPrefix(row, "dorm_") || strings.HasPrefix(row, "mod_dorm_") {
					t.Errorf("gameset %s for the game", row)
				}
			}
			for _, row := range []string{"5", "6", "26"} {
				if fields, ok := derived["shop_template"][row]; ok {
					t.Errorf("shop_template %s for the game: %v", row, fields)
				}
			}
		})
	}
}

// TestLocal_DormPlus_OptionsLoose: each option turns off on its own.
func TestLocal_DormPlus_OptionsLoose(t *testing.T) {
	config := strings.NewReplacer(
		`"rest_floor_trains": {"enabled": true}`, `"rest_floor_trains": {"enabled": false}`,
		`"comfort": {"enabled": true`, `"comfort": {"enabled": false`,
		`"slots": {"enabled": true`, `"slots": {"enabled": false`,
	).Replace(dormPlusTest)
	if !inProcessApart(t, map[string]*string{"dorm_plus.json": text(config)}) {
		return
	}
	if dormTrains(dormFloorRest) {
		t.Error("rest_floor_trains off: the second floor trains")
	}
	l := dormLevel(4)
	if l.TrainingShips != 6 || l.Comfortable != 30 || !reflect.DeepEqual(l.ComfortableCount, dormLevels[4].ComfortableCount) {
		t.Errorf("slots and comfort off: %+v", l)
	}
	if l.Exp != 4 || l.Capacity != 150000 {
		t.Errorf("exp and food on: %+v", l)
	}
	// official comfort with the level's exp: 0.75 × (1 + 4 × 300/400) × 6
	if got := dormTickExp(db.CommanderDorm{Level: 4}, 6, 300, 100); math.Abs(got-0.75*4*6) > 1e-9 {
		t.Errorf("EXP per tick: %v, expected %v", got, 0.75*4*6)
	}
	derived := ClientDerived(time.Now())
	for _, row := range []string{"mod_dorm_rest_trains", "mod_dorm_comfort_divisor"} {
		if _, ok := derived["gameset"][row]; ok {
			t.Errorf("gameset %s with its option off", row)
		}
	}
	if _, ok := derived["shop_template"]["26"]; ok {
		t.Error("shop_template 26 with slots off")
	}
	if _, ok := derived["gameset"]["dorm_exp_ratio_by_10"]; !ok {
		t.Error("exp on: dorm_exp_ratio_by_10 is missing")
	}
}
