package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_UrgentCommissions: a won campaign battle (or a Handover stage
// with a permit) can offer an urgent commission (type 2), which stays in the
// list until its `time` and is notified with SC_13011 before the answer.
// Before, the engine never offered them. At most urgentCommissionMax at a
// time.
func TestEngine_UrgentCommissions(t *testing.T) {
	before := urgentCommissionRoll
	urgentCommissionRoll = func(uint32) bool { return true }
	t.Cleanup(func() { urgentCommissionRoll = before })

	open := 0
	for _, config := range commissionConfigs {
		if config.Type == commissionTypeUrgent && config.Lv <= 120 {
			open++
		}
	}
	if open < urgentCommissionMax {
		t.Fatalf("only %d urgent ones in the tables", open)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	now := time.Now()
	offer := func(chances int) []*protobuf.COLLECTIONINFO {
		t.Helper()
		tx, _ := inTx(t, game, c.ID, func(tx *Tx) error { return tx.offerUrgentCommissions(make([]uint32, chances), 120, now) })
		for _, push := range tx.pushes {
			if msg, ok := push.(*protobuf.SC_13011); ok {
				return msg.GetCollection()
			}
		}
		return nil
	}
	urgent := func() []db.CommanderCommission {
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
	if got := offer(3); len(got) != 3 {
		t.Fatalf("SC_13011 with %d commissions, 3 were expected", len(got))
	}
	for _, row := range urgent() {
		if want := uint32(now.Unix()) + commissionConfigs[row.CollectionID].Time; row.OverTime != want || row.FinishTime != 0 {
			t.Errorf("commission %d: over_time %d (expected %d), finish_time %d", row.CollectionID, row.OverTime, want, row.FinishTime)
		}
	}
	if got := offer(20); len(got) != urgentCommissionMax-3 {
		t.Errorf("with the cap, SC_13011 brought %d", len(got))
	}
	if n := len(urgent()); n != urgentCommissionMax {
		t.Errorf("there are %d urgent ones, the cap is %d", n, urgentCommissionMax)
	}
	if got := offer(1); got != nil {
		t.Errorf("past the cap %d more were offered", len(got))
	}
}

// TestEngine_UrgentCommissions_Chances: chapter 1 offers none, normal or Hard;
// the others of the campaign do on entering, and an event's and the War
// Archives' maps half as often, but for the EX stages; an escort map never
// does. A boss's chance is higher than a common fleet's.
func TestEngine_UrgentCommissions_Chances(t *testing.T) {
	const (
		eventA1, archivesD3 = 1880001, 1040016 // one of an event and one of the War Archives
		escort, extraStage  = 20001, 1240021
	)
	for chapter, want := range map[uint32]uint32{
		101: 0, 104: 0, 10101: 0, 201: 50, 1304: 50, 10201: 50,
		eventA1: 25, archivesD3: 25, escort: 0, extraStage: 0,
	} {
		if chapterQuotaRules()[chapter].mapType == 0 {
			t.Fatalf("no chapter %d in the client", chapter)
		}
		if got := urgentEnterChance(chapter); got != want {
			t.Errorf("entering %d: %d hundredths of a percent, %d was expected", chapter, got, want)
		}
	}
	if urgentChanceBoss <= urgentChanceCommon || urgentChanceEnter >= urgentChanceCommon {
		t.Errorf("chances: enter %d, common %d, boss %d", urgentChanceEnter, urgentChanceCommon, urgentChanceBoss)
	}
}
