package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_ComisionesUrgentes: una batalla de campaña ganada (o una etapa
// del Handover con permiso) puede ofrecer una comisión urgente (tipo 2), que
// queda en la lista hasta su `time` y se avisa con SC_13011 antes de la
// respuesta. Antes el motor no las ofrecía nunca. A lo sumo
// urgentCommissionMax a la vez.
func TestMotor_ComisionesUrgentes(t *testing.T) {
	antes := urgentCommissionRoll
	urgentCommissionRoll = func() bool { return true }
	t.Cleanup(func() { urgentCommissionRoll = antes })

	abiertas := 0
	for _, config := range commissionConfigs {
		if config.Type == commissionTypeUrgent && config.Lv <= 120 {
			abiertas++
		}
	}
	if abiertas < urgentCommissionMax {
		t.Fatalf("solo %d urgentes en las tablas", abiertas)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	now := time.Now()
	ofrecer := func(chances int) []*protobuf.COLLECTIONINFO {
		t.Helper()
		tx, _ := enTx(t, game, c.ID, func(tx *Tx) error { return tx.offerUrgentCommissions(chances, 120, now) })
		for _, push := range tx.pushes {
			if msg, ok := push.(*protobuf.SC_13011); ok {
				return msg.GetCollection()
			}
		}
		return nil
	}
	urgentes := func() []db.CommanderCommission {
		t.Helper()
		rows, err := game.DB.Queries.ListCommissions(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		var list []db.CommanderCommission
		for _, row := range rows {
			if commissionConfigs[row.CollectionID].Type == commissionTypeUrgent {
				list = append(list, row)
			}
		}
		return list
	}
	if got := ofrecer(3); len(got) != 3 {
		t.Fatalf("SC_13011 con %d comisiones, se esperaban 3", len(got))
	}
	for _, row := range urgentes() {
		if want := uint32(now.Unix()) + commissionConfigs[row.CollectionID].Time; row.OverTime != want || row.FinishTime != 0 {
			t.Errorf("comisión %d: over_time %d (se esperaba %d), finish_time %d", row.CollectionID, row.OverTime, want, row.FinishTime)
		}
	}
	if got := ofrecer(20); len(got) != urgentCommissionMax-3 {
		t.Errorf("con el tope, SC_13011 trajo %d", len(got))
	}
	if n := len(urgentes()); n != urgentCommissionMax {
		t.Errorf("hay %d urgentes, el tope es %d", n, urgentCommissionMax)
	}
	if got := ofrecer(1); got != nil {
		t.Errorf("pasado el tope se ofrecieron %d más", len(got))
	}

	// solo la campaña principal (mapas normales y difíciles)
	var normal, dificil, otro bool
	for id, rule := range chapterQuotaRules() {
		switch rule.mapType {
		case mapTypeScenario:
			normal = normal || mainCampaignMap(id)
		case mapTypeElite:
			dificil = dificil || mainCampaignMap(id)
		default:
			otro = otro || mainCampaignMap(id)
		}
	}
	if !normal || !dificil || otro {
		t.Errorf("mapas de la campaña: normales %v, difíciles %v, otros %v", normal, dificil, otro)
	}
}
