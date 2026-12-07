package game

// Los bonos de EXP del dormitorio (playerbuffs.go): las comidas dan su buff
// por SC_11015, el login lo manda, y la liquidación (SC_19027) multiplica cada
// tick por 1 + Σ benefit_effect/100 de los buffs dorm_exp activos, como
// BackYardShipCard:GetBaseExp [cliente: useitemcommand.lua, addfoodcommand.lua,
// playerproxy.lua on(11015), commonbuff.lua, activitybuff.lua, buffhelper.lua,
// backyardshipcard.lua].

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

// usarItem manda CS_15002 y devuelve lo que el servidor mandó.
func usarItem(t *testing.T, game *Game, commanderID, item, count uint32) []enviado {
	t.Helper()
	client := clienteFalso(commanderID)
	if err := game.handleUseItem(client, &protobuf.CS_15002{Id: proto.Uint32(item), Count: proto.Uint32(count)}); err != nil {
		t.Fatal(err)
	}
	return enviados(t, client)
}

// buffDe es el timestamp del buff en un SC_11015 (0 si no está).
func buffDe(msg *protobuf.SC_11015, id uint32) uint32 {
	for _, buff := range msg.GetBuffList() {
		if buff.GetId() == id {
			return buff.GetTimestamp()
		}
	}
	return 0
}

// TestMotor_Dorm_ComidaDaSuBuff: Naval Curry (50004, usage_arg [5000, 1,
// 3600]) da el buff 1 por una hora por curry, sumada a lo que queda, con tope
// en max_time (86400) desde ahora; Oxy-cola (50001, sin buff) no manda
// SC_11015.
func TestMotor_Dorm_ComidaDaSuBuff(t *testing.T) {
	if use := itemUses[50004]; use.mealBuff != 1 || use.mealTime != 3600 {
		t.Fatalf("50004: buff %d por %d s, el cliente dice usage_arg [5000, 1, 3600]", use.mealBuff, use.mealTime)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	enTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.AddItem(50004, 40); err != nil {
			return err
		}
		return tx.AddItem(50001, 1)
	})
	timestamp := func(salida []enviado) uint32 {
		t.Helper()
		var ts uint32
		resultado := uint32(99)
		for _, e := range salida {
			switch msg := e.Msg.(type) {
			case *protobuf.SC_11015:
				ts = buffDe(msg, 1)
			case *protobuf.SC_15003:
				resultado = msg.GetResult()
			}
		}
		if resultado != 0 {
			t.Fatalf("SC_15003 result %d", resultado)
		}
		return ts
	}
	cerca := func(got uint32, want int64) bool { return math.Abs(float64(int64(got)-want)) <= 5 }

	antes := time.Now().Unix()
	if got := timestamp(usarItem(t, game, c.ID, 50004, 2)); !cerca(got, antes+2*3600) {
		t.Fatalf("2 curries: buff hasta %d, se esperaba ahora + 7200 (%d)", got, antes+7200)
	}
	if got := timestamp(usarItem(t, game, c.ID, 50004, 1)); !cerca(got, antes+3*3600) {
		t.Fatalf("un curry más: buff hasta %d, se esperaba sumar una hora (%d)", got, antes+3*3600)
	}
	if got := timestamp(usarItem(t, game, c.ID, 50004, 30)); !cerca(got, time.Now().Unix()+86400) {
		t.Fatalf("30 curries: buff hasta %d, se esperaba el tope de max_time (ahora + 86400)", got)
	}
	for _, e := range usarItem(t, game, c.ID, 50001, 1) {
		if e.ID == 11015 {
			t.Fatalf("Oxy-cola no tiene buff y mandó SC_11015: %v", e.Msg)
		}
	}

	// el login lo manda (antes iba vacío) y deja afuera los vencidos
	commander, err := game.DB.Queries.GetCommander(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := loginBurst[2](game, &login{ctx: context.Background(), queries: game.DB.Queries, commander: commander, now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	alEntrar, ok := msg.(*protobuf.SC_11015)
	if !ok || buffDe(alEntrar, 1) == 0 {
		t.Fatalf("el login no manda el buff de la comida: %T %v", msg, msg)
	}
	tarde, err := playerBuffInfo(context.Background(), game.DB.Queries, c.ID, time.Now().Add(25*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(tarde.GetBuffList()) != 0 {
		t.Fatalf("un buff vencido sigue en SC_11015: %v", tarde.GetBuffList())
	}
}

// dormDePrueba deja al comandante con su nave inicial entrenando, comida de
// sobra y la última liquidación ticks ticks antes de ahora. Devuelve el
// dormitorio, el término por tick sin buffs (la fórmula del cliente con los
// datos del motor) y ahora.
func dormDePrueba(t *testing.T, game *Game, c db.Commander, ticks int64) (db.CommanderDorm, float64, int64) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().Unix()
	var dorm db.CommanderDorm
	var base float64
	enTx(t, game, c.ID, func(tx *Tx) error {
		ships, err := tx.ListShipsByCommander(ctx, c.ID)
		if err != nil || len(ships) == 0 {
			t.Fatalf("sin nave inicial: %v", err)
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
		// GetBaseExp con una nave: ratio_by_1 × (dorm_exp_base + exp × C/(C+100)) × (1 + 0,05 × nivel)
		comfort := float64(dormComfort(dorm, owned))
		level := dormLevels[dorm.Level]
		base = float64(dormSettings.expRatio[0]) / 100 * (float64(dormSettings.expBase) + float64(level.Exp)*comfort/(comfort+float64(dormSettings.comfortDegree))) * (1 + 0.05*float64(c.Level))
		return nil
	})
	return dorm, base, now
}

// liquidar es la EXP de un CS_19026 a now.
func liquidar(t *testing.T, game *Game, commanderID uint32, now int64) uint32 {
	t.Helper()
	var reply *protobuf.SC_19027
	enTx(t, game, commanderID, func(tx *Tx) (err error) {
		reply, err = tx.settleDorm(now)
		return err
	})
	return reply.GetExp()
}

// TestMotor_Dorm_LiquidacionConBuffs: 40 ticks con el buff 3 de Full Course
// (+20 %) en los primeros 10: EXP = base × (40 + 0,2 × 10); sin buffs, base
// × 40.
func TestMotor_Dorm_LiquidacionConBuffs(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)

	sin := nuevoComandante(t, game.DB, time.Now())
	_, base, now := dormDePrueba(t, game, sin, 40)
	if got, want := liquidar(t, game, sin.ID, now), uint32(math.Floor(base*40)); got != want {
		t.Fatalf("sin buffs: EXP %d, se esperaba %d", got, want)
	}

	con := nuevoComandante(t, game.DB, time.Now())
	dorm, base, now := dormDePrueba(t, game, con, 40)
	period := int64(dormLevels[dorm.Level].Time)
	enTx(t, game, con.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, con.ID, playerBuffStore, playerBuffList, 3, uint32(dorm.LoadTime+10*period))
	})
	if got, want := liquidar(t, game, con.ID, now), uint32(math.Floor(base*(40+0.2*10))); got != want {
		t.Fatalf("con Full Course en 10 de 40 ticks: EXP %d, se esperaba %d", got, want)
	}
}

// TestMotor_Dorm_BuffDeActividad: una actividad BUFF (30) abierta con un buff
// dorm_exp cuenta en los ticks dentro de su ventana; el buff de un edificio
// cuenta solo si la actividad de su benefit_condition corre.
func TestMotor_Dorm_BuffDeActividad(t *testing.T) {
	oficial(t)
	const act, otra = 990990001, 990990002
	defer delete(activityConfigs, act)
	defer delete(activityConfigs, otra)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	dorm, base, now := dormDePrueba(t, game, c, 40)
	period := int64(dormLevels[dorm.Level].Time)
	// el buff 2 (+10 %), desde el tick 21: 20 ticks
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeBuff, ConfigID: 2,
		Time: gamedata.Window{Start: time.Unix(dorm.LoadTime+20*period+1, 0), End: time.Unix(now+86400, 0)}}
	if got, want := liquidar(t, game, c.ID, now), uint32(math.Floor(base*(40+0.1*20))); got != want {
		t.Fatalf("buff de actividad en 20 de 40 ticks: EXP %d, se esperaba %d", got, want)
	}

	// benefit_condition, como ActivityBuff:isActivate
	corre := func(id uint32) bool { return id == 4532 }
	edificio := activityConfig{Type: activityTypeBuildingBuff}
	casos := []struct {
		cond   string
		config activityConfig
		lv     uint32
		want   bool
	}{
		{`""`, activityConfig{}, 1, true},
		{`["activity", 4532, [22, 1]]`, edificio, 1, true},
		{`["activity", 4532, 0]`, edificio, 1, false},
		{`["activity", 30770, 0]`, activityConfig{}, 1, false},
		{`["activity", 4532, 0]`, activityConfig{}, 1, true},
		{`["lv", ">=", 50]`, activityConfig{}, 49, false},
		{`["lv", ">=", 50]`, activityConfig{}, 50, true},
		{`["chapter", [101]]`, activityConfig{}, 1, true},
		{`"20001"`, activityConfig{}, 1, false},
	}
	for _, caso := range casos {
		if got := benefitConditionHolds(json.RawMessage(caso.cond), caso.config, db.Commander{Level: caso.lv}, corre, nil); got != caso.want {
			t.Errorf("condición %s (tipo %d, nivel %d): %v, se esperaba %v", caso.cond, caso.config.Type, caso.lv, got, caso.want)
		}
	}
}

// TestMotor_Dorm_TicksDeUnBuff: los ticks i (first..last) terminan en load +
// i × period y cuentan dentro de [from, to].
func TestMotor_Dorm_TicksDeUnBuff(t *testing.T) {
	const load, period, fed = 1000, 15, 40
	casos := []struct {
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
	for _, caso := range casos {
		if got := dormBuffTicks([]dormBuff{caso.buff}, load, period, 1, fed); math.Abs(got-caso.want) > 1e-9 {
			t.Errorf("%+v: %v, se esperaba %v", caso.buff, got, caso.want)
		}
	}
	if got := dormBuffTicks([]dormBuff{{effect: 100, to: load + 10*period}}, load, period, 5, 8); got != 4 {
		t.Errorf("ticks 5..8 con el buff hasta el 10: %v, se esperaba 4", got)
	}
	if got := dormBuffTicks([]dormBuff{{effect: 100}}, load, period, 41, 40); got != 0 {
		t.Errorf("sin ticks: %v", got)
	}
}

// TestMotor_Dorm_SinComida: los ticks que la comida no cubre dan un cuarto
// [wiki EN: Dorm § Training: "EXP per hour × 0.25"], con sus buffs: comida
// para 10 de 40 ticks y Full Course en los 40: base × (10 × 1,2 + 0,25 × 30 ×
// 1,2); sin comida, base × 0,25 × 40 y no come nada.
func TestMotor_Dorm_SinComida(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	dorm, base, now := dormDePrueba(t, game, c, 40)
	perTick := dormTickFood(dorm, 1)
	enTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.SetDormFood(tx.ctx, db.SetDormFoodParams{DormFood: 10 * perTick, ID: c.ID}); err != nil {
			return err
		}
		return tx.SetActivityKeyValue(tx.ctx, c.ID, playerBuffStore, playerBuffList, 3, uint32(now+3600))
	})
	var reply *protobuf.SC_19027
	enTx(t, game, c.ID, func(tx *Tx) (err error) {
		reply, err = tx.settleDorm(now)
		return err
	})
	if want := uint32(math.Floor(base * (10*1.2 + 0.25*30*1.2))); reply.GetExp() != want || reply.GetFood() != 10*perTick {
		t.Fatalf("comida para 10 de 40 ticks: EXP %d y comida %d, se esperaba %d y %d", reply.GetExp(), reply.GetFood(), want, 10*perTick)
	}

	sin := nuevoComandante(t, game.DB, time.Now())
	_, base, now = dormDePrueba(t, game, sin, 40)
	enTx(t, game, sin.ID, func(tx *Tx) error { return tx.SetDormFood(tx.ctx, db.SetDormFoodParams{DormFood: 0, ID: sin.ID}) })
	enTx(t, game, sin.ID, func(tx *Tx) (err error) {
		reply, err = tx.settleDorm(now)
		return err
	})
	if want := uint32(math.Floor(base * 0.25 * 40)); reply.GetExp() != want || reply.GetFood() != 0 {
		t.Fatalf("sin comida: EXP %d y comida %d, se esperaba %d y 0", reply.GetExp(), reply.GetFood(), want)
	}
}
