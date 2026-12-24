package game

// Tests of what a Clearing Mode sortie takes from its chapter_template_loop
// row before the map opens.

import (
	"encoding/json"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Map_ClearingFleets: the fleets of a sortie are checked against
// the row it runs on. A stage without submarines whose loop row has one takes
// it in Clearing Mode, and only there.
func TestEngine_Map_ClearingFleets(t *testing.T) {
	const stage = 304
	surface, submarine := chapterTemplates[stage], submarineOfTest(t)
	if surface == nil || chapterLoopTemplates[stage] == nil {
		t.Skip("the tables have no 3-4")
	}
	normal, loop := *surface, *chapterLoopTemplates[stage]
	normal.submarineNum, loop.submarineNum = 0, 1
	oldLoop := chapterLoopTemplates[stage]
	chapterTemplates[stage], chapterLoopTemplates[stage] = &normal, &loop
	t.Cleanup(func() { chapterTemplates[stage], chapterLoopTemplates[stage] = surface, oldLoop })
	t.Cleanup(extDefaults["oldEventBossLoopExt"]())
	t.Cleanup(extDefaults["clearingModeOpenExt"]())

	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	var fleet, under []uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, template := range []uint32{101171, 201211, submarine} {
			ship, err := tx.AddShip(template)
			if err != nil {
				return err
			}
			if template == submarine {
				under = append(under, ship.GetId())
			} else {
				fleet = append(fleet, ship.GetId())
			}
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	if err := game.DB.Queries.SaveChapterProgress(t.Context(), db.SaveChapterProgressParams{CommanderID: c.ID, ChapterID: stage, Progress: 100, PassCount: 3}); err != nil {
		t.Fatal(err)
	}
	for _, sortie := range []struct {
		loop    uint32
		refused bool
	}{{0, true}, {1, false}} {
		client := fakeClient(c.ID)
		if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(stage), LoopFlag: proto.Uint32(sortie.loop), Fleet: &protobuf.FLEET_INFO{
			Id:            proto.Uint32(1),
			MainTeam:      []*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: fleet}},
			SubmarineTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: under}},
		}}); err != nil {
			t.Fatal(err)
		}
		if got := firstOne[*protobuf.SC_13102](t, client, 13102).GetResult() != 0; got != sortie.refused {
			t.Errorf("loop_flag %d with a submarine: refused = %v", sortie.loop, got)
		}
	}
}

// TestEngine_Map_UnknownSirenFleets: a Siren fleet expedition_data_template
// doesn't have is not put on a map (the client has no row to draw it with).
func TestEngine_Map_UnknownSirenFleets(t *testing.T) {
	var known uint32
	for id := range expeditionTemplates {
		known = max(known, id)
	}
	list, err := json.Marshal([]uint32{known + 1, known, known + 2})
	if err != nil {
		t.Fatal(err)
	}
	row := chapterConfig{AIRefresh: json.RawMessage(`[1]`), AIExpeditionList: list}
	if _, champions := championRules(row); !slices.Equal(champions, []uint32{known}) {
		t.Errorf("fleets = %v, want only %d", champions, known)
	}
	row.AIExpeditionList = json.RawMessage(`[4294967295]`)
	if refresh, champions := championRules(row); refresh != nil || champions != nil {
		t.Errorf("a map with none of its fleets known brings %v, %v", refresh, champions)
	}
}

// TestEngine_Map_FleetsStartOnTheMap: every fleet a stage takes starts on a
// cell of its own that can be walked, also where the map has fewer born cells
// than fleets (SP.1 Intelligence).
func TestEngine_Map_FleetsStartOnTheMap(t *testing.T) {
	for id, template := range chapterTemplates {
		if len(template.grids) == 0 {
			continue
		}
		fleets := sortieFleets{}
		for i := range template.groupNum {
			fleets.main = append(fleets.main, sortieFleet{team: &protobuf.TEAM_INFO{Id: proto.Uint32(i + 1), ShipList: []uint32{i + 1}}})
		}
		session := &chapterSession{template: template, info: newChapter(template, fleets, 0)}
		stands := map[[2]uint32]bool{}
		for _, group := range session.info.GetMainGroupList() {
			at := [2]uint32{group.GetPos().GetRow(), group.GetPos().GetColumn()}
			if stands[at] || !session.walkableCell(at[0], at[1]) {
				t.Errorf("stage %d: fleet %d starts on %v (taken = %v)", id, group.GetId(), at, stands[at])
			}
			stands[at] = true
		}
	}
}
