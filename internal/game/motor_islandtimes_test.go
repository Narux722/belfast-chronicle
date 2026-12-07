package game

import (
	"math"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Isla_ProduccionConEstados (auditoría de buffs del 2026-12-06):
// el tiempo de cada ciclo de una delegación cuenta los estados del personaje
// como el cliente (CalculateTimeToProductFormula): sin estados, el de
// siempre; con un +5 % de velocidad en el sitio (Farming Stat Boost, 8 h),
// más corto mientras dura; en otro sitio, igual que sin él.
func TestMotor_Isla_ProduccionConEstados(t *testing.T) {
	var chara uint32
	for id := range productionCharas {
		chara = id
		break
	}
	var formulaID uint32
	for id, f := range productionFormulas {
		if f.Workload > 0 {
			formulaID = id
			break
		}
	}
	if chara == 0 || formulaID == 0 {
		t.Skip("sin personajes o fórmulas")
	}
	formula := productionFormulas[formulaID]
	ahora := time.Now()
	nave := &protobuf.PB_ISLAND_SHIP{Id: proto.Uint32(chara), Lv: proto.Uint32(1)}
	grado := float64(statGrade(shipStat(nave, formula.Attribute)).Effect)
	base := float64(productionBaseEfficiency)
	sinEstado := uint32(math.Floor(float64(formula.Workload) / (base * (1 + 0.01*grado))))
	if got := statusCycleTimes(nave, float64(formula.Workload), formula.Attribute, 101, 2, 0, ahora); got[0] != sinEstado || got[1] != sinEstado {
		t.Fatalf("sin estados: %v, se esperaba %d", got, sinEstado)
	}
	nave.BuffList = []*protobuf.PB_ISLAND_BUFF{{Id: proto.Uint32(2), StartTime: proto.Uint32(uint32(ahora.Unix()))}}
	// los primeros 8 h a +5 %, el resto a la velocidad de siempre
	rapida, normal := base*(1+0.01*(grado+5)), base*(1+0.01*grado)
	conEstado := uint32(math.Floor(float64(formula.Workload) / rapida))
	if conEstado > 28800 {
		conEstado = 28800 + uint32(math.Floor((float64(formula.Workload)-28800*rapida)/normal))
	}
	if got := statusCycleTimes(nave, float64(formula.Workload), formula.Attribute, 101, 1, 0, ahora); got[0] != conEstado || conEstado >= sinEstado {
		t.Errorf("con +5 %% en el sitio 101: %v, se esperaba %d (sin él %d)", got, conEstado, sinEstado)
	}
	if got := statusCycleTimes(nave, float64(formula.Workload), formula.Attribute, 703, 1, 0, ahora); got[0] != sinEstado {
		t.Errorf("en otro sitio: %v, se esperaba %d", got, sinEstado)
	}
}

// TestMotor_Isla_ProduccionExtra: la habilidad "Fruit-Harvesting Expertise"
// (SHIP_PRODUCT_EXTRA, [[501], 1, 6] en el nivel 1) da 1 de más con un 6 % de
// chance por ciclo en Sweetscent Orchard (501) y nada en otro sitio.
func TestMotor_Isla_ProduccionExtra(t *testing.T) {
	var chara uint32
	for id, config := range productionCharas {
		if effects := productionSkills[config.SkillID].SkillEffect; len(effects) > 0 && len(effects[0]) > 0 && effects[0][0] == 10130 {
			chara = id
		}
	}
	if chara == 0 {
		t.Skip("sin personaje con Fruit-Harvesting Expertise")
	}
	nave := &protobuf.PB_ISLAND_SHIP{Id: proto.Uint32(chara), BreakLv: proto.Uint32(productionCharas[chara].SkillUnlock), SkillLv: proto.Uint32(1)}
	extra := productExtra(nave, 501)
	if len(extra) != 1 || extra[0] != [2]float64{1, 6} {
		t.Fatalf("en 501: %v", extra)
	}
	if got := rollProductExtra(extra, func() float64 { return 0.05 }); got != 1 {
		t.Errorf("tirada 5 %%: %d", got)
	}
	if got := rollProductExtra(extra, func() float64 { return 0.07 }); got != 0 {
		t.Errorf("tirada 7 %%: %d", got)
	}
	if got := productExtra(nave, 101); len(got) != 0 {
		t.Errorf("en otro sitio: %v", got)
	}
}
