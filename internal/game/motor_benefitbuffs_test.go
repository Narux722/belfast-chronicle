package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Buffs_EdificioPorNivel (auditoría de buffs del 2026-12-06): un
// edificio de evento da el buff de su nivel (Manjuu Café: Combat Insight I,
// II o III), no los tres sumados; sin nivel guardado, el 1.
func TestMotor_Buffs_EdificioPorNivel(t *testing.T) {
	buffs := buildingConfigs()[1].Buff
	if len(buffs) != 3 {
		t.Fatalf("edificio 1: %v", buffs)
	}
	nivel := func(n uint32) map[uint32][]*protobuf.KEYVALUE_P11 {
		return map[uint32][]*protobuf.KEYVALUE_P11{buildingLevelList: {{Key: proto.Uint32(1), Value: proto.Uint32(n)}}}
	}
	for _, caso := range []struct {
		lists map[uint32][]*protobuf.KEYVALUE_P11
		want  uint32
	}{{nil, buffs[0]}, {nivel(2), buffs[1]}, {nivel(3), buffs[2]}, {nivel(9), buffs[2]}} {
		if got := buildingLevelBuff(1, caso.lists); len(got) != 1 || got[0] != caso.want {
			t.Errorf("%v: %v, se esperaba [%d]", caso.lists, got, caso.want)
		}
	}
}

// TestMotor_Buffs_SumaActivos: los buffs del jugador cuentan hasta su
// vencimiento, por tipo, y uno con condición de capítulo solo en sus
// capítulos (ActivityBuff:checkChaper).
func TestMotor_Buffs_SumaActivos(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ahora := time.Now()
	enTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.addPlayerBuff(7, 3600, ahora); err != nil { // ship_battle_exp 100
			return err
		}
		return tx.addPlayerBuff(300204, 3600, ahora) // ship_battle_intimacy 1, capítulo 1940021
	})
	ctx := context.Background()
	exp, err := benefitSum(ctx, game.DB.Queries, c.ID, benefitShipBattleExp, 0, ahora)
	if err != nil || exp != 100 {
		t.Errorf("ship_battle_exp: %v %v, se esperaba 100", exp, err)
	}
	for capitulo, want := range map[uint32]float64{1940021: 1, 1940022: 0, 0: 0} {
		if got, _ := benefitSum(ctx, game.DB.Queries, c.ID, benefitShipBattleIntimacy, capitulo, ahora); got != want {
			t.Errorf("ship_battle_intimacy en %d: %v, se esperaba %v", capitulo, got, want)
		}
	}
	if got, _ := benefitSum(ctx, game.DB.Queries, c.ID, benefitShipBattleExp, 0, ahora.Add(2*time.Hour)); got != 0 {
		t.Errorf("vencido: %v", got)
	}
}

// TestMotor_Buffs_CondicionPT: un buff con condición ["pt", recurso, desde,
// hasta] vale con el recurso del comandante en [desde, hasta)
// (ActivityBuff:isActivate); y el buff de la academia (skill_learncost_up,
// Academic Achievement, 300 = 3 %) se suma por tipo.
func TestMotor_Buffs_CondicionPT(t *testing.T) {
	recursos := map[uint32]uint32{522: 1500}
	for cond, want := range map[string]bool{`["pt", 522, 1000, 2000]`: true, `["pt", 522, 0, 1000]`: false, `["pt", 522, 1500, 3500]`: true, `["pt", 381, 0, 10]`: true, `["pt", 381, 15, 30]`: false} {
		if got := benefitConditionHolds([]byte(cond), activityConfig{}, db.Commander{}, func(uint32) bool { return true }, recursos); got != want {
			t.Errorf("%s con %v: %v, se esperaba %v", cond, recursos, got, want)
		}
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ahora := time.Now()
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.addPlayerBuff(10, 3600, ahora) })
	if got, err := benefitSum(context.Background(), game.DB.Queries, c.ID, benefitSkillLearnCostUp, 0, ahora); err != nil || got != 300 {
		t.Errorf("skill_learncost_up: %v %v, se esperaba 300", got, err)
	}
}
