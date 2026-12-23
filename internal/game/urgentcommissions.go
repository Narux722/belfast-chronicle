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
//   - the client [client: model/proxy/eventproxy.lua; model/vo/eventinfo.lua;
//     controller/command/chapterauto/endchapterautocommand.lua]: SC_13011
//     adds its collection to the list and shows the new one; EventInfo drops
//     one never started once over_time passes; the handover's summary lists
//     the ids SC_13011 brought between CS_13014 and SC_13015, so the push goes
//     ahead of the reply.
//
// The chances are the CN wiki's (委托机制及利用方法 § 紧急委托掉率, a players'
// study the page says its own practice bears out in chapter 2 and in the
// events' A maps): 0.5 % on entering a Main Campaign map and 0.25 % an event's,
// 3 % a won battle against a common fleet and 7.5 % against the boss, none in
// chapter 1. The Handover's official notes (August 2026) say it of any stage
// handed over with a permit, and it takes the campaign's, the events' and the
// War Archives' (EN wiki, Combat): the archives' maps are taken as an event's.
// The escort maps, an event's EX stage, which gives nothing, the exercises and
// the daily raids offer none. No
// source gives how many can wait at once or how one is picked:
// urgentCommissionMax is no source, and one is picked evenly among those
// open at the commander's level not on the list.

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
	// the chances one is offered, in hundredths of a percent: entering a Main
	// Campaign map or an event's, winning against a common fleet, against the
	// boss (also a stage handed over with a permit)
	urgentChanceEnter  = 50
	urgentChanceEvent  = 25
	urgentChanceCommon = 300
	urgentChanceBoss   = 750
	// Operation Siren offers them too. The same page of the CN wiki: its rate is
	// extremely low (大型作战委托掉率极低), and the Obscured Zones' reinforcement
	// fleets never do (支援舰队(蓝绿色小怪）不会掉落委托); the JP notice of its
	// Handover: a delegated sector can (緊急軍事委託を出現させることができます). No
	// source has a number: a battle has the lowest one that page gives, the 0.25 %
	// of entering an event map, and a sector ten battles' worth
	urgentChanceSiren       = 25
	urgentChanceSirenSector = 250
	// urgentCommissionMax is how many urgent commissions can be on the list
	// at once, offered or running. no source
	urgentCommissionMax = 8
)

// urgentCommissionRoll tells whether a chance (hundredths of a percent)
// offers an urgent commission (the tests make it certain).
var urgentCommissionRoll = func(chance uint32) bool { return rand.Uint32N(10000) < chance }

// urgentEnterChance is the chance entering a chapter offers one, 0 for the
// chapters that never do, in battle neither: chapter 1, normal or Hard, an EX
// stage and what isn't the campaign's, an event's or the War Archives' (their
// maps are Map.EVENT, ACTIVITY_EASY, ACTIVITY_HARD and ACT_EXTRA).
func urgentEnterChance(chapterID uint32) uint32 {
	switch chapterQuotaRules()[chapterID].mapType {
	case mapTypeScenario, mapTypeElite:
		if (chapterID%10000)/100 != 1 {
			return urgentChanceEnter
		}
	case mapTypeEvent, mapTypeEventEasy, mapTypeEventHard, mapTypeEventExtra:
		if !chapterOilRules()[chapterID].extra {
			return urgentChanceEvent
		}
	}
	return 0
}

// expedition_data_by_map type of the events' maps and of the War Archives'
// (model/vo/map.lua).
const (
	mapTypeEvent      = 3 // Map.EVENT
	mapTypeEventEasy  = 4 // Map.ACTIVITY_EASY
	mapTypeEventHard  = 5 // Map.ACTIVITY_HARD
	mapTypeEventExtra = 8 // Map.ACT_EXTRA
)

// offerUrgentCommissions rolls each of chances (hundredths of a percent),
// one urgent commission at most each, offers those that come up (each for
// its `time` from now) and pushes them with SC_13011 ahead of the reply.
func (tx *Tx) offerUrgentCommissions(chances []uint32, level uint32, now time.Time) error {
	hits := 0
	for _, chance := range chances {
		if urgentCommissionRoll(chance) {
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
