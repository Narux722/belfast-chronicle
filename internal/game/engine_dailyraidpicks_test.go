package game

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// dailyClears is what n clears of a stage with score give, by drop.
func dailyClears(t *testing.T, stage, score uint32, n int) []map[dropRef]uint32 {
	t.Helper()
	if dailyStages[stage] == nil {
		t.Fatalf("no daily stage %d", stage)
	}
	clears := make([]map[dropRef]uint32, n)
	for i := range clears {
		clears[i] = map[dropRef]uint32{}
		for _, drop := range dailyStages[stage].roll(score) {
			clears[i][dropRef{drop.GetType(), drop.GetId()}] += drop.GetNumber()
		}
	}
	return clears
}

// countOf is how many of the items a clear gave.
func countOf(clear map[dropRef]uint32, items ...uint32) uint32 {
	total := uint32(0)
	for _, item := range items {
		total += clear[dropRef{dropTypeItem, item}]
	}
	return total
}

// TestEngine_DailyRaids_GiveWhatTheyShow: every entry of a raid's card gives
// something, and none is an amount only the client's words name (the server
// left nine out: the parts of Supply Line Disruption and every Augment Module
// Stone).
func TestEngine_DailyRaids_GiveWhatTheyShow(t *testing.T) {
	official(t)
	expeditions, err := gamedata.Table[expeditionAwardsConfig]("expedition_data_template")
	if err != nil {
		t.Fatal(err)
	}
	for id := range dailyStages {
		display := expeditions[id].AwardDisplay
		if len(display) == 0 {
			t.Errorf("stage %d shows nothing", id)
		}
		for _, entry := range display {
			var item uint32
			if len(entry) < 3 || json.Unmarshal(entry[1], &item) != nil {
				t.Fatalf("stage %d: %s", id, entry)
			}
			var pieces []dropRef // what the entry may come as
			switch {
			case item == itemCoinsDisplay:
				pieces = []dropRef{{dropTypeResource, ResourceGold}}
			case itemExists(item): // a box of the bag is given closed
				pieces = []dropRef{{dropTypeItem, item}}
			case len(dropPools[item]) > 0:
				pieces = dropPools[item]
			case len(dropPacks[item].Groups) > 0:
				for _, group := range dropPacks[item].Groups {
					for _, content := range group.Pool {
						pieces = append(pieces, dropRef{content[0], content[1]})
					}
				}
			default:
				pieces = []dropRef{{dropTypeItem, item}}
			}
			came := slices.ContainsFunc(dailyClears(t, id, scoreS, 400), func(clear map[dropRef]uint32) bool {
				return slices.ContainsFunc(pieces, func(piece dropRef) bool { return clear[piece] > 0 })
			})
			if !came {
				t.Errorf("stage %d shows %d (%s) and 400 clears gave none", id, item, entry[2])
			}
		}
	}
}

// TestEngine_DailyRaids_Amounts: the numbers of the wikis, by stage and rank
// (server/daily_awards.json has each one's source).
func TestEngine_DailyRaids_Amounts(t *testing.T) {
	official(t)
	parts := []uint32{17001, 17002, 17003, 17004, 17021, 17022, 17023, 17024}
	partsT4 := []uint32{17004, 17024}
	designs := []uint32{11034, 11035, 11036, 11037, 10091, 10092, 10093, 10094, 10095, 10096, 10097, 10098, 10099, 10100, 10121, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55}
	books := []uint32{16001, 16002, 16003, 16011, 16012, 16013, 16021, 16022, 16023}
	var boxes, materials []uint32
	for id := uint32(30012); id <= 30044; id++ {
		if tier := id % 10; tier >= 2 && tier <= 4 {
			boxes = append(boxes, id)
		}
	}
	for _, container := range []uint32{150000, 150001, 150002} {
		for _, ref := range dropPools[container] {
			materials = append(materials, ref.id)
		}
	}
	cases := []struct {
		stage, score uint32
		name         string
		items        []uint32
		min, max     uint32
	}{
		{1000, scoreS, "parts", parts, 8, 8}, {1000, scoreS, "designs", designs, 4, 4},
		{1001, scoreS, "parts", parts, 11, 11}, {1001, scoreS, "designs", designs, 5, 5},
		{1002, scoreS, "parts", parts, 14, 14}, {1002, scoreS, "designs", designs, 6, 6},
		{1003, scoreS, "parts", parts, 17, 17}, {1003, scoreS, "designs", designs, 6, 6},
		{1003, scoreA, "parts", parts, 15, 15}, {1003, scoreA, "designs", designs, 5, 5},
		{1004, scoreS, "parts", parts, 20, 20}, {1004, scoreS, "designs", designs, 6, 6},
		{1004, scoreA, "parts", parts, 18, 18}, {1004, scoreA, "designs", designs, 5, 5},
		{1005, scoreS, "parts", parts, 14, 14}, {1005, scoreS, "T4 parts", partsT4, 1, 2}, {1005, scoreS, "designs", designs, 7, 7},
		{1005, scoreS, "T1 parts", []uint32{17001, 17021}, 0, 0},
		{1005, scoreA, "parts", parts, 12, 12},
		{3002, scoreS, "books", books, 4, 4},
		{4002, scoreS, "boxes", boxes, 3, 3},
		{4005, scoreS, "boxes", boxes, 2, 2}, {4005, scoreS, "materials", materials, 4, 4},
		{7000, scoreS, "T1 stones", []uint32{15015}, 25, 25}, {7000, scoreS, "T2 stones", []uint32{15016}, 2, 3}, {7000, scoreS, "T3 stones", []uint32{15017}, 0, 1},
		{7000, scoreS, "cores", []uint32{15014}, 1, 1}, {7000, scoreS, "T1 conversion", []uint32{15020}, 1, 1}, {7000, scoreS, "T2 conversion", []uint32{15021}, 0, 1},
		{7001, scoreS, "T1 stones", []uint32{15015}, 50, 50}, {7001, scoreS, "T2 stones", []uint32{15016}, 5, 5}, {7001, scoreS, "T3 stones", []uint32{15017}, 1, 1},
		{7001, scoreS, "cores", []uint32{15014}, 2, 2}, {7001, scoreS, "T1 conversion", []uint32{15020}, 2, 2}, {7001, scoreS, "T2 conversion", []uint32{15021}, 1, 1},
		{7010, scoreS, "T2 stones", []uint32{15016}, 6, 6}, {7010, scoreS, "cores", []uint32{15014}, 1, 1},
		{7011, scoreS, "T2 stones", []uint32{15016}, 12, 12}, {7011, scoreS, "T1 conversion", []uint32{15020}, 1, 1},
		// as before
		{2010, scoreS, "T4 plates", []uint32{17004, 17014, 17024, 17034, 17044}, 1, 1},
		{6000, scoreS, "chips", []uint32{15008}, 50, 50}, {6003, scoreA, "chips", []uint32{15008}, 68, 68},
	}
	for _, tc := range cases {
		low, high := ^uint32(0), uint32(0)
		for _, clear := range dailyClears(t, tc.stage, tc.score, 300) {
			got := countOf(clear, tc.items...)
			low, high = min(low, got), max(high, got)
		}
		if low != tc.min || high != tc.max {
			t.Errorf("stage %d, score %d, %s: %d to %d a clear, expected %d to %d", tc.stage, tc.score, tc.name, low, high, tc.min, tc.max)
		}
	}
}

// TestEngine_DailyRaids_Odds: a design is of the rarity its card says at that
// chance, and an augment module comes (nothing kept them), Elite the least.
func TestEngine_DailyRaids_Odds(t *testing.T) {
	official(t)
	const n = 4000
	share := func(stage uint32, wanted func(dropRef) bool) float64 {
		total := uint32(0)
		for _, clear := range dailyClears(t, stage, scoreS, n) {
			for piece, count := range clear {
				if wanted(piece) {
					total += count
				}
			}
		}
		return float64(total) / n
	}
	designs := func(ids ...uint32) func(dropRef) bool {
		return func(piece dropRef) bool { return piece.kind == dropTypeItem && slices.Contains(ids, piece.id) }
	}
	superRare := designs(11034, 11035, 11036, 11037)
	modules := func(rarity uint32) func(dropRef) bool {
		return func(piece dropRef) bool {
			return piece.kind == dropTypeSpWeapon && spweapons[piece.id].Rarity == rarity
		}
	}
	for _, tc := range []struct {
		name  string
		stage uint32
		of    func(dropRef) bool
		want  float64 // a clear
	}{
		{"Super Rare designs, level 65", 1003, superRare, 0.6},
		{"Super Rare designs, level 75", 1004, superRare, 2.1},
		{"Super Rare designs, level 95", 1005, superRare, 2.8},
		{"T3 parts, level 95", 1005, designs(17003, 17023), 7.5},
		{"T2 parts, level 95", 1005, designs(17002, 17022), 5},
		{"Rare modules, level 35", 7000, modules(2), 0.315},
		{"Elite modules, level 35", 7000, modules(3), 0.035},
		{"Rare modules, level 75", 7001, modules(2), 0.63},
		{"Elite modules, level 75", 7001, modules(3), 0.07},
	} {
		if got := share(tc.stage, tc.of); got < tc.want*0.7-0.01 || got > tc.want*1.3+0.01 {
			t.Errorf("%s: %.3f a clear, expected about %.3f", tc.name, got, tc.want)
		}
	}
}
