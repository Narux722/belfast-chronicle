//go:build !core

package game

// La capa del dormitorio (local_dormplus.go, dorm_plus.json): prendida,
// apagada y con opciones sueltas, cada una en su proceso (se lee al arrancar).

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

// dormPlusPrueba son los valores de dorm_plus.json.
const dormPlusPrueba = `{"enabled": true,
 "slots": {"enabled": true, "per_floor": 10},
 "rest_floor_trains": {"enabled": true},
 "comfort": {"enabled": true, "divisor": 150, "count_multiplier": 3, "level_comfort": [0, 20, 40, 60]},
 "exp": {"enabled": true, "ratio_by_ships": [100, 95, 90, 85, 80, 75, 72, 70, 68, 66, 64, 62, 60, 58, 56, 54, 52, 50, 48, 46], "level_exp": [1, 2, 3, 4], "once_limit_base": 180000, "once_limit_by_level": 4800},
 "food": {"enabled": true, "capacity": [60000, 90000, 120000, 150000], "extension_multiplier": 2, "ratio_by_ships": [80, 140, 180, 220, 240, 280, 320, 340, 380, 400, 440, 480, 500, 540, 560, 600, 640, 660, 700, 720], "meal_buff_multiplier": 1.5}}`

// nuevaNave le da al comandante una Laffey más.
func nuevaNave(t *testing.T, game *Game, commanderID uint32) uint32 {
	t.Helper()
	ship, err := game.DB.Queries.CreateShip(context.Background(), NewShip(commanderID, 101171))
	if err != nil {
		t.Fatal(err)
	}
	return ship.ID
}

// ponerNave manda CS_19002 y devuelve su result.
func ponerNave(t *testing.T, game *Game, commanderID, ship, floor uint32) uint32 {
	t.Helper()
	client := clienteFalso(commanderID)
	if err := game.handleDormAddShip(client, &protobuf.CS_19002{ShipId: proto.Uint32(ship), Type: proto.Uint32(floor)}); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_19003](t, client, 19003).GetResult()
}

func TestLocal_DormPlus_Prendida(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"dorm_plus.json": texto(dormPlusPrueba)}) {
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
			t.Errorf("comfortable_count del nivel 2, grupo %d: %d, se esperaba ×3", count[0], count[1])
		}
	}
	if dormLevels[1].TrainingShips != 6 || dormLevels[1].Capacity != 40000 || dormLevels[2].ComfortableCount[1][1] != 24 {
		t.Fatalf("la capa cambió la tabla del motor: %+v", dormLevels[2])
	}
	rules := dormRules()
	if len(rules.expRatio) != 20 || rules.expRatio[9] != 66 || rules.foodRatio[0] != 80 || rules.onceLimitBase != 180000 || rules.onceLimitByLevel != 4800 {
		t.Errorf("gameset: %+v", rules)
	}
	if len(dormSettings.expRatio) != 6 {
		t.Fatalf("la capa cambió el gameset del motor: %v", dormSettings.expRatio)
	}
	if !dormTrains(dormFloorRest) || !dormTrains(dormFloorTrain) {
		t.Error("con rest_floor_trains entrenan los dos pisos")
	}
	// confort lineal: nivel 4, C 300, 10 naves, comandante 100:
	// 0,66 × (1 + 4 × 300/150) × (1 + 0,05 × 100)
	if got := dormTickExp(db.CommanderDorm{Level: 4}, 10, 300, 100); math.Abs(got-0.66*9*6) > 1e-9 {
		t.Errorf("EXP por tick: %v, se esperaba %v", got, 0.66*9*6)
	}
	// 20 naves comen 720 × 5 / 100 por tick
	if got := dormTickFood(db.CommanderDorm{Level: 1}, 20); got != 36 {
		t.Errorf("comida de 20 naves por tick: %d, se esperaba 36", got)
	}

	// ampliaciones
	if goods, _ := localDormExtension(shopTemplate[26], 1); !goods.countAllows(5) || !goods.countAllows(9) || goods.countAllows(10) {
		t.Errorf("shop 26: plazas %d..%d, se esperaba 5..9", goods.countMin, goods.countMax)
	}
	if goods, _ := localDormExtension(shopTemplate[3], 1); goods.countMax != shopTemplate[3].countMax {
		t.Errorf("shop 3 no es la última ampliación y cambió: %d", goods.countMax)
	}
	if _, amount := localDormExtension(shopTemplate[5], 2000); amount != 4000 {
		t.Errorf("ampliación de comida: %d, se esperaba 4000", amount)
	}

	// las comidas ×1,5, redondeado; otros buffs igual
	for buff, want := range map[uint32]float64{1: 8, 2: 15, 3: 30} {
		if got := localDormBuffEffect(buff, benefitBuffs()[buff].effect); got != want {
			t.Errorf("buff %d: %v, se esperaba %v", buff, got, want)
		}
	}
	if got := localDormBuffEffect(44, 3); got != 3 {
		t.Errorf("buff 44 no es de comida y cambió: %v", got)
	}

	// lo que recibe el juego
	derivado := ClientDerived(time.Now())
	campo := func(tabla, fila, nombre string) string {
		raw, _ := json.Marshal(derivado[tabla][fila][nombre])
		return string(raw)
	}
	for _, caso := range []struct{ tabla, fila, campo, want string }{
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
		if got := campo(caso.tabla, caso.fila, caso.campo); got != caso.want {
			t.Errorf("%s %s.%s: %s, se esperaba %s", caso.tabla, caso.fila, caso.campo, got, caso.want)
		}
	}
	if got := campo("item_data_statistics", "50004", "display"); !strings.Contains(got, "by 8%") {
		t.Errorf("texto de Naval Curry: %s", got)
	}

	// jugando: 7 naves en el primer piso, una en el segundo, y las dos
	// entrenan
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	enTx(t, game, c.ID, func(tx *Tx) error {
		if _, err := tx.dorm(time.Now().Unix()); err != nil {
			return err
		}
		if err := tx.SetDormFloorNum(ctx, db.SetDormFloorNumParams{FloorNum: 2, CommanderID: c.ID}); err != nil {
			return err
		}
		return tx.SetDormExpPos(ctx, db.SetDormExpPosParams{ExpPos: 10, CommanderID: c.ID})
	})
	var naves []uint32
	for range 8 {
		naves = append(naves, nuevaNave(t, game, c.ID))
	}
	for _, ship := range naves[:7] {
		if got := ponerNave(t, game, c.ID, ship, dormFloorTrain); got != 0 {
			t.Fatalf("nave %d al primer piso: result %d", ship, got)
		}
	}
	if got := ponerNave(t, game, c.ID, naves[7], dormFloorRest); got != 0 {
		t.Fatalf("nave al segundo piso: result %d", got)
	}
	now := time.Now().Unix()
	enTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.SetDormFood(ctx, db.SetDormFoodParams{DormFood: 30000, ID: c.ID}); err != nil {
			return err
		}
		return tx.SetDormSettlement(ctx, db.SetDormSettlementParams{LoadTime: now - 40*15, NextTimestamp: now, CommanderID: c.ID})
	})
	var reply *protobuf.SC_19027
	enTx(t, game, c.ID, func(tx *Tx) (err error) {
		reply, err = tx.settleDorm(now)
		return err
	})
	// 8 naves comen 340 × 5 / 100 = 17 por tick
	if reply.GetExp() == 0 || reply.GetFood() != 40*17 {
		t.Fatalf("liquidación de 8 naves en 40 ticks: exp %d, comida %d (se esperaba 680)", reply.GetExp(), reply.GetFood())
	}
	descansa, err := game.DB.Queries.GetShip(ctx, db.GetShipParams{ID: naves[7], CommanderID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	if descansa.Level == 1 && descansa.Exp == 0 {
		t.Errorf("la nave del segundo piso no ganó EXP (%d)", reply.GetExp())
	}
}

func TestLocal_DormPlus_Apagada(t *testing.T) {
	for nombre, contenido := range map[string]*string{"apagada": texto(`{"enabled": false}`), "sin archivo": ausente} {
		t.Run(nombre, func(t *testing.T) {
			if !enProcesoAparte(t, map[string]*string{"dorm_plus.json": contenido}) {
				return
			}
			for level := uint32(1); level <= dormMaxLevel; level++ {
				if !reflect.DeepEqual(dormLevel(level), dormLevels[level]) {
					t.Errorf("nivel %d: %+v, se esperaba la fila oficial %+v", level, dormLevel(level), dormLevels[level])
				}
			}
			if !reflect.DeepEqual(dormRules(), dormSettings) {
				t.Errorf("gameset: %+v", dormRules())
			}
			if dormTrains(dormFloorRest) {
				t.Error("el segundo piso no entrena en el oficial")
			}
			if got := localDormComfortExp(1, 100, 0.5); got != 0.5 {
				t.Errorf("confort: %v", got)
			}
			if goods, amount := localDormExtension(shopTemplate[26], 1); goods.countMax != shopTemplate[26].countMax || amount != 1 {
				t.Errorf("shop 26 cambió: %d", goods.countMax)
			}
			if _, amount := localDormExtension(shopTemplate[5], 2000); amount != 2000 {
				t.Errorf("ampliación de comida: %d", amount)
			}
			if got := localDormBuffEffect(1, 5); got != 5 {
				t.Errorf("Naval Curry: %v", got)
			}
			derivado := ClientDerived(time.Now())
			if filas := derivado["dorm_data_template"]; len(filas) > 0 {
				t.Errorf("dorm_data_template para el juego: %v", filas)
			}
			for fila := range derivado["gameset"] {
				if strings.HasPrefix(fila, "dorm_") || strings.HasPrefix(fila, "mod_dorm_") {
					t.Errorf("gameset %s para el juego", fila)
				}
			}
			for _, fila := range []string{"5", "6", "26"} {
				if campos, ok := derivado["shop_template"][fila]; ok {
					t.Errorf("shop_template %s para el juego: %v", fila, campos)
				}
			}
		})
	}
}

// TestLocal_DormPlus_OpcionesSueltas: cada opción se apaga sola.
func TestLocal_DormPlus_OpcionesSueltas(t *testing.T) {
	config := strings.NewReplacer(
		`"rest_floor_trains": {"enabled": true}`, `"rest_floor_trains": {"enabled": false}`,
		`"comfort": {"enabled": true`, `"comfort": {"enabled": false`,
		`"slots": {"enabled": true`, `"slots": {"enabled": false`,
	).Replace(dormPlusPrueba)
	if !enProcesoAparte(t, map[string]*string{"dorm_plus.json": texto(config)}) {
		return
	}
	if dormTrains(dormFloorRest) {
		t.Error("rest_floor_trains apagado: el segundo piso entrena")
	}
	l := dormLevel(4)
	if l.TrainingShips != 6 || l.Comfortable != 30 || !reflect.DeepEqual(l.ComfortableCount, dormLevels[4].ComfortableCount) {
		t.Errorf("slots y comfort apagados: %+v", l)
	}
	if l.Exp != 4 || l.Capacity != 150000 {
		t.Errorf("exp y food prendidos: %+v", l)
	}
	// confort oficial con la exp del nivel: 0,75 × (1 + 4 × 300/400) × 6
	if got := dormTickExp(db.CommanderDorm{Level: 4}, 6, 300, 100); math.Abs(got-0.75*4*6) > 1e-9 {
		t.Errorf("EXP por tick: %v, se esperaba %v", got, 0.75*4*6)
	}
	derivado := ClientDerived(time.Now())
	for _, fila := range []string{"mod_dorm_rest_trains", "mod_dorm_comfort_divisor"} {
		if _, ok := derivado["gameset"][fila]; ok {
			t.Errorf("gameset %s con su opción apagada", fila)
		}
	}
	if _, ok := derivado["shop_template"]["26"]; ok {
		t.Error("shop_template 26 con slots apagado")
	}
	if _, ok := derivado["gameset"]["dorm_exp_ratio_by_10"]; !ok {
		t.Error("exp prendido: falta dorm_exp_ratio_by_10")
	}
}
