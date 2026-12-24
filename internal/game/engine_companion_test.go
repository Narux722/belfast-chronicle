package game

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// beatBossOf wins, with an S, the boss of a stage just sortied to with the
// ships of templates, and gives the SC_40004.
func beatBossOf(t *testing.T, stage uint32, templates []uint32, before func(game *Game, commanderID uint32)) (*Game, uint32, *protobuf.SC_40004) {
	t.Helper()
	ctx := context.Background()
	game, cid, fleet := sortieOfTest(t, stage, templates, 0)
	if before != nil {
		before(game, cid)
	}
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	var target *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			target = cell
			break
		}
	}
	if target == nil { // all of its fleets move: the boss takes a cell none is on
		for _, cell := range session.info.CellList {
			if cell.GetItemType() == 0 && !slices.ContainsFunc(session.info.GetAiList(), func(fleet *protobuf.CHAPTERCELLINFO_P13) bool {
				return proto.Equal(fleet.GetPos(), cell.GetPos())
			}) {
				target = cell
				break
			}
		}
	}
	if target == nil {
		t.Fatalf("stage %d without a cell for its boss", stage)
	}
	setCell(target, attachBoss, session.template.bosses[0], cellFlagActive)
	session.info.MainGroupList[0].Pos = cellPos(target.GetPos().GetRow(), target.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(cid)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: target.ItemId, ShipIdList: fleet}); err != nil {
		t.Fatal(err)
	}
	var stats []*protobuf.STATISTICSINFO
	for _, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP)})
	}
	client = fakeClient(cid)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: target.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_40004](t, client, 40004)
	if reply.GetResult() != 0 {
		t.Fatalf("CS_40003 on %d: %d", stage, reply.GetResult())
	}
	return game, cid, reply
}

// companionStages are the stages each companion page is checked on: 3-1 and,
// for the ones whose event pays, one of its stages, with what the notices and
// the wiki say each gives.
var companionStages = []struct {
	page  uint32
	event uint32 // the map activity of the event's stage
	gives uint32
	// campaign is what 3-1 gives a page with amounts of its own, 7 without it
	campaign uint32
}{
	{page: 5314, event: 5301, gives: 10},
	{page: 5321},
	{page: 5885},
	{page: 5362, event: 51033, gives: 10},
	{page: 5909, event: 50825, gives: 7},
	{page: 5986, event: 1000083, gives: 10},
	{page: 4742},
	{page: 4726, event: 4718, gives: 10},
	{page: 50261},
	{page: 50341},
	{page: 30148, event: 30136, gives: 10},
	{page: 30282, event: 30284, gives: 7},
	{page: 30392},
	{page: 955},
	{page: 30186, event: 30172, gives: 30, campaign: 30},
	{page: 30357, campaign: 70},
	{page: 1020, campaign: 120},
}

// firstStageOf is the lowest stage of a map activity.
func firstStageOf(activity uint32) uint32 {
	first := uint32(0)
	for id, template := range chapterTemplates {
		if eventMapActivities()[template.mapID] == activity && len(template.bosses) > 0 && (first == 0 || id < first) {
			first = id
		}
	}
	return first
}

// TestEngine_Companion_BossesFillThePage: on every companion page, a boss of
// the campaign from chapter 3 on and one of its event move the points, as
// SC_40004 says, and the last reward can be claimed. They stayed at 0.
func TestEngine_Companion_BossesFillThePage(t *testing.T) {
	official(t)
	counted := slices.DeleteFunc(slices.Clone(companionPages()), func(page companionPage) bool { return page.Drop != nil || page.EventPT }) // engine_loveletterup_test.go, engine_eventshipbonus_test.go
	if len(companionStages) != len(counted) {
		t.Errorf("%d pages checked of %d", len(companionStages), len(counted))
	}
	for _, test := range companionStages {
		t.Run(strconv.FormatUint(uint64(test.page), 10), func(t *testing.T) {
			if _, known := activityConfigs[test.page]; !known {
				t.Skip("the client no longer has this page")
			}
			page := openTestActivity(t, test.page, activityTypePTBuff)
			row := eventPages().pts[page.ConfigID]
			last := row.Target[len(row.Target)-1]
			points := func(game *Game, cid uint32) uint32 { return stateOf(t, game, cid, page).Data1 }
			check := func(stage, gives uint32) {
				t.Helper()
				game, cid, reply := beatBossOf(t, stage, []uint32{101171, 101171}, func(game *Game, cid uint32) {
					// one boss short of the last reward
					inTx(t, game, cid, func(tx *Tx) error { return tx.creditResourcePT(row.Pt, last-gives) })
				})
				said := uint32(0)
				for _, drop := range reply.GetDropInfo() {
					if drop.GetType() == dropTypeResource && drop.GetId() == row.Pt {
						said += drop.GetNumber()
					}
				}
				if said != gives || points(game, cid) != last {
					t.Fatalf("stage %d gives %d and the page has %d, want %d and %d", stage, said, points(game, cid), gives, last)
				}
				r := operate(t, game, cid, &protobuf.CS_11202{ActivityId: proto.Uint32(test.page), Cmd: proto.Uint32(1), Arg1: proto.Uint32(last)})
				if r.GetResult() != 0 || len(r.GetAwardList()) == 0 {
					t.Errorf("stage %d: the last reward answers %d with %v", stage, r.GetResult(), r.GetAwardList())
				}
			}
			check(301, max(test.campaign, 7))
			if test.event != 0 {
				stage := firstStageOf(test.event)
				if stage == 0 {
					t.Skip("the client no longer has the event's stages")
				}
				openTestActivity(t, test.event, activityConfigs[test.event].Type)
				check(stage, test.gives)
			}
		})
	}
}

// TestEngine_Companion_WhatPays: chapters 1 and 2, a fleet that isn't the
// boss, a hard map, an EX stage and a page that isn't running give nothing;
// chapter 16 gives 20; the page's ship afloat doubles it, sunk it doesn't.
func TestEngine_Companion_WhatPays(t *testing.T) {
	t.Cleanup(extDefaults["companionTrustExt"]())
	const page, ship = 5314, 30714
	now := time.Now()
	trust := func(stage uint32, boss bool) uint32 {
		template := chapterTemplates[stage]
		if template == nil || len(template.bosses) == 0 {
			t.Fatalf("no stage %d", stage)
		}
		total := uint32(0)
		for _, drop := range companionTrustDrops(template, template.bosses[0], boss, companionFleet{}, now) {
			total += drop.GetNumber()
		}
		return total
	}
	closeTestActivity(t, page)
	if n := trust(301, true); n != 0 {
		t.Errorf("with the page closed, 3-1 gives %d", n)
	}
	openTestActivity(t, page, activityTypePTBuff)
	for stage, want := range map[uint32]uint32{101: 0, 204: 0, 301: 7, 1304: 17, 1501: 19, 1604: 20} {
		if n := trust(stage, true); n != want {
			t.Errorf("stage %d gives %d, want %d", stage, n, want)
		}
	}
	if n := trust(301, false); n != 0 {
		t.Errorf("an enemy that isn't the boss gives %d", n)
	}
	for id, template := range chapterTemplates {
		activity := eventMapActivities()[template.mapID]
		if activity == 5301 && chapterLabels()[id].model == chapterModelExtra && len(template.bosses) > 0 {
			openTestActivity(t, activity, activityConfigs[activity].Type)
			if n := trust(id, true); n != 0 {
				t.Errorf("the EX stage %d gives %d", id, n)
			}
		}
	}
	template := chapterTemplates[301]
	for hp, want := range map[uint32]uint32{fullHP: 14, 0: 7} {
		stats := []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(1), HpRest: proto.Uint32(hp)}}
		drops := companionTrustDrops(template, template.bosses[0], true, companionFleet{stats: stats, byID: map[uint32]db.Ship{1: {ID: 1, TemplateID: ship*10 + 1}}}, now)
		if len(drops) != 1 || drops[0].GetNumber() != want {
			t.Errorf("with her at %d of HP it gives %v, want %d", hp, drops, want)
		}
	}
}

// TestEngine_Companion_HunterOfTheFjord: a page that is a list of missions. Its
// bosses give the points its missions count, by the event's ranking.
func TestEngine_Companion_HunterOfTheFjord(t *testing.T) {
	official(t)
	const page, ranking, maps, points, last = 30701, 30497, 30495, 120, 14224
	for _, id := range []uint32{page, ranking, maps} {
		openTestActivity(t, id, activityConfigs[id].Type)
	}
	for stage, gives := range map[uint32]uint32{301: 7, 1200002: 10, 1200004: 14} {
		game, cid, reply := beatBossOf(t, stage, []uint32{101171, 101171}, func(game *Game, cid uint32) {
			inTx(t, game, cid, func(tx *Tx) error { return tx.creditResourcePT(points, taskConfigs[last].TargetNum-gives) })
		})
		said := uint32(0)
		for _, drop := range reply.GetDropInfo() {
			if drop.GetType() == dropTypeResource && drop.GetId() == points {
				said += drop.GetNumber()
			}
		}
		if said != gives {
			t.Errorf("stage %d gives %d, want %d", stage, said, gives)
		}
		if total := stateOf(t, game, cid, activityConfigs[ranking]).Data1; total != taskConfigs[last].TargetNum {
			t.Errorf("stage %d: %d points, want %d", stage, total, taskConfigs[last].TargetNum)
		}
	}
}
