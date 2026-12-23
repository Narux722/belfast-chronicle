//go:build !core

package game

// Reward packs (local, 2026-11-30, the user's idea): where a reward list
// the game shows has a fixed size (a Daily Raid stage card shows 4, a
// Handbook task 3, a Research card about 4) and the server gives more than
// the official list, the list's first entry is a pack: a display-only item
// of type 99 (the type the game's boss rush screens open as a grid:
// BossRushFleetSelectView:ShowDropDetail) whose display_icon is everything
// the server gives and whose display says how. Tapping it opens that grid
// (in a modified client: ContextMediator ON_DROP, and DailyLevelScene's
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
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	rewardPackType     = 99    // Item type the game opens as a drop grid
	rewardPackTemplate = 40000 // the item row a pack copies (a supplies box)
	// the packs' icon: the premium shop's gold crate, with a gold frame
	// (rarity 4); the rainbow frame (5) only for packs holding a UR-tier
	// piece (a layer choice: gold for all of them)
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
	// (AwardInfoLayer, in a modified client) stacks the pieces of a group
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

// clientRewardPacks sets the packs' item rows and the lists that show them.
func clientRewardPacks(set func(table, key, field string, value any)) {
	template, err := gamedata.Table[map[string]json.RawMessage]("item_data_statistics")
	if err != nil {
		return
	}
	base, ok := template[rewardPackTemplate]
	if !ok {
		return
	}
	id := func(n uint32) string { return strconv.FormatUint(uint64(n), 10) }
	packs := &rewardPackSet{byKey: map[string]uint32{}, next: map[uint32]uint32{}}
	raidRewardPacks(set, id, packs, template)
	researchRewardPacks(set, id, packs, template)
	handbookRewardPacks(set, id, packs)
	packs.groupRows(template)
	// the index of the random groups (rewardGroupIndex)
	var index [][]uint32
	for _, pack := range packs.packs {
		if pack.id > rewardGroupIndex {
			index = append(index, []uint32{dropTypeItem, pack.id, 0})
		}
	}
	if len(index) > 0 {
		packs.packs = append(packs.packs, rewardPack{id: rewardGroupIndex, name: "Random Groups", contents: index})
	}
	groupRarity := map[uint32]float64{}
	for _, pack := range packs.packs {
		if r, ok := pack.rarity.(float64); ok {
			groupRarity[pack.id] = r
		}
	}
	for _, pack := range packs.packs {
		key := id(pack.id)
		rarity := pack.rarity
		if rarity == nil {
			rarity = packRarity(pack.contents, template, groupRarity)
		}
		for field, raw := range base {
			var value any
			if json.Unmarshal(raw, &value) == nil {
				set("item_data_statistics", key, field, value)
			}
		}
		set("item_data_statistics", key, "id", pack.id)
		set("item_data_statistics", key, "type", rewardPackType)
		set("item_data_statistics", key, "name", pack.name)
		set("item_data_statistics", key, "display", pack.display)
		set("item_data_statistics", key, "display_icon", pack.contents)
		set("item_data_statistics", key, "icon", cmp.Or(pack.icon, rewardPackIcon))
		set("item_data_statistics", key, "rarity", rarity)
		set("item_data_statistics", key, "usage", "")
		set("item_data_statistics", key, "usage_arg", "")
		set("item_data_statistics", key, "display_effect", "")
		set("item_data_statistics", key, "open_directly", 0)
	}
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

// raidRewardPacks are the Daily Raid stages' packs, with each stage's
// award_display: the pack, then the official entries (numbers x the
// multiplier).
func raidRewardPacks(set func(table, key, field string, value any), id func(uint32) string, packs *rewardPackSet, items map[uint32]map[string]json.RawMessage) {
	if !dailyRaidsPlus.Enabled {
		return
	}
	expeditions, err := gamedata.Table[struct {
		AwardDisplay [][]json.RawMessage `json:"award_display"`
	}]("expedition_data_template")
	if err != nil {
		return
	}
	mult := max(dailyRaidsPlus.VanillaLootMultiplier, 1)
	for _, sid := range slices.Sorted(maps.Keys(dailyStages)) {
		stage := dailyStages[sid]
		rule := dailyRaidsPlus.Raids[stage.level.id] // without extra_drops: the official ones x2
		if mult == 1 && len(rule.ExtraDrops) == 0 && dailyRaidGems(stage) == 0 {
			continue // nothing past the official: the game keeps its own list
		}
		var contents [][]uint32
		for _, award := range dailyStageList(stage) {
			if isCoinsAward(award.kind, award.id) {
				continue // shown on the card
			}
			contents = append(contents, []uint32{award.kind, award.id, award.max * mult})
			if award.kind == dropTypeItem {
				if members := randomBoxMembers(award.id, items); members != nil {
					packs.group(members, items) // the server opens it: its pieces stack
				}
			}
		}
		random := uint32(0)
		for _, extra := range rule.ExtraDrops {
			count := max(extra.Count, 1)
			if len(extra.PickFrom) == 0 {
				contents = append(contents, []uint32{dropTypeItem, extra.ItemID, count})
				continue
			}
			// the pick as one stack: its group, with every pick's count
			group := packs.group(slices.Clone(extra.PickFrom), items)
			contents = append(contents, []uint32{dropTypeItem, group, count * max(extra.Rolls, 1)})
			random += max(extra.Rolls, 1)
		}
		// one line: the grid's header grows with its text and leaves less
		// room for the icons (two rows must show)
		display := fmt.Sprintf("Per battle: official x%d + bonus.", mult)
		if random > 0 {
			display = fmt.Sprintf("Per battle: official x%d + bonus (%d random).", mult, random)
		}
		// the card: the coins, the pack (every box and item, so none shows
		// both on the card and in the pack) and the gems (gems_per_battle)
		var list []any
		for _, raw := range expeditions[sid].AwardDisplay {
			if entry := multipliedEntry(raw, mult); len(entry) >= 2 && isCoinsEntry(entry) {
				list = append(list, entry)
			}
		}
		list = append(list, packEntry(packs.pack(rewardPackRaid, "Raid Rewards", display, contents)))
		if gems := dailyRaidGems(stage); gems > 0 {
			list = append(list, []any{dropTypeResource, ResourceFreeGem, gems})
		}
		set("expedition_data_template", id(sid), "award_display", list)
	}
}

// dailyStageList is what a clear of stage with an S gives, for its pack's
// list: each award up to its most and, of the units drawn one by one
// (dailyPick), about how many come of each placeholder (one at least).
func dailyStageList(stage *dailyStage) []dailyAward {
	list := slices.DeleteFunc(slices.Clone(stage.awards), func(award dailyAward) bool { return award.max == 0 })
	for _, pick := range stage.picks {
		count := pick.count
		if ranked, ok := pick.rankCounts[scoreS]; ok {
			count = ranked
		}
		for _, award := range stage.awards {
			if pick.within == award.id {
				count -= min(count, award.min)
			}
		}
		drawn := len(list)
		var chances []float64
		for _, tier := range pick.tiers {
			i := slices.IndexFunc(list[drawn:], func(award dailyAward) bool { return award.id == tier.id })
			if i < 0 {
				i = len(chances)
				chances = append(chances, 0)
				list = append(list, dailyAward{kind: tier.kind, id: tier.id})
			}
			chances[i] += tier.chance
			list[drawn+i].max = max(uint32(math.Round(chances[i]*float64(count)/100)), 1)
		}
	}
	return list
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

// researchRewardPacks are the Research projects' packs, with each one's
// drop_client: the pack, then its official entries with the redesign's
// amounts.
func researchRewardPacks(set func(table, key, field string, value any), id func(uint32) string, packs *rewardPackSet, items map[uint32]map[string]json.RawMessage) {
	if !researchRedesign.Enabled || !researchRedesignChanges() {
		return
	}
	// the T2 designs the server draws (researchDrops), and the official
	// random boxes of the projects' lists
	if len(researchT2Designs) >= 2 {
		packs.group(slices.Clone(researchT2Designs), items)
	}
	for _, rid := range slices.Sorted(maps.Keys(researchProjects)) {
		for _, entry := range researchProjects[rid].DropClient {
			if len(entry) >= 2 && entry[0] == dropTypeItem {
				if members := randomBoxMembers(entry[1], items); members != nil {
					packs.group(members, items)
				}
			}
		}
	}
	for _, rid := range slices.Sorted(maps.Keys(researchProjects)) {
		config := researchProjects[rid]
		if len(config.DropClient) == 0 {
			continue
		}
		shown := listedDrops(config.DropClient)
		all := applyResearchRedesignDrops(config, listedDrops(config.DropClient))
		multiplied := applyResearchRedesignDrops(config, listedDrops(config.DropClient))[:len(shown)]
		if slices.EqualFunc(dropsContents(all), dropsContents(shown), slices.Equal[[]uint32]) {
			continue // nothing past the project's own list: the game keeps it
		}
		var pack uint32
		if len(config.DropClient) >= 4 {
			pack = packs.pack(rewardPackResearch, "Research Rewards",
				"Everything this project gives (Research Academy redesign).",
				dropsContents(all))
		} else {
			pack = packs.pack(rewardPackResearch, "Research Bonus",
				fmt.Sprintf("Bonus of rarity %d projects (Research Academy redesign), on top of what is shown.", min(max(config.Rarity, 2), 5)),
				dropsContents(dropsMinus(all, multiplied)))
		}
		list := []any{packEntry(pack)}
		for _, d := range multiplied {
			list = append(list, []uint32{d.GetType(), d.GetId(), d.GetNumber()})
		}
		// the card holds 4 (TechnologyScene: two rows of two): the rest is in the pack
		set("technology_data_template", id(rid), "drop_client", list[:min(len(list), 4)])
	}
}

// listedDrops is a table's reward list as the game shows it, with its mystery
// items undrawn (configDrops draws them, for a reward about to be given).
func listedDrops(rows [][]uint32) []*protobuf.DROPINFO {
	var list []*protobuf.DROPINFO
	for _, entry := range rows {
		if len(entry) >= 3 {
			kind, id := placeholderDrop(entry[0], entry[1])
			list = append(list, dropInfo(kind, id, entry[2]))
		}
	}
	return list
}

// researchRedesignChanges tells whether the redesign gives any project more
// than its own list: at its neutral values the game keeps the official lists.
func researchRedesignChanges() bool {
	for _, config := range researchProjects {
		if len(config.DropClient) == 0 {
			continue
		}
		shown := listedDrops(config.DropClient)
		all := applyResearchRedesignDrops(config, listedDrops(config.DropClient))
		if !slices.EqualFunc(dropsContents(all), dropsContents(shown), slices.Equal[[]uint32]) {
			return true
		}
	}
	return false
}

// handbookRewardPacks are the Handbook tasks' packs, with each one's
// award_display: the pack, then its official entries.
func handbookRewardPacks(set func(table, key, field string, value any), id func(uint32) string, packs *rewardPackSet) {
	if !handbookRedesign.Enabled {
		return
	}
	for _, tid := range slices.Sorted(maps.Keys(taskConfigs)) {
		isDev, _ := isDevMissionTask(tid)
		if handbookPageOfTask(tid) == 0 && !isDev {
			continue
		}
		config := taskConfigs[tid]
		vanilla := listedDrops(config.awards)
		all := applyHandbookTaskRewards(tid, listedDrops(config.awards))
		if len(all) <= len(vanilla) {
			continue
		}
		// everything inside one pack (local, 2026-11-30:
		// the cards go inside the pack): the card shows the pack alone
		pack := packs.pack(rewardPackHandbook, "Mission Rewards", "Everything this mission gives (Handbook redesign).", dropsContents(all))
		set("task_data_template", id(tid), "award_display", []any{packEntry(pack)})
	}
	// the pages' (phases') rewards: the same, in the Rookie Missions and the
	// Mechanic Tutorials (tutorial_handbook_task drop_client, one list per
	// target), so the page shows what its claim gives
	for _, pageID := range slices.Sorted(maps.Keys(handbookPageConfigs)) {
		page := handbookPageConfigs[pageID]
		lists := make([]any, len(page.DropClient))
		changed := false
		for award, vanillaList := range page.DropClient {
			vanilla := listedDrops(vanillaList)
			all := applyHandbookPageRewards(pageID, uint32(award), vanilla)
			if len(all) <= len(vanilla) {
				lists[award] = vanillaList
				continue
			}
			changed = true
			pack := packs.pack(rewardPackHandbook, "Phase Rewards", "Everything this phase gives (Handbook redesign).", dropsContents(all))
			lists[award] = []any{packEntry(pack)}
		}
		if changed {
			set("tutorial_handbook_task", id(pageID), "drop_client", lists)
		}
	}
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

func isCoinsAward(kind, id uint32) bool {
	return kind == dropTypeItem && id == itemCoins || kind == dropTypeResource && id == ResourceGold
}

// isCoinsEntry is whether an award_display entry is the coins.
func isCoinsEntry(entry []any) bool {
	kind, ok1 := entry[0].(float64)
	id, ok2 := entry[1].(float64)
	return ok1 && ok2 && isCoinsAward(uint32(kind), uint32(id))
}
