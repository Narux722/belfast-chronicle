//go:build !core

package game

// An event a rotation played with the rows of a rerun and plays now with the ones of its
// first run ("replaced" in event_rotation.json, local_rotationreplaced.go). The two runs
// are the same event with other numbers, and not always the same lists: a rerun adds a
// mission or takes a goods out, its points page has 28 prizes up to 50,000 points where
// the first one had 39 up to 100,000, its portrait frame is won by missions and not by
// points. So what was done goes by what each thing is:
//   - a mission to the one that says the same, or that asks the same;
//   - what was bought in the shop to the same goods, so its limit holds;
//   - the points to the same share of the way, and a prize claimed to the ones that are
//     in its place: the event's ship is at 5,000, 10,000, 20,000 and 30,000 in the
//     rerun's page and at twice each in the first one's;
//   - a map to the one with its name.
// What the new run doesn't have stays apart, with the rows that left (mergeReplaced).

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// runNames are what tells a mission or a stage of one run from the others.
var runNames = sync.OnceValue(func() (names struct {
	missions map[uint32]string
	stages   map[uint32]string
}) {
	missions, _ := gamedata.Table[struct {
		Text string `json:"desc"`
	}]("task_data_template")
	names.missions = make(map[uint32]string, len(missions))
	for id, row := range missions {
		names.missions[id] = strings.TrimSpace(row.Text)
	}
	stages, _ := gamedata.Table[struct {
		Number string `json:"chapter_name"`
	}]("chapter_template")
	names.stages = make(map[uint32]string, len(stages))
	for id, row := range stages {
		names.stages[id] = strings.TrimSpace(row.Number)
	}
	return names
})

// pairUp matches the things of two lists, each once, by the first of the rules that
// finds one: same tells whether two of them (by place) are alike to a rule.
func pairUp(old, now []uint32, rules ...func(i, j int) bool) map[uint32]uint32 {
	pairs, used := map[uint32]uint32{}, map[int]bool{}
	for _, same := range rules {
		for i, from := range old {
			if _, done := pairs[from]; done {
				continue
			}
			for j, to := range now {
				if !used[j] && same(i, j) {
					pairs[from], used[j] = to, true
					break
				}
			}
		}
	}
	return pairs
}

// pairMissions matches the missions of two runs.
func pairMissions(old, now []uint32) map[uint32]uint32 {
	of := func(i, j int) (a, b taskConfig, both bool) {
		a, okA := taskConfigs[old[i]]
		b, okB := taskConfigs[now[j]]
		return a, b, okA && okB && a.SubType == b.SubType && a.TargetNum == b.TargetNum
	}
	text := runNames().missions
	return pairUp(old, now,
		func(i, j int) bool { return old[i] == now[j] },
		func(i, j int) bool {
			_, _, both := of(i, j)
			return both && text[old[i]] != "" && text[old[i]] == text[now[j]]
		},
		func(i, j int) bool {
			a, b, both := of(i, j)
			return both && string(a.TargetID) == string(b.TargetID)
		},
		// the same words counted another way ("Complete 3 Daily Challenges")
		func(i, j int) bool {
			a, okA := taskConfigs[old[i]]
			b, okB := taskConfigs[now[j]]
			return okA && okB && a.TargetNum == b.TargetNum && text[old[i]] != "" && text[old[i]] == text[now[j]]
		},
		// the same list with other words: by place
		func(i, j int) bool {
			_, _, both := of(i, j)
			return i == j && len(old) == len(now) && both
		},
	)
}

// pairGoods matches the goods of two runs of an event's shop.
func pairGoods(old, now []uint32) map[uint32]uint32 {
	goods := eventPages().goods
	return pairUp(old, now, func(i, j int) bool {
		a, okA := goods[old[i]]
		b, okB := goods[now[j]]
		return okA && okB && a.CommodityType == b.CommodityType && a.CommodityID == b.CommodityID && a.Num == b.Num
	})
}

// pairStages matches the stages of two runs, by their number (A1, SP3).
func pairStages(old, now []uint32) map[uint32]uint32 {
	number := runNames().stages
	return pairUp(old, now, func(i, j int) bool { return number[old[i]] != "" && number[old[i]] == number[now[j]] })
}

// pointsTrack is what a page asks for its prizes, in points.
type pointsTrack []uint32

func (track pointsTrack) last() uint32 {
	if len(track) == 0 {
		return 0
	}
	return slices.Max(track)
}

// pointsTrackOf is a page's: the prizes of a points page, the frame of one won by
// missions, and the missions of a page that lists its points as them.
func pointsTrackOf(config activityConfig) pointsTrack {
	tables := eventPages()
	if tables == nil {
		return nil
	}
	switch {
	case isPTPage(config.Type):
		return tables.pts[config.ConfigID].Target
	case config.Type == activityTypePTOther:
		return pointsTrack{tables.frames[config.ConfigID].Target}
	case config.Type == activityTypeTasks:
		var track pointsTrack
		for _, id := range checkIDs(config.ConfigData) {
			track = append(track, taskConfigs[id].TargetNum)
		}
		return track
	}
	return nil
}

// share is points of track old as the same share of track now.
func share(points uint32, old, now pointsTrack) uint32 {
	if old.last() == 0 || now.last() == 0 {
		return points
	}
	return uint32(min(uint64(points)*uint64(now.last())/uint64(old.last()), math.MaxUint32))
}

// claimedIn are the prizes of track now that are in the place of the ones claimed of
// track old: the ones up to a claimed one, from the one before it on.
func claimedIn(claimed []uint32, old, now pointsTrack) []uint32 {
	order := slices.Sorted(slices.Values(old))
	var out []uint32
	for _, target := range now {
		at, _ := slices.BinarySearchFunc(order, target, func(from, to uint32) int {
			return int(int64(share(from, old, now)) - int64(to))
		})
		if at < len(order) && slices.Contains(claimed, order[at]) {
			out = append(out, target)
		}
	}
	return out
}

// claimedPrizes are the prizes claimed of page to for the ones claimed of page from: the
// ones in their place (claimedIn), but for what is for good, a ship, an outfit or a piece
// of gear. Of each, as many as were claimed: one neither had is still to be claimed, and
// one had isn't given again, wherever each run has it.
func claimedPrizes(claimed []uint32, from, to activityConfig) []uint32 {
	track, target := pointsTrackOf(from), pointsTrackOf(to)
	out := claimedIn(claimed, track, target)
	if !isPTPage(from.Type) || !isPTPage(to.Type) {
		return out
	}
	one, two := eventPages().pts[from.ConfigID], eventPages().pts[to.ConfigID]
	kept := func(row eventPtRow, i int) ([2]uint32, bool) {
		if i >= len(row.DropClient) || len(row.DropClient[i]) < 2 {
			return [2]uint32{}, false
		}
		drop := row.DropClient[i]
		return [2]uint32{drop[0], drop[1]}, slices.Contains([]uint32{dropTypeShip, dropTypeSkin, dropTypeEquip, dropTypeIconFrame}, drop[0])
	}
	had := map[[2]uint32]int{}
	for i, points := range one.Target {
		if prize, ok := kept(one, i); ok && slices.Contains(claimed, points) {
			had[prize]++
		}
	}
	for i, points := range two.Target {
		prize, ok := kept(two, i)
		if !ok {
			continue
		}
		out = slices.DeleteFunc(out, func(taken uint32) bool { return taken == points })
		if had[prize] > 0 {
			had[prize]--
			out = append(out, points)
		}
	}
	slices.Sort(out)
	return out
}

// moveRows takes the rows of a table for the ids of the activity that leaves, puts them
// as turn leaves them (nil: the row isn't carried) with the ones the new one has, and
// returns the rows taken.
func moveRows(ctx context.Context, queries *db.Queries, table, column string, old, now []uint32, turn func(row db.SlotRow) db.SlotRow) ([]db.SlotRow, error) {
	taken, err := queries.TakeRows(ctx, table, column, old, nil)
	if err != nil || len(taken) == 0 {
		return nil, err
	}
	var turned []db.SlotRow
	for _, row := range taken {
		copied := db.SlotRow{}
		for name, value := range row {
			copied[name] = value
		}
		if copied = turn(copied); copied != nil {
			turned = append(turned, copied)
		}
	}
	if len(turned) == 0 {
		return taken, nil
	}
	keys, err := queries.KeyColumns(ctx, table)
	if err != nil {
		return taken, err
	}
	current, err := queries.TakeRows(ctx, table, column, now, nil)
	if err != nil {
		return taken, err
	}
	return taken, queries.PutRows(ctx, table, mergeRows(turned, current, keys, progressFields[table], joinLists(table)))
}

// joinLists adds to a row the prizes claimed of the one it is joined to.
func joinLists(table string) func(row, other db.SlotRow) {
	if table != "commander_activities" {
		return nil
	}
	return func(row, other db.SlotRow) {
		if other != nil {
			setSlotIDs(other, "data1_list", append(slotIDs(other, "data1_list"), slotIDs(row, "data1_list")...))
		}
	}
}

// slotIDs and setSlotIDs are a list column of a row.
func slotIDs(row db.SlotRow, column string) []uint32 {
	var ids []uint32
	if text, ok := row[column].(string); ok {
		_ = json.Unmarshal([]byte(text), &ids)
	}
	return ids
}

func setSlotIDs(row db.SlotRow, column string, ids []uint32) {
	slices.Sort(ids)
	raw, _ := json.Marshal(slices.Compact(ids))
	row[column] = string(raw)
}

// anotherRun tells whether two activities are the same part of an event in two of its
// runs without being the same page: mergeRun moves what was done in them.
func anotherRun(from, to activityConfig) bool {
	points := isPTPage(from.Type) || from.Type == activityTypePTOther
	if from.Type == to.Type && from.Type == activityTypePTOther {
		return !slices.Equal(pointsTrackOf(from), pointsTrackOf(to))
	}
	switch {
	case points && (isPTPage(to.Type) || to.Type == activityTypeTasks || to.Type == activityTypePtRank):
		return true
	case from.Type != to.Type:
		return false
	case from.Type == activityTypeEventShop, from.Type == activityTypePtRank, from.Type == activityTypeMiniGameHub, from.Type == activityTypeColoring:
		return true
	case from.Type == activityTypeEventMaps:
		return true
	}
	return len(checkIDs(from.ConfigData)) != len(checkIDs(to.ConfigData))
}

// mergeRun is mergeActivity for the two runs of anotherRun. ranks are the rankings that
// count the points of each currency that left.
func mergeRun(ctx context.Context, queries *db.Queries, from, to activityConfig, ranks map[uint32]uint32, now time.Time) (rotationSlot, error) {
	slot := rotationSlot{Tables: map[string][]db.SlotRow{}}
	move := func(table, column string, old, ids []uint32, turn func(row db.SlotRow) db.SlotRow) error {
		taken, err := moveRows(ctx, queries, table, column, old, ids, turn)
		if len(taken) > 0 {
			slot.Tables[table] = append(slot.Tables[table], taken...)
		}
		return err
	}
	rename := func(column string, id uint32) func(db.SlotRow) db.SlotRow {
		return func(row db.SlotRow) db.SlotRow { row[column] = int64(id); return row }
	}
	one, two := []uint32{from.ID}, []uint32{to.ID}
	old, ids := checkIDs(from.ConfigData), checkIDs(to.ConfigData)
	switch {
	case isPTPage(from.Type) || from.Type == activityTypePTOther:
		return slot, mergePoints(ctx, queries, from, to, ranks, now, move)
	case from.Type == activityTypeEventShop:
		pairs := pairGoods(old, ids)
		return slot, move("commander_activity_key_values", "activity_id", one, two, func(row db.SlotRow) db.SlotRow {
			goods, same := pairs[uint32(slotInt(row["item_key"]))]
			if slotInt(row["list_key"]) != selectableBoughtList || !same {
				return nil
			}
			row["activity_id"], row["item_key"] = int64(to.ID), int64(goods)
			return row
		})
	case from.Type == activityTypeMiniGameHub:
		if from.ConfigID == to.ConfigID {
			return slot, nil
		}
		return slot, move("commander_minigame_hubs", "hub_id", []uint32{from.ConfigID}, []uint32{to.ConfigID}, rename("hub_id", to.ConfigID))
	case from.Type == activityTypeColoring:
		// config_data is {picture, prize} pairs: the pictures by place
		pictures := map[int64]int64{}
		for i := 0; i+1 < min(len(old), len(ids)); i += 2 {
			pictures[int64(old[i])] = int64(ids[i])
		}
		for _, table := range []string{"commander_coloring_cells", "commander_coloring_awards"} {
			if err := move(table, "activity_id", one, two, func(row db.SlotRow) db.SlotRow {
				picture, same := pictures[slotInt(row["group_id"])]
				if !same {
					return nil
				}
				row["activity_id"], row["group_id"] = int64(to.ID), picture
				return row
			}); err != nil {
				return slot, err
			}
		}
		return slot, nil
	case from.Type == activityTypeEventMaps:
		return slot, mergeStages(ctx, queries, pairStages(old, ids))
	}
	if err := move("commander_activities", "activity_id", one, two, rename("activity_id", to.ID)); err != nil {
		return slot, err
	}
	if len(old) == 0 || !rotationTaskTypes[from.Type] {
		return slot, nil
	}
	pairs := pairMissions(old, ids)
	return slot, move("commander_tasks", "task_id", old, ids, func(row db.SlotRow) db.SlotRow {
		mission, same := pairs[uint32(slotInt(row["task_id"]))]
		if !same {
			return nil
		}
		row["task_id"] = int64(mission)
		return row
	})
}

// mergePoints moves the points of a page and the prizes claimed there.
func mergePoints(ctx context.Context, queries *db.Queries, from, to activityConfig, ranks map[uint32]uint32, now time.Time, move func(table, column string, old, ids []uint32, turn func(db.SlotRow) db.SlotRow) error) error {
	track, target := pointsTrackOf(from), pointsTrackOf(to)
	var missions, totals []db.SlotRow
	err := move("commander_activities", "activity_id", []uint32{from.ID}, []uint32{to.ID}, func(row db.SlotRow) db.SlotRow {
		points := uint32(slotInt(row["data1"]))
		claimed := slotIDs(row, "data1_list")
		if from.Type == activityTypePTOther {
			claimed = nil
			if slotInt(row["data2"]) != 0 { // the frame claimed
				claimed, points = track, track.last()
			}
		}
		row["activity_id"], row["data1"], row["data2"], row["data3"], row["data4"] = int64(to.ID), int64(share(points, track, target)), int64(0), int64(0), int64(0)
		setSlotIDs(row, "data1_list", claimedPrizes(claimed, from, to))
		if to.Type == activityTypePtRank {
			row["data1"] = int64(points)
			setSlotIDs(row, "data1_list", nil)
			return row
		}
		if to.Type != activityTypeTasks {
			return row
		}
		// the page lists its points as missions: their progress is the ranking's total
		taken := claimedIn(claimed, track, target)
		for _, id := range checkIDs(to.ConfigData) {
			if need := taskConfigs[id].TargetNum; slices.Contains(taken, need) {
				missions = append(missions, db.SlotRow{"commander_id": row["commander_id"], "task_id": int64(id), "progress": int64(need), "accept_time": now.Unix(), "submit_time": now.Unix()})
			}
		}
		if rank := ranks[eventPages().pts[from.ConfigID].Pt]; rank != 0 {
			total := db.SlotRow{}
			for name, value := range row {
				total[name] = value
			}
			total["activity_id"] = int64(rank)
			setSlotIDs(total, "data1_list", nil)
			totals = append(totals, total)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := joinRows(ctx, queries, "commander_tasks", "task_id", missions); err != nil {
		return err
	}
	return joinRows(ctx, queries, "commander_activities", "activity_id", totals)
}

// mergeStages gives the stages of a run what was done in the ones with their number: how
// far each is cleared and how many times. The old ones keep theirs, which the War
// Archives may show.
func mergeStages(ctx context.Context, queries *db.Queries, pairs map[uint32]uint32) error {
	var old []uint32
	for from, to := range pairs {
		if from != to {
			old = append(old, from)
		}
	}
	slices.Sort(old)
	rows, err := queries.TakeRows(ctx, "chapter_progress", "chapter_id", old, nil)
	if err != nil || len(rows) == 0 {
		return err
	}
	if err := queries.PutRows(ctx, "chapter_progress", rows); err != nil {
		return err
	}
	var turned []db.SlotRow
	for _, row := range rows {
		copied := db.SlotRow{}
		for name, value := range row {
			copied[name] = value
		}
		copied["chapter_id"], copied["today_defeat_count"] = int64(pairs[uint32(slotInt(row["chapter_id"]))]), int64(0)
		turned = append(turned, copied)
	}
	return joinRows(ctx, queries, "chapter_progress", "chapter_id", turned)
}

// joinRows puts rows in a table with the ones it has of the same ids: the greater of each.
func joinRows(ctx context.Context, queries *db.Queries, table, column string, rows []db.SlotRow) error {
	if len(rows) == 0 {
		return nil
	}
	var ids []uint32
	for _, row := range rows {
		ids = append(ids, uint32(slotInt(row[column])))
	}
	slices.Sort(ids)
	keys, err := queries.KeyColumns(ctx, table)
	if err != nil {
		return err
	}
	current, err := queries.TakeRows(ctx, table, column, slices.Compact(ids), nil)
	if err != nil {
		return err
	}
	return queries.PutRows(ctx, table, mergeRows(rows, current, keys, progressFields[table], joinLists(table)))
}

// runCurrencies are the currencies of the runs that left, each with the one of the run
// that stands in for it: the shops have the same prices, so one is worth one.
func runCurrencies(config gamedata.RotationConfig) map[uint32]uint32 {
	out := map[uint32]uint32{}
	currency := func(config activityConfig) uint32 {
		switch {
		case config.Type == activityTypePtRank:
			return config.ConfigID
		case isPTPage(config.Type) && eventPages() != nil:
			if row := eventPages().pts[config.ConfigID]; !ptIsItem(row) {
				return row.Pt
			}
		}
		return 0
	}
	for _, rotation := range config.Rotations {
		for from, to := range replacedPages(rotation) {
			old, now := currency(activityConfigs[from]), currency(activityConfigs[to])
			if old >= 100 && now >= 100 && old != now {
				out[old] = now
			}
		}
	}
	return out
}
