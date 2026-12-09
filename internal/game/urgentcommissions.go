package game

// Urgent commissions: collection_template type 2, offered for their `time`
// after a battle and waiting in the commission list's urgent tab.
//
// What the sources fix:
//   - the wiki EN's Commissions page: "When finishing a Campaign battle,
//     there is a chance for one of these Commissions to appear. They
//     disappear after a certain amount of time"; its Combat page and the
//     handover notes: a stage handed over with a Handover Permit "has a
//     chance to create an Urgent Commission (up to 1 per stage)"; the wiki
//     JP's commission list: they appear at random, with no pattern found;
//   - the client [cliente: model/proxy/eventproxy.lua; model/vo/eventinfo.lua;
//     controller/command/chapterauto/endchapterautocommand.lua]: SC_13011
//     adds its collection to the list and shows the new one; EventInfo drops
//     one never started once over_time passes; the handover's summary lists
//     the ids SC_13011 brought between CS_13014 and SC_13015, so the push goes
//     ahead of the reply.
//
// No source gives the chance, how many can wait at once or how one is picked:
// urgentCommissionPercent and urgentCommissionMax are sin fuente, and one is
// picked evenly among those open at the commander's level not on the list.

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	// commissionTypeUrgent is collection_template type 2, the commissions
	// with a time limit offered after battles
	commissionTypeUrgent = 2
	// urgentCommissionPercent is the chance a won Main Campaign battle, or a
	// Main Campaign stage handed over with a permit, offers one. sin fuente
	urgentCommissionPercent = 5
	// urgentCommissionMax is how many urgent commissions can be on the list
	// at once, offered or running. sin fuente
	urgentCommissionMax = 8
)

// urgentCommissionRoll tells whether one chance offers an urgent commission
// (the tests make it certain).
var urgentCommissionRoll = func() bool { return rand.IntN(100) < urgentCommissionPercent }

// mainCampaignMap tells the Main Campaign's chapters, normal (Map.SCENARIO)
// and Hard (Map.ELITE), from the others (events, War Archives, the boss rush).
func mainCampaignMap(chapterID uint32) bool {
	switch chapterQuotaRules()[chapterID].mapType {
	case mapTypeScenario, mapTypeElite:
		return true
	}
	return false
}

// offerUrgentCommissions rolls chances urgent commissions, at most one each,
// offers those that come up (each for its `time` from now) and pushes them
// with SC_13011 ahead of the reply.
func (tx *Tx) offerUrgentCommissions(chances int, level uint32, now time.Time) error {
	hits := 0
	for range chances {
		if urgentCommissionRoll() {
			hits++
		}
	}
	if hits == 0 {
		return nil
	}
	rows, err := tx.ListCommissions(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	unix := uint32(now.Unix())
	waiting := 0
	for _, row := range rows {
		expired := row.FinishTime == 0 && row.OverTime > 0 && row.OverTime <= unix
		if commissionConfigs[row.CollectionID].Type == commissionTypeUrgent && !expired {
			waiting++
		}
	}
	var candidates []uint32
	for id, config := range commissionConfigs {
		if config.Type == commissionTypeUrgent && config.Lv <= level && !slices.ContainsFunc(rows, func(row db.CommanderCommission) bool { return row.CollectionID == id }) {
			candidates = append(candidates, id)
		}
	}
	slices.Sort(candidates)
	rand.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	n := min(hits, max(urgentCommissionMax-waiting, 0), len(candidates))
	if n == 0 {
		return nil
	}
	offered := make([]*protobuf.COLLECTIONINFO, 0, n)
	for _, id := range candidates[:n] {
		over := uint32(0)
		if limit := commissionConfigs[id].Time; limit > 0 {
			over = unix + limit
		}
		if err := tx.OfferCommission(tx.ctx, db.OfferCommissionParams{CommanderID: tx.commanderID, CollectionID: id, OverTime: over}); err != nil {
			return err
		}
		offered = append(offered, commissionInfo(db.CommanderCommission{CollectionID: id, OverTime: over}, nil))
	}
	slices.SortFunc(offered, func(a, b *protobuf.COLLECTIONINFO) int { return cmp.Compare(a.GetId(), b.GetId()) })
	tx.push(&protobuf.SC_13011{Collection: offered})
	return nil
}
