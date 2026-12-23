package game

// What the game shows after a battle and what is kept of the sortie are one
// map: the game never asks for the sortie again until the next login.

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// shownMap is what the client shows of a sortie: what each cell holds (type,
// id, flag and data), the enemy fleets that move, the statuses, the buffs and
// the flags of the cells.
type shownMap struct {
	cells, fleets   map[[2]uint32][4]uint32
	flags           map[[2]uint32][]uint32
	statuses, buffs []uint32
}

// notShown are the item types the client keeps no cell for: nothing, where the
// fleets and the submarines come in, and the two of its Oni maps.
var notShown = []uint32{0, 1, 16, 20, 21}

func (shown *shownMap) take(cells, fleets []*protobuf.CHAPTERCELLINFO_P13, flags []*protobuf.CELLFLAG) {
	at := func(pos *protobuf.CHAPTERCELLPOS_P13) [2]uint32 { return [2]uint32{pos.GetRow(), pos.GetColumn()} }
	content := func(cell *protobuf.CHAPTERCELLINFO_P13) [4]uint32 {
		return [4]uint32{cell.GetItemType(), cell.GetItemId(), cell.GetItemFlag(), cell.GetItemData()}
	}
	for _, cell := range cells {
		if slices.Contains(notShown, cell.GetItemType()) {
			continue // so a cell can't be emptied this way
		}
		shown.cells[at(cell.GetPos())] = content(cell)
		if cell.GetItemType() == attachBoss || earlierBoss(cell) {
			delete(shown.fleets, at(cell.GetPos()))
		}
	}
	for _, fleet := range fleets {
		if fleet.GetItemFlag() != cellFlagDisabled {
			shown.fleets[at(fleet.GetPos())] = content(fleet)
		}
	}
	for _, cell := range flags {
		delete(shown.flags, at(cell.GetPos()))
		if len(cell.GetFlagList()) > 0 {
			shown.flags[at(cell.GetPos())] = slices.Sorted(slices.Values(cell.GetFlagList()))
		}
	}
}

// mapShown is the map a login shows.
func mapShown(info *protobuf.CURRENTCHAPTERINFO) *shownMap {
	shown := &shownMap{cells: map[[2]uint32][4]uint32{}, fleets: map[[2]uint32][4]uint32{}, flags: map[[2]uint32][]uint32{}}
	shown.take(info.GetCellList(), info.GetAiList(), info.GetCellFlagList())
	shown.statuses = slices.Sorted(slices.Values(info.GetExtraFlagList()))
	shown.buffs = slices.Sorted(slices.Values(info.GetBuffList()))
	return shown
}

// result merges SC_13105 as the client does [client:
// model/proxy/chapterproxy.lua OnBattleFinished, model/vo/chapterleveldata.lua].
func (shown *shownMap) result(told *protobuf.SC_13105) {
	shown.take(told.GetMapUpdate(), told.GetAiList(), told.GetCellFlagList())
	shown.statuses = slices.DeleteFunc(shown.statuses, func(status uint32) bool { return slices.Contains(told.GetDelFlagList(), status) })
	shown.statuses = slices.Compact(slices.Sorted(slices.Values(append(shown.statuses, told.GetAddFlagList()...))))
	shown.buffs = slices.Compact(slices.Sorted(slices.Values(append(shown.buffs, told.GetBuffList()...))))
}

// differences are the parts of two maps that aren't the same.
func (shown *shownMap) differences(kept *shownMap) map[string][2]any {
	different := map[string][2]any{}
	compare := func(part string, a, b any) {
		if !reflect.DeepEqual(a, b) {
			different[part] = [2]any{a, b}
		}
	}
	for name, lists := range map[string][2]map[[2]uint32][4]uint32{"cell": {shown.cells, kept.cells}, "fleet": {shown.fleets, kept.fleets}} {
		all := maps.Clone(lists[0])
		maps.Copy(all, lists[1])
		for at := range all {
			if lists[0][at] != lists[1][at] {
				different[fmt.Sprint(name, " on ", at)] = [2]any{lists[0][at], lists[1][at]}
			}
		}
	}
	compare("cell flags", shown.flags, kept.flags)
	compare("statuses", append([]uint32{}, shown.statuses...), append([]uint32{}, kept.statuses...))
	compare("buffs", append([]uint32{}, shown.buffs...), append([]uint32{}, kept.buffs...))
	return different
}

// TestEngine_Map_ResultAsKept: after each battle of a sortie the client asks
// for what it brings (CS_13106) and merges SC_13105 on the map it had: that is
// the map kept, with the waves and the bosses, the Siren fleets, the weather,
// the statuses, the Ally Support and Fever Mode, whichever come and even when
// only one cell changes.
func TestEngine_Map_ResultAsKept(t *testing.T) {
	official(t)
	ctx := context.Background()
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID

	afterBattle := []string{springBattles, springBattle, springDown, springEach, springCells, springBoss}
	stages := map[uint32]bool{101: true}
	picked := map[string]int{}
	for _, id := range sortedKeys(chapterTemplates) {
		template := chapterTemplates[id]
		_, support := ssssStrategies()[id]
		for kind, has := range map[string]bool{
			"Siren fleets": len(template.champions) > 0 && len(template.aiRefresh) > 1 && slices.Max(template.aiRefresh[1:]) > 0,
			"weather":      slices.ContainsFunc(template.weather, func(rule weatherRule) bool { return rule.wave > 0 }),
			"statuses": slices.ContainsFunc(template.events, func(event *stageEvent) bool {
				return len(event.status) > 0 && slices.Contains(afterBattle, event.spring.when)
			}),
			"Ally Support": support,
			"Fever Mode":   feverRules().chapters[id],
			"bosses":       len(template.stageBosses) > 1,
		} {
			if has && picked[kind] < 4 {
				picked[kind]++
				stages[id] = true
			}
		}
	}

	told, alone := map[string]int{}, map[string]int{}
	for _, id := range slices.Sorted(maps.Keys(stages)) {
		session := stageLaidOut(t, id, false)
		if err := session.save(ctx, game.DB.Queries, cmd); err != nil {
			t.Fatal(err)
		}
		for battle := 1; battle <= 30; battle++ {
			session, err := loadChapter(ctx, game.DB.Queries, cmd)
			if err != nil {
				t.Fatal(err)
			}
			enemies := slices.DeleteFunc(session.fleetsOnMap(), func(cell *protobuf.CHAPTERCELLINFO_P13) bool {
				return !isFleetCell(cell) || isDecoy(cell.GetItemId())
			})
			if session.won() || len(enemies) == 0 {
				break
			}
			// the last boss after the rest: its battle ends the sortie
			slices.SortStableFunc(enemies, func(a, b *protobuf.CHAPTERCELLINFO_P13) int {
				rank := func(cell *protobuf.CHAPTERCELLINFO_P13) int {
					if cell.GetItemType() == attachBoss {
						return 1
					}
					return 0
				}
				return cmp.Compare(rank(a), rank(b))
			})
			group := session.info.MainGroupList[0]
			group.Pos = cellPos(enemies[0].GetPos().GetRow(), enemies[0].GetPos().GetColumn())
			winBattle(session, group, enemies[0])
			if err := session.save(ctx, game.DB.Queries, cmd); err != nil {
				t.Fatal(err)
			}
			shown := mapShown(session.info)
			client := fakeClient(cmd)
			if err := game.handleChapterBattleResult(client, &protobuf.CS_13106{}); err != nil {
				t.Fatal(err)
			}
			reply := firstOne[*protobuf.SC_13105](t, client, 13105)
			shown.result(reply)
			kept, err := loadChapter(ctx, game.DB.Queries, cmd)
			if err != nil {
				t.Fatal(err)
			}
			for part, sides := range shown.differences(mapShown(kept.info)) {
				t.Errorf("%d, battle %d: %s, the game shows %v and %v is kept", id, battle, part, sides[0], sides[1])
			}
			_, support := ssssStrategies()[id]
			parts := map[string]bool{
				"one cell":     len(reply.GetMapUpdate()) == 1,
				"cells":        len(reply.GetMapUpdate()) > 1,
				"Siren fleets": len(reply.GetAiList()) > 0,
				"weather":      len(reply.GetCellFlagList()) > 0,
				"new statuses": len(reply.GetAddFlagList()) > 0,
				"old statuses": len(reply.GetDelFlagList()) > 0,
				"Ally Support": support && len(reply.GetBuffList()) > 0,
				"Fever Mode":   !support && len(reply.GetBuffList()) > 0,
			}
			maps.DeleteFunc(parts, func(_ string, has bool) bool { return !has })
			for part := range parts {
				told[part]++
				if len(parts) == 1 {
					alone[part]++
				}
			}
			if t.Failed() {
				t.Logf("%d, battle %d: %v", id, battle, reply)
				break
			}
		}
	}
	t.Logf("%d stages; told %v, with nothing else %v", len(stages), told, alone)
	for _, part := range []string{"one cell", "cells", "Siren fleets", "weather", "new statuses", "old statuses", "Ally Support", "Fever Mode"} {
		if told[part] == 0 {
			t.Errorf("no battle brought %s", part)
		}
	}
	if alone["one cell"] == 0 {
		t.Error("no battle brought one cell and nothing else")
	}
}
