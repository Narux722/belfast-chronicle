package game

// Random skin boxes (local, 2026-11-30):
// the lucky bags and boxes of the shop carry a "Random Skin"
// (item_virtual_data_statistics type 98, e.g. 69926 Swimsuit Lucky Bag 2023,
// 86200 Resplendent Night), whose pool is its combination_display, [[skin id,
// weight]...] (the client lists it with its odds: Item.StaticCombinationDisplay);
// the older ones have it in their text only (listedSkins).
// Nothing opened them: free_packs skipped them ("can't be stored").
//
// Now a mail can carry one (mailStorable) and claiming it (claimMails) opens
// it: a skin of its pool drawn by weight, and a skin the commander has turns
// into gems as the official does for a duplicate ("will be converted into a
// corresponding sum of Gems"): the skin's skin shop price,
// randomSkinDuplicateGems when it has none. The local layer can draw among
// the skins the commander lacks first (easy mode).

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// randomSkinDuplicateGems are the gems for a duplicate skin with no skin shop
// price
const randomSkinDuplicateGems = 1000

type randomSkinOption struct{ skin, weight uint32 }

// randomSkinBoxes are the virtual items whose combination_display is a skin
// pool, by id.
var randomSkinBoxes = sync.OnceValue(func() map[uint32][]randomSkinOption {
	rows, err := gamedata.Table[struct {
		Type               uint32          `json:"type"`
		Display            string          `json:"display"`
		CombinationDisplay json.RawMessage `json:"combination_display"`
	}]("item_virtual_data_statistics")
	boxes := map[uint32][]randomSkinOption{}
	if err != nil {
		return boxes
	}
	for id, row := range rows {
		var pool [][]uint32
		if json.Unmarshal(row.CombinationDisplay, &pool) != nil || len(pool) == 0 {
			if options := listedSkins(row.Display); row.Type == itemTypeRandomSkin && len(options) > 1 {
				boxes[id] = options
			}
			continue
		}
		var options []randomSkinOption
		for _, entry := range pool {
			if len(entry) >= 2 && entry[1] > 0 {
				if _, ok := shipSkins[entry[0]]; ok {
					options = append(options, randomSkinOption{entry[0], entry[1]})
				}
			}
		}
		if len(options) > 0 {
			boxes[id] = options
		}
	}
	return boxes
})

// itemTypeRandomSkin is the type of the items that stand for a random prize.
const itemTypeRandomSkin = 98

var (
	colorTag = regexp.MustCompile(`</?color[^>]*>`)
	skinRate = regexp.MustCompile(`([\d.]+)\s*%`)
	// what follows a skin's name: "(L2D)", "Live2D", "(L2D+)"
	skinMark = regexp.MustCompile(`(?i)[(（]?\s*(?:l2d|live\s?2d)\+?\s*[)）]?`)
	// "you will receive Gems x680 instead", "you will instead receive 680 Gems"
	allOwnedGems = regexp.MustCompile(`(?i)(?:already own all|have owned all)[^.\n]*?(?:gems x\s?(\d+)|(\d+) gems)`)
)

// skinNames are the skins by their name, letters and digits only.
var skinNames = sync.OnceValue(func() map[string]uint32 {
	rows, err := gamedata.Table[struct {
		Name string `json:"name"`
	}]("ship_skin_template")
	names := map[string]uint32{}
	if err != nil {
		return names
	}
	for _, id := range slices.Backward(slices.Sorted(maps.Keys(rows))) { // the lowest id of a repeated name
		names[plainName(rows[id].Name)] = id
	}
	return names
})

// plainName is a name as the texts and the tables both have it: its letters and
// digits, whatever its case.
func plainName(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

// listedSkins reads a random skin box's pool off its text, a skin a line with
// its odds when they differ: "(13.0%) Kashino - Maid for Mayhem (Live2D);". A
// name no skin has now (a few were renamed) is left out, and its odds go to the
// others.
func listedSkins(text string) []randomSkinOption {
	var options []randomSkinOption
	for line := range strings.FieldsFuncSeq(colorTag.ReplaceAllString(text, ""), func(r rune) bool { return r == '\n' || r == ';' || r == '；' }) {
		weight := uint32(1)
		if rate := skinRate.FindStringSubmatch(line); rate != nil {
			odds, _ := strconv.ParseFloat(rate[1], 64)
			weight = uint32(odds*100 + 0.5)
		}
		line = skinMark.ReplaceAllString(skinRate.ReplaceAllString(line, ""), "")
		for at, r := range line { // the ship's name may have a dash too
			if r != '-' && r != '–' {
				continue
			}
			if skin, ok := skinNames()[plainName(line[at:])]; ok && weight > 0 {
				options = append(options, randomSkinOption{skin, weight})
				break
			}
		}
	}
	return options
}

// randomSkinAllOwned are the boxes that draw only among the skins the commander
// lacks, and the gems they give when none is left, by id.
var randomSkinAllOwned = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		Display string `json:"display"`
	}]("item_virtual_data_statistics")
	gems := map[uint32]uint32{}
	if err != nil {
		return gems
	}
	for id := range randomSkinBoxes() {
		if found := allOwnedGems.FindStringSubmatch(rows[id].Display); found != nil {
			n, _ := strconv.ParseUint(found[1]+found[2], 10, 32)
			gems[id] = uint32(n)
		}
	}
	return gems
})

// isRandomSkinBox is whether a drop is a random skin box.
func isRandomSkinBox(kind, id uint32) bool {
	if kind != dropTypeItem && kind != dropTypeVItem {
		return false
	}
	return len(randomSkinBoxes()[id]) > 0
}

// skinShopPrice is a skin's gem price in the skin shop, 0 for none: its
// first goods by id (a skin sold again for a coupon has a later row, the
// time-limited skin shop's, at another price).
func skinShopPrice(skin uint32) uint32 {
	for _, id := range slices.Sorted(maps.Keys(shopTemplate)) {
		goods := shopTemplate[id]
		if (goods.Genre == genreSkinShop || goods.Genre == genreSkinShopTimeLimit) && goods.target == skin && goods.ResourceNum > 0 {
			return uint32(goods.ResourceNum)
		}
	}
	return 0
}

// openRandomSkins replaces the random skin boxes of drops by what they open
// into (one draw per box): a skin the commander lacks, or the gems of a
// duplicate.
func (tx *Tx) openRandomSkins(drops []*protobuf.DROPINFO) ([]*protobuf.DROPINFO, error) {
	var owned map[uint32]bool
	var out []*protobuf.DROPINFO
	for _, drop := range drops {
		if !isRandomSkinBox(drop.GetType(), drop.GetId()) {
			out = append(out, drop)
			continue
		}
		if owned == nil {
			rows, err := tx.ListSkins(tx.ctx, db.ListSkinsParams{CommanderID: tx.commanderID, Now: time.Now().Unix()})
			if err != nil {
				return nil, err
			}
			owned = map[uint32]bool{}
			for _, row := range rows {
				if row.EndTime == 0 {
					owned[row.SkinID] = true
				}
			}
		}
		for range drop.GetNumber() {
			pool := randomSkinPoolExt(randomSkinBoxes()[drop.GetId()], owned) // motor: an extension point (motor_ext.go)
			if gems, ok := randomSkinAllOwned()[drop.GetId()]; ok {
				pool = slices.DeleteFunc(slices.Clone(pool), func(option randomSkinOption) bool { return owned[option.skin] })
				if len(pool) == 0 {
					out = mergeDrop(out, dropTypeResource, ResourceFreeGem, gems)
					continue
				}
			}
			total := uint32(0)
			for _, option := range pool {
				total += option.weight
			}
			roll := rand.Uint32N(total)
			for _, option := range pool {
				if roll >= option.weight {
					roll -= option.weight
					continue
				}
				if owned[option.skin] {
					// a duplicate's gems
					gems := skinShopPrice(option.skin)
					if gems == 0 {
						gems = randomSkinDuplicateGems
					}
					out = mergeDrop(out, dropTypeResource, ResourceFreeGem, gems)
					break
				}
				owned[option.skin] = true
				out = mergeDrop(out, dropTypeSkin, option.skin, 1)
				break
			}
		}
	}
	return out, nil
}
