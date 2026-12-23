package game

// What the Daily Raids give past the amounts of their award_display.
//
// The client shows a clear's prizes on the raid's card: an amount, a range,
// "N%chance" or a word ("Few", "Some", "Normal"). The first two are the prize;
// the others say less than what comes, and the wikis have the rest
// (server/daily_awards.json, each stage with its sources):
//   - an item that is several: "Random Augment Module Stone, Few" is T1 x25,
//     T2 x2~3 and T3 x0~1 (gives);
//   - a number of units each drawn on its own: "Mystery Design, 30%chance" is
//     5 designs of submarine gear, each one Elite at 30 % and Rare at 70 %
//     (picks). A Mystery Design lists the designs of both rarities, so a tier
//     may name the rarity it draws;
//   - units that are counted with another prize of the clear: 4 Development
//     Materials Containers, 1 or 2 of them T3 (within).
// The chances of a stage that adds nothing here are its tiers when they come
// to 100 % (tier_count units, one without), and each its own otherwise.

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// dailyPick is a number of units of a clear, each drawn among its tiers (what
// they leave to 100 % draws nothing).
type dailyPick struct {
	count      uint32
	rankCounts map[uint32]uint32 // by battle score, count for the others
	within     uint32            // the award of the stage whose units are some of count
	tiers      []dailyTier
}

// dailyTier is an award_display placeholder and its chance, in percent: one
// the designs of rarity it holds, or what it holds without one
// (resolveContent).
type dailyTier struct {
	kind, id uint32
	chance   float64
	rarity   uint32
}

// dailyGives are the gives and picks of a stage of daily_awards.json: what
// each entry of its award_display stands for, as other entries in the same
// form, and its picks, whose tiers are [item, percent] or [item, percent,
// rarity].
type dailyGives struct {
	Gives map[uint32][][]json.RawMessage `json:"gives"`
	Picks []struct {
		Count      uint32            `json:"count"`
		RankCounts map[string]uint32 `json:"rank_counts"`
		Within     uint32            `json:"within"`
		Tiers      [][]float64       `json:"tiers"`
	} `json:"picks"`
}

// dailyShown is what a stage shows without an amount: its chances and the
// items with only a word.
type dailyShown struct {
	tiers []dailyTier
	words []uint32
}

// dailyItemRarity is item_data_statistics' rarity, by item.
var dailyItemRarity map[uint32]uint32

// pool is what a tier with a rarity draws from. It is worked out as it is
// drawn: the tables it goes through load at the same time as the raids'.
func (tier dailyTier) pool() []dropRef {
	return slices.DeleteFunc(slices.Clone(dropPools[tier.id]), func(ref dropRef) bool {
		if ref.kind == dropTypeSpWeapon {
			return spweapons[ref.id].Rarity != tier.rarity
		}
		return dailyItemRarity[ref.id] != tier.rarity
	})
}

// add takes an award_display entry without an amount.
func (shown *dailyShown) add(entry []json.RawMessage) {
	var kind, id uint32
	var text string
	if len(entry) < 3 || json.Unmarshal(entry[0], &kind) != nil || json.Unmarshal(entry[1], &id) != nil {
		return
	}
	_ = json.Unmarshal(entry[2], &text)
	if percent, ok := strings.CutSuffix(text, "%chance"); ok {
		if chance, err := strconv.ParseUint(percent, 10, 32); err == nil && chance > 0 {
			shown.tiers = append(shown.tiers, dailyTier{kind: kind, id: id, chance: float64(chance)})
			return
		}
	}
	shown.words = append(shown.words, id)
}

// chances is what the chances still to settle add up to.
func (shown *dailyShown) chances() float64 {
	total := 0.0
	for _, tier := range shown.tiers {
		total += tier.chance
	}
	return total
}

// take is whether the stage shows id, which is then settled.
func (stage *dailyStage) take(id uint32, shown *dailyShown) bool {
	before := len(stage.awards) + len(shown.tiers) + len(shown.words)
	stage.awards = slices.DeleteFunc(stage.awards, func(award dailyAward) bool { return award.id == id })
	shown.tiers = slices.DeleteFunc(shown.tiers, func(tier dailyTier) bool { return tier.id == id })
	shown.words = slices.DeleteFunc(shown.words, func(word uint32) bool { return word == id })
	return len(stage.awards)+len(shown.tiers)+len(shown.words) < before
}

// settleGives puts the gives and picks of daily_awards.json in place of the
// entries they stand for. What the stage doesn't show is logged and left out.
func (stage *dailyStage) settleGives(file dailyGives, shown *dailyShown) error {
	leftOut := func(id uint32) {
		logger.WithFields("DailyLevel", logger.FieldValue("stage", stage.id), logger.FieldValue("item", id)).Warn("daily_awards.json: the stage doesn't show it")
	}
	for _, id := range slices.Sorted(maps.Keys(file.Gives)) {
		if !stage.take(id, shown) {
			leftOut(id)
			continue
		}
		for _, entry := range file.Gives[id] {
			award, ok := parseDailyAward(entry)
			if !ok {
				return fmt.Errorf("gives %d: %s isn't an amount", id, entry)
			}
			stage.awards = append(stage.awards, award)
		}
	}
	for _, row := range file.Picks {
		pick := dailyPick{count: row.Count, within: row.Within}
		known := slices.ContainsFunc(stage.awards, func(award dailyAward) bool { return row.Within != 0 && award.id == row.Within })
		total := 0.0
		for _, entry := range row.Tiers {
			if len(entry) < 2 {
				return fmt.Errorf("a tier is [item, percent] or [item, percent, rarity], not %v", entry)
			}
			tier := dailyTier{kind: dropTypeItem, id: uint32(entry[0]), chance: entry[1]}
			total += tier.chance
			if len(entry) > 2 {
				tier.rarity = uint32(entry[2])
			}
			pick.tiers = append(pick.tiers, tier)
			known = stage.take(tier.id, shown) || known
		}
		if total > 100 {
			return fmt.Errorf("the tiers of a pick add up to %v %%", total)
		}
		for letter, count := range row.RankCounts {
			score, ok := scoreLetters[letter]
			if !ok || score <= scoreC {
				return fmt.Errorf("a pick's rank %q", letter)
			}
			if pick.rankCounts == nil {
				pick.rankCounts = map[uint32]uint32{}
			}
			pick.rankCounts[score] = count
		}
		if !known {
			leftOut(row.Within)
			continue
		}
		stage.picks = append(stage.picks, pick)
	}
	return nil
}

// settleDailyPicks makes the picks of the chances daily_awards.json leaves as
// the client shows them, and warns of the entries nobody gives an amount to.
func settleDailyPicks(shown map[uint32]*dailyShown, tierCounts map[uint32]uint32) {
	words := 0
	for id, left := range shown {
		stage := dailyStages[id]
		words += len(left.words)
		if left.chances() == 100 {
			stage.picks = append(stage.picks, dailyPick{count: max(tierCounts[id], 1), tiers: left.tiers})
			continue
		}
		for _, tier := range left.tiers {
			stage.picks = append(stage.picks, dailyPick{count: 1, tiers: []dailyTier{tier}})
		}
	}
	if words > 0 {
		logger.WithFields("DailyLevel", logger.FieldValue("entries", words)).Warn("daily stage awards without an amount are not given")
	}
}

// draw adds the units of a clear with score to drops; given are the counts of
// the clear's awards, by item.
func (pick dailyPick) draw(drops []*protobuf.DROPINFO, score uint32, given map[uint32]uint32) []*protobuf.DROPINFO {
	count := pick.count
	if ranked, ok := pick.rankCounts[score]; ok {
		count = ranked
	}
	count -= min(count, given[pick.within])
	for range count {
		at := rand.Float64() * 100
		for _, tier := range pick.tiers {
			if at >= tier.chance {
				at -= tier.chance
				continue
			}
			if tier.rarity > 0 {
				if pool := tier.pool(); len(pool) > 0 {
					ref := pool[rand.IntN(len(pool))]
					drops = mergeDrop(drops, ref.kind, ref.id, 1)
				}
			} else {
				drops = resolveContent(drops, tier.kind, tier.id, 1)
			}
			break
		}
	}
	return drops
}
