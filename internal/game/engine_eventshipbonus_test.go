package game

import (
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// resourceIn is how much of a resource the drops have.
func resourceIn(drops []*protobuf.DROPINFO, resource uint32) (n uint32) {
	for _, drop := range drops {
		if drop.GetType() == dropTypeResource && drop.GetId() == resource {
			n += drop.GetNumber()
		}
	}
	return n
}

// eventPTCompanions are the companion pages whose points come with the event PT:
// the activity its entries name, its ship and one of its event's stages.
var eventPTCompanions = []struct{ page, entry, ship, event, gives uint32 }{
	{page: 5994, entry: 5995, ship: 30713, event: 50003, gives: 10},
	{page: 50153, entry: 50154, ship: 1140001, event: 50166, gives: 10},
	{page: 50253, entry: 50254, ship: 1150005},
	{page: 6026, entry: 6026, ship: 1060011, event: 6036, gives: 10},
}

// TestEngine_EventPT_TwiceWithTheCompanion: a boss of the campaign and one of the
// event's give the page twice its points with its ship afloat, as SC_40004 says.
func TestEngine_EventPT_TwiceWithTheCompanion(t *testing.T) {
	official(t)
	withVariable(t, &eventDailyBonuses, func() map[uint32]eventDailyBonus { return nil }) // its first win of the day aside
	pages := 0
	for _, page := range companionPages() {
		if page.EventPT {
			pages++
		}
	}
	if pages != len(eventPTCompanions) {
		t.Errorf("%d pages checked of %d", len(eventPTCompanions), pages)
	}
	for _, test := range eventPTCompanions {
		t.Run(strconv.FormatUint(uint64(test.page), 10), func(t *testing.T) {
			if _, known := activityConfigs[test.page]; !known {
				t.Skip("the client no longer has this page")
			}
			page := openTestActivity(t, test.page, activityTypePTBuff)
			if test.entry != test.page {
				openTestActivity(t, test.entry, activityConfigs[test.entry].Type)
			}
			resource := eventPages().pts[page.ConfigID].Pt
			stages := map[uint32]uint32{301: 7}
			if test.event != 0 {
				openTestActivity(t, test.event, activityConfigs[test.event].Type)
				stages[firstStageOf(test.event)] = test.gives
			}
			for stage, gives := range stages {
				for lead, want := range map[uint32]uint32{101171: gives, templateOfGroup(t, test.ship): 2 * gives} {
					game, cid, reply := beatBossOf(t, stage, []uint32{lead, 101171}, nil)
					if said, has := resourceIn(reply.GetDropInfo(), resource), stateOf(t, game, cid, page).Data1; said != want || has != want {
						t.Errorf("stage %d with %d gives %d and the page has %d, want %d", stage, lead, said, has, want)
					}
				}
			}
			paid := []*protobuf.DROPINFO{dropInfo(dropTypeResource, resource, 7), dropInfo(dropTypeResource, ResourceGold, 5)}
			sunk := companionFleet{stats: []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(1), HpRest: proto.Uint32(0)}}, byID: map[uint32]db.Ship{1: {ID: 1, TemplateID: templateOfGroup(t, test.ship)}}}
			if drops := fleetEventPT(paid, 0, true, sunk, time.Now()); resourceIn(drops, resource) != 7 {
				t.Errorf("with her sunk it gives %v", drops)
			}
			sunk.stats[0].HpRest = proto.Uint32(1)
			if drops := fleetEventPT(paid, 0, true, sunk, time.Now()); resourceIn(drops, resource) != 14 || resourceIn(drops, ResourceGold) != 5 || resourceIn(paid, resource) != 7 {
				t.Errorf("with her afloat it gives %v of %v", drops, paid)
			}
			if drops := fleetEventPT(paid, 0, false, sunk, time.Now()); resourceIn(drops, resource) != 7 {
				t.Errorf("an enemy that isn't the boss gives %v", drops)
			}
		})
	}
}

// TestEngine_EventPT_OwnShips: the bosses of the three events with ships of their
// own give 35, 85 and 200 with one of them afloat, 30, 70 and 150 without (wiki
// EN, the table of each), and two add no more than one.
func TestEngine_EventPT_OwnShips(t *testing.T) {
	now := time.Now()
	for _, event := range []struct {
		activity, resource uint32
		bosses             [3]uint32
		ships, others      []uint32
	}{
		{4747, 312, [3]uint32{1580013, 1580113, 1580213}, []uint32{90302, 60502, 80103, 80104}, []uint32{10117}},
		{4940, 361, [3]uint32{1730013, 1731013, 1732013}, []uint32{90202, 80501, 80107, 90201, 970204, 90302, 970302}, []uint32{10117}},
		{5541, 429, [3]uint32{1840013, 1841013, 1842013}, []uint32{30701, 30702, 30507, 30510, 30511, 39907, 30706}, []uint32{10117, 30709, 30710, 30517}},
	} {
		if _, known := activityConfigs[event.activity]; !known {
			t.Logf("the client no longer has %d", event.activity)
			continue
		}
		openTestActivity(t, event.activity, activityConfigs[event.activity].Type)
		gives := func(boss uint32, hp uint32, groups ...uint32) uint32 {
			fleet := companionFleet{byID: map[uint32]db.Ship{}}
			for i, group := range groups {
				id := uint32(i + 1)
				fleet.byID[id] = db.Ship{ID: id, TemplateID: templateOfGroup(t, group)}
				fleet.stats = append(fleet.stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(hp)})
			}
			return resourceIn(fleetEventPT(eventPTTableDrops(boss, 1, now), boss, true, fleet, now), event.resource)
		}
		for i, boss := range event.bosses {
			without, with := []uint32{30, 70, 150}[i], []uint32{35, 85, 200}[i]
			for _, group := range event.ships {
				if n := gives(boss, fullHP, group); n != with {
					t.Errorf("%d: the boss %d with %d gives %d, want %d", event.activity, boss, group, n, with)
				}
			}
			for _, group := range event.others {
				if n := gives(boss, fullHP, group); n != without {
					t.Errorf("%d: the boss %d with %d gives %d, want %d", event.activity, boss, group, n, without)
				}
			}
			if two, sunk := gives(boss, fullHP, event.ships...), gives(boss, 0, event.ships[0]); two != with || sunk != without {
				t.Errorf("%d: the boss %d gives %d with all of them and %d with one sunk, want %d and %d", event.activity, boss, two, sunk, with, without)
			}
		}
	}
}

// TestEngine_EventPT_OwnShipsInABattle: SP1 of the rerun of Anthem of Remembrance won with
// Marseillaise gives 35, and 30 without her, as SC_40004 says.
func TestEngine_EventPT_OwnShipsInABattle(t *testing.T) {
	official(t)
	withVariable(t, &eventDailyBonuses, func() map[uint32]eventDailyBonus { return nil }) // its first win of the day aside
	const event, resource, stage = 50213, 581, 1730001
	config, known := activityConfigs[event]
	if !known || chapterTemplates[stage] == nil {
		t.Skip("the client no longer has this event")
	}
	openTestActivity(t, event, config.Type)
	alone, with := uint32(0), uint32(0)
	for _, lead := range []uint32{101171, templateOfGroup(t, 90202)} {
		_, _, reply := beatBossOf(t, stage, []uint32{lead, 101171}, nil)
		if n := resourceIn(reply.GetDropInfo(), resource); lead == 101171 {
			alone = n
		} else {
			with = n
		}
	}
	if alone != 30 || with != 35 {
		t.Errorf("SP1 gives %d, and %d with Marseillaise, want 30 and 35", alone, with)
	}
}
