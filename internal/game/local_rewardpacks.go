//go:build !core

package game

// Reward packs (local, 2026-11-30, the user's idea): where a reward list
// the game shows has a fixed size (a Daily Raid stage card shows 4, a
// Handbook task 3, a Research card about 4) and the server gives more than
// the official list, the list's first entry is a pack: a display-only item
// of type 99 (the type the game's boss rush screens open as a grid:
// BossRushFleetSelectView:ShowDropDetail) whose display_icon is everything
// the server gives and whose display says how. Tapping it opens that grid
// (mod packs-recompensas: ContextMediator ON_DROP, and DailyLevelScene's
// stage awards made tappable); the rest of the list is the official one
// with the server's amounts. The server never gives a pack: its rows only
// reach the game (clientsync.go, `belfast client-tables`).
//
//   - Daily Raids (daily_raids.json): every stage's card shows the coins,
//     a pack (the official awards x vanilla_loot_multiplier but the coins,
//     and the extra_drops, random picks listed and counted in the text) and
//     the gems of gems_per_battle.
//   - Research Academy (research_redesign.json): the bonus of the
//     project's rarity, one pack a rarity; a project whose list fills the
//     card (4 entries) gets a pack of its own with everything.
//   - Handbook (handbook_redesign.json): what the redesign adds to a task
//     (its picks are fixed per task: pickOne), or the whole claim when the
//     official list fills the card (3); packs of equal contents are shared.
//
// Packs are few on purpose: each is a whole item row in the game's tables
// (the client's patched tables), about 1,100 rows made it 1 MB.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	rewardPackType     = 99    // Item type the game opens as a drop grid
	rewardPackTemplate = 40000 // the item row a pack copies (a supplies box)
	// the packs' icon: the premium shop's gold crate, with a gold frame
	// (rarity 4); the rainbow frame (5) only for packs holding a UR-tier
	// piece (local, 2026-11-30, the user's choice: "dorado en todos")
	rewardPackIcon = "ChargeIcon/pack_2024_198"
	// the random groups' icon: a bundle's, not their first piece's (a skill
	// book's icon read as a skill book), with that piece's rarity frame
	rewardGroupIcon    = "ChargeIcon/tech_random_1"
	rewardPackRaid     = 991000000 // the Daily Raid packs' first id
	rewardPackResearch = 992000000 // the Research packs'
	rewardPackHandbook = 993000000 // the Handbook packs'
	rewardPackCount    = 1         // the number on the pack's icon in a list (it was "ALL")
	// random groups (local, 2026-11-30: one stack that
	// sums it all, not each random piece apart): a display item for the
	// pieces one random pick draws from (extra_drops pick_from, the
	// official random boxes the server opens, the Research T2 designs). A
	// pack lists the group with the pick's count; the reward popup
	// (AwardInfoLayer, mod packs-recompensas) stacks the pieces of a group
	// drawn in one claim into the group with their sum, and tapping it shows
	// them. The first id is an index: its display_icon lists the groups.
	rewardGroupIndex = 994000000
)

type rewardPack struct {
	id       uint32
	name     string
	display  string
	contents [][]uint32
	icon     string // "": rewardPackIcon
	rarity   any    // nil: worked out from the contents (packRarity)
}

// rewardPackSet hands out pack ids, one per distinct pack.
type rewardPackSet struct {
	byKey map[string]uint32
	next  map[uint32]uint32 // by id base: the next id
	packs []rewardPack
	// random groups: each piece belongs to one group (pools that share a
	// piece are joined), its members by group id
	groupOf      map[uint32]uint32
	groupMembers map[uint32][]uint32
	groupAlias   map[uint32]uint32 // a group joined into another: that one
}

// canonicalGroup is the group id after the joins.
func (set *rewardPackSet) canonicalGroup(id uint32) uint32 {
	for {
		next, ok := set.groupAlias[id]
		if !ok {
			return id
		}
		id = next
	}
}

func (set *rewardPackSet) pack(base uint32, name, display string, contents [][]uint32) uint32 {
	// the grid shows 5 a row and its text takes room from the icons: a pack
	// of more than a row has no text, so two whole rows show
	if len(contents) > 5 {
		display = ""
	}
	key := fmt.Sprint(base, name, display, contents)
	if id, ok := set.byKey[key]; ok {
		return id
	}
	id := base + set.next[base]
	set.next[base]++
	set.byKey[key] = id
	set.packs = append(set.packs, rewardPack{id: id, name: name, display: display, contents: contents})
	return id
}

// group is the random group of members (item ids): the group a member is
// in already, joined with the rest (named and shown at the end, groupRows).
func (set *rewardPackSet) group(members []uint32, items map[uint32]map[string]json.RawMessage) uint32 {
	if set.groupOf == nil {
		set.groupOf, set.groupMembers, set.groupAlias = map[uint32]uint32{}, map[uint32][]uint32{}, map[uint32]uint32{}
	}
	var id uint32
	for _, member := range members {
		if g, ok := set.groupOf[member]; ok && (id == 0 || g < id) {
			id = g
		}
	}
	if id == 0 {
		id = rewardGroupIndex + 1 + set.next[rewardGroupIndex]
		set.next[rewardGroupIndex]++
	}
	for _, member := range members {
		old, ok := set.groupOf[member]
		if ok && old != id { // a pool linking two groups: one of them
			for _, moved := range set.groupMembers[old] {
				set.groupOf[moved] = id
				set.groupMembers[id] = append(set.groupMembers[id], moved)
			}
			delete(set.groupMembers, old)
			set.groupAlias[old] = id
		}
		if !ok || old != id {
			set.groupOf[member] = id
			set.groupMembers[id] = append(set.groupMembers[id], member)
		}
	}
	return id
}

// groupRows makes the random groups' items: named after what their pieces
// share, with the first one's icon and rarity; the packs naming a group that
// was joined into another name that one.
func (set *rewardPackSet) groupRows(items map[uint32]map[string]json.RawMessage) {
	for i := range set.packs {
		var contents [][]uint32
		for _, entry := range set.packs[i].contents {
			if len(entry) >= 3 && entry[1] > rewardGroupIndex && entry[1] < rewardGroupIndex+1000000 {
				entry = []uint32{entry[0], set.canonicalGroup(entry[1]), entry[2]}
				if j := slices.IndexFunc(contents, func(e []uint32) bool { return e[1] == entry[1] }); j >= 0 {
					contents[j][2] += entry[2]
					continue
				}
			}
			contents = append(contents, entry)
		}
		set.packs[i].contents = contents
	}
	for id := uint32(rewardGroupIndex + 1); id <= rewardGroupIndex+set.next[rewardGroupIndex]; id++ {
		members := set.groupMembers[id]
		if len(members) == 0 {
			continue
		}
		slices.Sort(members)
		members = slices.Compact(members)
		var names []string
		contents := make([][]uint32, 0, len(members))
		for _, member := range members {
			var name string
			_ = json.Unmarshal(items[member]["name"], &name)
			names = append(names, strings.TrimSpace(name))
			contents = append(contents, []uint32{dropTypeItem, member, 1})
		}
		name := strings.TrimRight(commonName(names), " -")
		if !strings.HasPrefix(name, "Random") && !strings.HasPrefix(name, "Mystery") {
			name = "Random " + name
		}
		var rarity any
		_ = json.Unmarshal(items[members[0]]["rarity"], &rarity)
		set.packs = append(set.packs, rewardPack{id: id, name: name, contents: contents, icon: rewardGroupIcon, rarity: rarity})
	}
}

// randomBoxMembers are the pieces an official random box the server opens
// (resolveContent) draws from: its display_icon items, when it has two or
// more, nil otherwise.
func randomBoxMembers(itemID uint32, items map[uint32]map[string]json.RawMessage) []uint32 {
	// a random box of the official lists the server opens (resolveContent):
	// a drop pack (54005 "T2 skill book": one of three) or a drop pool
	if _, usable := itemUses[itemID]; !usable {
		if pack, ok := dropPacks[itemID]; ok {
			var members []uint32
			for _, group := range pack.Groups {
				for _, entry := range group.Pool {
					if len(entry) >= 2 && entry[0] == dropTypeItem {
						members = append(members, entry[1])
					}
				}
			}
			if len(members) >= 2 {
				return members
			}
		}
	}
	if pool := dropPools[itemID]; len(pool) >= 2 {
		var members []uint32
		for _, ref := range pool {
			if ref.kind == dropTypeItem {
				members = append(members, ref.id)
			}
		}
		if len(members) >= 2 {
			return members
		}
	}
	var shown [][]uint32
	if json.Unmarshal(items[itemID]["display_icon"], &shown) != nil || len(shown) < 2 {
		return nil
	}
	var name string
	_ = json.Unmarshal(items[itemID]["name"], &name)
	if !strings.Contains(name, "Random") && !strings.Contains(name, "Mystery") {
		return nil
	}
	var members []uint32
	for _, entry := range shown {
		if len(entry) >= 2 && entry[0] == dropTypeItem {
			members = append(members, entry[1])
		}
	}
	if len(members) < 2 {
		return nil
	}
	return members
}

// dropsMinus is all without what vanilla gives (by type and id).
func dropsMinus(all, vanilla []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	given := map[[2]uint32]uint32{}
	for _, d := range vanilla {
		given[[2]uint32{d.GetType(), d.GetId()}] += d.GetNumber()
	}
	var out []*protobuf.DROPINFO
	for _, d := range all {
		key := [2]uint32{d.GetType(), d.GetId()}
		if n := d.GetNumber(); n > given[key] {
			out = append(out, dropInfo(d.GetType(), d.GetId(), n-given[key]))
		}
		given[key] = 0
	}
	return out
}

// packRarity is a pack's frame: 5 (rainbow) when it holds a piece of rarity 5
// or more (UR-tier: T5 tech boxes, UR plans...), else 4 (gold).
func packRarity(contents [][]uint32, items map[uint32]map[string]json.RawMessage, groups map[uint32]float64) int {
	best := 0.0
	for _, entry := range contents {
		if len(entry) < 2 || entry[0] != dropTypeItem {
			continue
		}
		if r, ok := groups[entry[1]]; ok {
			best = max(best, r)
			continue
		}
		var r float64
		if json.Unmarshal(items[entry[1]]["rarity"], &r) == nil {
			best = max(best, r)
		}
	}
	if best >= 5 {
		return 5
	}
	return 4
}

// packEntry is a list entry naming a pack.
func packEntry(id uint32) []any { return []any{dropTypeItem, id, rewardPackCount} }

// dropsContents is drops as display_icon entries.
func dropsContents(drops []*protobuf.DROPINFO) [][]uint32 {
	out := make([][]uint32, 0, len(drops))
	for _, d := range drops {
		out = append(out, []uint32{d.GetType(), d.GetId(), d.GetNumber()})
	}
	return out
}

// multipliedEntry is an award_display entry with its count (a number, or a
// number as text) times mult; other texts ("Numerous", "60%chance") stay.
func multipliedEntry(raw []json.RawMessage, mult uint32) []any {
	out := make([]any, 0, len(raw))
	for i, field := range raw {
		var value any
		_ = json.Unmarshal(field, &value)
		if i == 2 {
			switch v := value.(type) {
			case float64:
				value = v * float64(mult)
			case string:
				if n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 32); err == nil {
					value = strconv.FormatUint(n*uint64(mult), 10)
				}
			}
		}
		out = append(out, value)
	}
	return out
}

// commonName is what the names of a pool share ("T5 Eagle Tech Pack", "T5
// Royal Tech Pack": "T5 Tech Pack"): the words they all start and end with,
// or the first name.
func commonName(names []string) string {
	names = slices.DeleteFunc(slices.Clone(names), func(name string) bool { return strings.TrimSpace(name) == "" })
	if len(names) == 0 {
		return ""
	}
	words := make([][]string, len(names))
	for i, name := range names {
		words[i] = strings.Fields(name)
	}
	shortest := slices.MinFunc(words, func(a, b []string) int { return len(a) - len(b) })
	prefix := 0
	for prefix < len(shortest) && slices.IndexFunc(words, func(w []string) bool { return w[prefix] != shortest[prefix] }) < 0 {
		prefix++
	}
	suffix := 0
	for suffix < len(shortest)-prefix && slices.IndexFunc(words, func(w []string) bool {
		return w[len(w)-1-suffix] != shortest[len(shortest)-1-suffix]
	}) < 0 {
		suffix++
	}
	common := append(slices.Clone(shortest[:prefix]), shortest[len(shortest)-suffix:]...)
	if len(names) == 1 {
		return names[0]
	}
	if len(common) == 0 { // nothing all share: the last word most of them end with
		last := map[string]int{}
		best := ""
		for _, w := range words {
			if len(w) > 0 {
				last[w[len(w)-1]]++
				if last[w[len(w)-1]] > last[best] {
					best = w[len(w)-1]
				}
			}
		}
		return best
	}
	return strings.Join(common, " ")
}

// itemCoins is the coins' display item (award_display [2, 59001,
// "Numerous"]), which gives gold.
const itemCoins = 59001

func isCoinsAward(kind, id uint32) bool {
	return kind == dropTypeItem && id == itemCoins || kind == dropTypeResource && id == ResourceGold
}

// isCoinsEntry is whether an award_display entry is the coins.
func isCoinsEntry(entry []any) bool {
	kind, ok1 := entry[0].(float64)
	id, ok2 := entry[1].(float64)
	return ok1 && ok2 && isCoinsAward(uint32(kind), uint32(id))
}
