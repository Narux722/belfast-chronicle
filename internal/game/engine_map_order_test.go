package game

// What reaches the client doesn't follow a map's order: the same data gives
// the same lists and the same choices every time (a map's order changes
// from one range to the next).

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// mapOrderRuns is how many times a test asks the same thing: a map's order
// would give another answer in some of them.
const mapOrderRuns = 40

// TestEngine_MapOrder_SkinDuplicatePrice: a skin the skin shop sells again
// at another price (the time-limited shop's coupon row) is worth its first
// goods' price by id, every time.
func TestEngine_MapOrder_SkinDuplicatePrice(t *testing.T) {
	bySkin := map[uint32][]uint32{}
	for id, goods := range shopTemplate {
		if (goods.Genre == genreSkinShop || goods.Genre == genreSkinShopTimeLimit) && goods.ResourceNum > 0 {
			bySkin[goods.target] = append(bySkin[goods.target], id)
		}
	}
	var skin uint32
	for _, s := range slices.Sorted(maps.Keys(bySkin)) {
		ids := bySkin[s]
		if slices.ContainsFunc(ids, func(id uint32) bool { return shopTemplate[id].ResourceNum != shopTemplate[ids[0]].ResourceNum }) {
			skin = s
			break
		}
	}
	if skin == 0 {
		t.Skip("no skin with two skin shop prices")
	}
	want := uint32(shopTemplate[slices.Min(bySkin[skin])].ResourceNum)
	for range mapOrderRuns {
		if got := skinShopPrice(skin); got != want {
			t.Fatalf("skin %d: %d gems, want %d (goods %v)", skin, got, want, bySkin[skin])
		}
	}
}

// TestEngine_MapOrder_MeowfficerCandidates: a cat box draws a meowfficer by
// its index in its pool's list, so the list is in id order.
func TestEngine_MapOrder_MeowfficerCandidates(t *testing.T) {
	if len(meowfficerCandidates) == 0 {
		t.Fatal("no meowfficer pools")
	}
	for pool, ids := range meowfficerCandidates {
		if !slices.IsSorted(ids) {
			t.Errorf("pool %d: %v", pool, ids)
		}
	}
}

// TestEngine_MapOrder_TaskLists: after a claim, the task lists of the task
// are updated in id order.
func TestEngine_MapOrder_TaskLists(t *testing.T) {
	for task, ids := range taskListsOf() {
		if !slices.IsSorted(ids) {
			t.Errorf("task %d: %v", task, ids)
		}
	}
}

// TestEngine_MapOrder_CommissionMerits: with several Commission Merits
// activities running, a commission's merits come in activity order.
func TestEngine_MapOrder_CommissionMerits(t *testing.T) {
	official(t)
	shops := commissionMeritShops()
	ids := slices.Sorted(maps.Keys(shops))
	if len(ids) < 2 {
		t.Skip("fewer than two Commission Merits activities")
	}
	var want [][2]uint32
	for _, id := range ids {
		openTestActivity(t, id, activityTypeCommissionMerits)
		want = append(want, shops[id])
	}
	for range mapOrderRuns {
		drops := commissionMerits(3600, time.Now())
		got := make([][2]uint32, 0, len(drops))
		for _, drop := range drops {
			got = append(got, [2]uint32{drop.GetType(), drop.GetId()})
		}
		if !slices.Equal(got, want) {
			t.Fatalf("merits %v, want %v", got, want)
		}
	}
}

// TestEngine_MapOrder_GuildTechnologies: GUILD_EXPANSION_INFO lists the
// guild's technologies in group order.
func TestEngine_MapOrder_GuildTechnologies(t *testing.T) {
	groups := slices.Sorted(maps.Keys(guildTechGroupStart))
	if len(groups) < 3 {
		t.Skip("fewer than three guild technology groups")
	}
	groups = groups[:min(len(groups), 8)]
	game := newGame(t)
	ctx := context.Background()
	var guildID uint32
	err := game.DB.InTx(ctx, func(q *db.Queries) error {
		var err error
		if guildID, err = q.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: uint32(time.Now().Unix())}); err != nil {
			return err
		}
		for _, group := range slices.Backward(groups) {
			if err := q.StartGuildTechnology(ctx, db.StartGuildTechnologyParams{GuildID: guildID, GroupID: group, TechID: guildTechGroupStart[group]}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var want []uint32
	for _, group := range groups {
		want = append(want, guildTechGroupStart[group])
	}
	for range mapOrderRuns {
		expansion := &protobuf.GUILD_EXPANSION_INFO{}
		if err := game.fillGuildTechnologies(ctx, game.DB.Queries, db.Guild{ID: guildID}, expansion); err != nil {
			t.Fatal(err)
		}
		var got []uint32
		for _, tech := range expansion.Technologys {
			got = append(got, tech.GetId())
		}
		if !slices.Equal(got, want) {
			t.Fatalf("technologies %v, want %v", got, want)
		}
	}
}

// TestEngine_MapOrder_IslandStartAbilities: an island opens with the main
// screen buttons' abilities first, in button id order (the ability list is
// sent as it is built), but for the ones a technology gives.
func TestEngine_MapOrder_IslandStartAbilities(t *testing.T) {
	var buttons map[uint32]struct {
		Ability uint32 `json:"ability_id"`
	}
	if err := gamedata.Load("island_main_btns", &buttons)(); err != nil {
		t.Skip(err)
	}
	var want []uint32
	given := map[uint32]bool{}
	for _, awards := range productionTechAwards {
		for _, award := range awards {
			given[award[1]] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(buttons)) {
		ability := buttons[id].Ability
		if _, ok := islandAbilities[ability]; ok && !slices.Contains(want, ability) && !given[ability] {
			want = append(want, ability)
		}
	}
	if len(want) < 2 {
		t.Skip("fewer than two button abilities")
	}
	if len(islandStart.abilities) < len(want) || !slices.Equal(islandStart.abilities[:len(want)], want) {
		t.Fatalf("starting abilities %v, want them to begin with %v", islandStart.abilities, want)
	}
}

// TestEngine_MapOrder_EducateStatuses: two statuses on one gain, one that
// takes it to 0 and one that adds to it, apply in id order: the answer
// doesn't change from one call to the next.
func TestEngine_MapOrder_EducateStatuses(t *testing.T) {
	type flat struct {
		buff  uint32
		value int64
	}
	byGain := map[[2]int64][]flat{}
	for _, buff := range sortedKeys(educateBuffs) {
		for _, effect := range educateBuffs[buff].Effect {
			if effect[2] == 2 && effect[3] != 0 {
				key := [2]int64{effect[0], effect[1]}
				byGain[key] = append(byGain[key], flat{buff, effect[3]})
			}
		}
	}
	// inOrder is gain's sum for a positive value: each status added, none
	// once the value is 0
	inOrder := func(value int64, statuses []flat) int64 {
		for _, s := range statuses {
			if value > 0 {
				value = max(value+s.value, 0)
			}
		}
		return value
	}
	for _, key := range slices.SortedFunc(maps.Keys(byGain), func(a, b [2]int64) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) }) {
		if key[0] == childDropRes && key[1] == educateResMood {
			continue
		}
		list := byGain[key]
		for _, minus := range list {
			for _, plus := range list {
				if minus.value >= 0 || plus.value <= 0 || minus.buff == plus.buff {
					continue
				}
				pair := []flat{minus, plus}
				slices.SortFunc(pair, func(a, b flat) int { return cmp.Compare(a.buff, b.buff) })
				reversed := []flat{pair[1], pair[0]}
				if inOrder(1, pair) == inOrder(1, reversed) {
					continue
				}
				state := &educateState{Buffs: map[uint32]tbTime{minus.buff: {}, plus.buff: {}}}
				want := inOrder(1, pair)
				for range mapOrderRuns {
					if got := state.gain(uint32(key[0]), uint32(key[1]), 1, 0); got != want {
						t.Fatalf("gain %v with statuses %d and %d: %d, want %d", key, pair[0].buff, pair[1].buff, got, want)
					}
				}
				return
			}
		}
	}
	t.Skip("no two statuses whose order changes a gain")
}

// TestEngine_MapOrder_PuzzleClueFallback: a clue box two puzzle runs share
// gives, with neither open, the clue of the first run by id.
func TestEngine_MapOrder_PuzzleClueFallback(t *testing.T) {
	official(t)
	rows := puzzleClueRows()
	byBox := map[uint32][]uint32{} // box -> activities
	for _, activity := range slices.Sorted(maps.Keys(rows)) {
		for _, clue := range rows[activity].Clues {
			byBox[clue.Box] = append(byBox[clue.Box], activity)
		}
	}
	now := time.Now()
	for _, box := range slices.Sorted(maps.Keys(byBox)) {
		activities := byBox[box]
		if len(activities) < 2 || slices.ContainsFunc(activities, func(id uint32) bool { _, open := openActivity(id, now); return open }) {
			continue
		}
		var want uint32
		for _, clue := range rows[activities[0]].Clues {
			if clue.Box == box {
				want = clue.Piece
				break
			}
		}
		for range mapOrderRuns {
			drops := puzzleClueDrops(box)
			if len(drops) != 1 || drops[0].GetId() != want {
				t.Fatalf("box %d (runs %v): %v, want the clue %d", box, activities, drops, want)
			}
		}
		return
	}
	t.Skip("no clue box two closed runs share")
}
