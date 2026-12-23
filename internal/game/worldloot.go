package game

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// Operation Siren's loot. The drop tables are the official server's: the
// client's tables only name them (world_effect_data EffectEventDrop /
// DropTreasure parameters such as 1100400, behind a branch on the map's
// difficulty: effect 10000 is a resource node's, 11001...11010 the drop of
// each difficulty) and show what may come out (world_expedition_data
// award_display_world, gameset world_catsearchdrop_show). What is given
// here comes from the wiki (Operation Siren): the Secured zone table (an
// enemy fleet and a resource node give Operation Supply Coins that add up
// to about 500 / 950 / 1400 / 1750 per C3 / C4 / C5 / C6 Secured clear,
// a resource node 5 / 10 / 10 / 10 / 10 / 15 META Coordinates), the Abyssal
// and Siren Stronghold reward tables, the meowfficer search loot lists;
// the rest (chances, the Promoted "Pawns"' extras) is a guess in their
// spirit.

// motor: the Specialized Cores: 10 with a secured sector's Zone Control
// Reward, 20 in each reward box an Obscured Zone leaves, 40 from a Siren
// Stronghold's final boss [W EN: Shops, Specialized Core Collection Plan; W CN:
// Prototype Shop, "some of Operation Siren's boxes and bosses"]. The client shows
// the item on that boss, and on the research facilities' Defense Fleets
// (award_display_world), of which no source gives the number: none here. The
// boxes are taken to be the Resource Crates (events 1009004, 1009006, 1009007).
const (
	worldCoresControl    = 10
	worldCoresCrate      = 20
	worldCoresStronghold = 40
)

// worldLoot is an entry of a loot table: count lo to hi of an item, with
// chance (in 1/100; 0 is always).
type worldLoot struct {
	kind, id uint32
	lo, hi   uint32
	chance   uint32
}

// world items (world_item_data_template) and other ids of the loot
const (
	worldItemCoins          = 100  // Operation Supply Coins
	worldItemTokens         = 101  // Special Item Tokens
	worldItemRepair         = 201  // Emergency Repair Pack
	worldItemCompleteRepair = 202  // Complete Repair Pack
	worldItemTripleRepair   = 204  // Triple Complete Repair Pack
	worldItemLogger         = 2000 // + corrosion: R2-R6 Coordinate Logger (2002-2006)
	worldItemSirenLog       = 2010 // + corrosion: R4-R6 Siren Coordinate Logger (2014-2016)
	worldItemT4Part         = 2113 // T4 Random Gear Part
	worldItemSRPlans        = 2120 // SR Gear Design Plans
	worldItemURPlans        = 2121 // UR Gear Design Plans
	vitemMetaCoords         = 100000
	vitemT1Container        = 150000 // T1-T3 Development Materials Container: one material
	itemT1Report            = 18125
	itemT2Report            = 18126
	itemT4MysteryPart       = 54018 // T4 Mystery Gear Part (a virtual item: one T4 part)
	itemSRPlans             = 30914 // SR Gear Design Plans
	worldLootPercent        = 100
	worldLootHazardsMax     = 7
)

// by corrosion (difficulty) 0-7: an enemy fleet's coins, a resource node's
// coins and (in a Secured zone) META Coordinates
// motor: a C1 node gave 20 coins in a recording of the official game (the
// tutorial's hidden node, the plain node drop of its corrosion); C2 is
// between that and C3
var (
	worldEnemyCoins = [...]uint32{50, 50, 70, 90, 120, 150, 180, 200}
	worldNodeCoins  = [...]uint32{20, 20, 45, 105, 120, 135, 170, 180} // motor: C1 and C2, see above
	worldNodeMeta   = [...]uint32{5, 5, 10, 10, 10, 10, 15, 15}
)

func worldHazard(difficulty uint32) uint32 {
	return min(max(difficulty, 1), worldLootHazardsMax)
}

// worldContainer is the Development Materials Container of a corrosion
// level: T1 at C1-2, T2 at C3-4, T3 from C5.
func worldContainer(hazard uint32) uint32 {
	return vitemT1Container + min((hazard-1)/2, 2)
}

// spread is n give or take a tenth.
func spread(n uint32) (uint32, uint32) {
	return n * 9 / 10, n * 11 / 10
}

// roll draws a loot table into drops: each entry by its chance, its count
// between lo and hi; containers (virtual items listing their content) open
// into one of their materials each (resolveContent).
func rollWorldLoot(rng *rand.Rand, loot []worldLoot) []*protobuf.DROPINFO {
	loot = worldLootExt(loot) // motor: an extension point (motor_ext.go)
	var drops []*protobuf.DROPINFO
	for _, entry := range loot {
		if entry.chance > 0 && rng.Uint32N(worldLootPercent) >= entry.chance {
			continue
		}
		n := entry.lo
		if entry.hi > entry.lo {
			n += rng.Uint32N(entry.hi - entry.lo + 1)
		}
		if n == 0 {
			continue
		}
		if entry.kind == dropTypeItem {
			drops = resolveContent(drops, entry.kind, entry.id, n)
			continue
		}
		drops = mergeDrop(drops, entry.kind, entry.id, n)
	}
	return withDossierCoordinates(drops) // motor: META Showdown's other coordinates
}

// motor: withDossierCoordinates adds to META Coordinates the same number of
// Dossier Coordinate Data, the ones that summon the META ships of past seasons:
// they are obtained along with them (CN notice of 14 July 2022: 「档案信标数据」
// 将随「信标数据」一同获取; the JP one of that day, and the client's Handbook), up
// to a daily limit and a capacity of their own (worldBoss.addSummonPt). No table
// of the client has them in a reward, and no source tells the number apart from
// the others': both have the same daily limit.
func withDossierCoordinates(drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	n := uint32(0)
	for _, drop := range drops {
		if drop.GetType() == dropTypeVItem && drop.GetId() == vitemMetaCoords {
			n += drop.GetNumber()
		}
	}
	if n == 0 {
		return drops
	}
	return mergeDrop(drops, dropTypeVItem, vitemWorldBossPastPt, n)
}

// worldEnemyClass is what an enemy's battle gives.
type worldEnemyClass uint8

const (
	worldEnemyNothing  worldEnemyClass = iota // exp_world 0: story, reinforcements
	worldEnemyFleet                           // a "Pawn" or other fleet
	worldEnemyPromoted                        // a Promoted "Pawn", an elite (type 98/99)
	worldEnemyBoss                            // a boss fought over several battles (phases)
)

func worldEnemyKind(id, difficulty uint32) worldEnemyClass {
	world := worldExpeditions[id]
	if len(world.phases()) > 0 {
		return worldEnemyBoss
	}
	exp := uint32(0)
	for _, entry := range world.ExpWorld {
		if entry[0] == difficulty || exp == 0 {
			exp = entry[1]
		}
	}
	if exp == 0 {
		return worldEnemyNothing
	}
	if expedition := expeditionTemplates[id]; expedition.Type == 98 || expedition.Type == 99 {
		return worldEnemyPromoted
	}
	return worldEnemyFleet
}

// worldBattleLoot is a won battle's loot against enemy on a map of
// difficulty: an enemy fleet gives coins, sometimes a materials container
// or a repair pack; a promoted one twice the coins, Special Item Tokens,
// META Coordinates, a container, and a chance of a T4 Random Gear Part and
// of the corrosion's Coordinate Loggers (what the wiki says Handover gives
// fewer of); the enemies that give no exp (story, reinforcements) nothing.
// A boss's loot comes with its hp phases (worldBossPhaseLoot).
func worldBattleLoot(rng *rand.Rand, enemy, difficulty uint32) []*protobuf.DROPINFO {
	h := worldHazard(difficulty)
	lo, hi := spread(worldEnemyCoins[h])
	switch worldEnemyKind(enemy, difficulty) {
	case worldEnemyFleet:
		return rollWorldLoot(rng, []worldLoot{
			{dropTypeWorldItem, worldItemCoins, lo, hi, 0},
			{dropTypeItem, worldContainer(h), 1, 1, 30},
			{dropTypeWorldItem, worldItemRepair, 1, 1, 10},
		})
	case worldEnemyPromoted:
		loot := []worldLoot{
			{dropTypeWorldItem, worldItemCoins, 2 * lo, 2 * hi, 0},
			{dropTypeWorldItem, worldItemTokens, 3 * h, 5 * h, 0},
			{dropTypeVItem, vitemMetaCoords, worldNodeMeta[h], worldNodeMeta[h], 0},
			{dropTypeItem, worldContainer(h), 1, 1, 0},
			{dropTypeWorldItem, worldItemRepair, 1, 1, 10}, // motor: the repair pack it shows (worldlootdisplay.go)
		}
		if h >= 4 {
			loot = append(loot, worldLoot{dropTypeWorldItem, worldItemT4Part, 1, 1, 20},
				worldLoot{dropTypeWorldItem, worldItemSirenLog + min(h, 6), 1, 1, 5})
		}
		if h >= 2 {
			loot = append(loot, worldLoot{dropTypeWorldItem, worldItemLogger + min(h, 6), 1, 1, 15})
		}
		return rollWorldLoot(rng, loot)
	}
	return nil
}

// worldAbyssalLoot is the wiki's Abyssal Rewards: per corrosion, what
// each hp phase of the Abyssal Siren gives (C4 at 70% and 40%, C5 and C6
// at 80%, 50%, 20%) and what its death does.
var worldAbyssalLoot = map[uint32][2][]worldLoot{
	4: {
		{{dropTypeWorldItem, worldItemCoins, 1035, 1994, 0}, {dropTypeWorldItem, worldItemTokens, 5, 10, 0}, {dropTypeWorldItem, worldItemT4Part, 1, 1, 0}, {dropTypeItem, vitemT1Container + 2, 2, 2, 0}},
		{{dropTypeWorldItem, worldItemCoins, 2044, 3767, 0}, {dropTypeWorldItem, worldItemTokens, 50, 97, 0}, {dropTypeWorldItem, worldItemT4Part, 2, 2, 0}, {dropTypeItem, vitemT1Container + 2, 4, 4, 0},
			{dropTypeWorldItem, worldItemSRPlans, 2, 2, 0}, {dropTypeWorldItem, worldItemURPlans, 1, 1, 50}, {dropTypeItem, itemT1Report, 0, 2, 0}, {dropTypeItem, itemT2Report, 1, 1, 50}},
	},
	5: {
		{{dropTypeWorldItem, worldItemCoins, 1524, 2934, 0}, {dropTypeWorldItem, worldItemTokens, 5, 10, 0}, {dropTypeWorldItem, worldItemT4Part, 2, 2, 0}, {dropTypeItem, vitemT1Container + 2, 2, 2, 0}},
		{{dropTypeWorldItem, worldItemCoins, 3259, 5972, 0}, {dropTypeWorldItem, worldItemTokens, 53, 99, 0}, {dropTypeWorldItem, worldItemT4Part, 4, 4, 0}, {dropTypeItem, vitemT1Container + 2, 4, 4, 0},
			{dropTypeWorldItem, worldItemSRPlans, 3, 3, 0}, {dropTypeWorldItem, worldItemURPlans, 1, 1, 50}, {dropTypeItem, itemT1Report, 1, 1, 50}, {dropTypeItem, itemT2Report, 1, 1, 50}},
	},
	6: {
		{{dropTypeWorldItem, worldItemCoins, 2144, 3968, 0}, {dropTypeWorldItem, worldItemTokens, 5, 10, 0}, {dropTypeWorldItem, worldItemT4Part, 3, 3, 0}, {dropTypeItem, vitemT1Container + 2, 3, 3, 0}},
		{{dropTypeWorldItem, worldItemCoins, 4015, 7805, 0}, {dropTypeWorldItem, worldItemTokens, 57, 100, 0}, {dropTypeWorldItem, worldItemT4Part, 6, 6, 0}, {dropTypeItem, vitemT1Container + 2, 6, 6, 0},
			{dropTypeWorldItem, worldItemSRPlans, 4, 4, 0}, {dropTypeWorldItem, worldItemURPlans, 1, 1, 50}, {dropTypeItem, itemT1Report, 1, 1, 0}, {dropTypeItem, itemT2Report, 1, 1, 0}},
	},
}

// worldBossPhaseLoot is SC_40004 hp_drop_info for a boss whose hp went
// from before to after (1/10000): the loot of each phase_story threshold
// crossed, the last (0) its death's. A boss with a phase_drop_display (the
// Arbiters) gives what it shows; the Abyssal Sirens' come from the wiki's
// table by the map's corrosion (C4 below, C6 above). The other bosses with
// phases give nothing for them: the tutorial's Siren fleet (its phase drops
// of branches no world event uses) and the story Sirens (the Safe Zone
// Pawn's, which gives nothing); in a recording of the official game the
// tutorial's leaves the Operation Supply Coins as they were.
func worldBossPhaseLoot(rng *rand.Rand, enemy, difficulty, before, after uint32) []*protobuf.HPDROPINFO {
	table, ok := worldAbyssalLoot[min(max(difficulty, 4), 6)]
	if !ok {
		return nil
	}
	// motor: no loot for the phases of a boss that is neither an Arbiter nor an Abyssal Siren
	expedition := worldExpeditions[enemy]
	shown := expedition.phaseDrops()
	if shown == nil && !expedition.abyssalPhases() {
		return nil
	}
	var infos []*protobuf.HPDROPINFO
	for _, hp := range expedition.phases() { // motor: the same phases, read once
		if hp >= before || hp < after {
			continue
		}
		loot := table[0]
		if hp == 0 {
			loot = table[1]
		}
		if shown != nil {
			loot = shown[hp]
		}
		infos = append(infos, &protobuf.HPDROPINFO{Hp: proto.Uint32(hp), DropInfo: rollWorldLoot(rng, loot)})
	}
	return infos
}

// motor: the branches of the Abyssal Sirens' phase drops: the hp phases
// (10015-10017) and the death (10018), by the map's difficulty
const (
	worldBranchAbyssalFirst = 10015
	worldBranchAbyssalLast  = 10018
)

// abyssalPhases says whether a boss's phase drops are the Abyssal Sirens'
// (the branch of each, worldDropSources).
func (expedition worldExpedition) abyssalPhases() bool {
	for _, phase := range expedition.PhaseDrop {
		if branch := worldDropSources[phase[1]].branch; branch >= worldBranchAbyssalFirst && branch <= worldBranchAbyssalLast {
			return true
		}
	}
	return false
}

// worldDropSource is the branch a world drop belongs to: the type 35
// effect (10000-10042, one per kind of node or enemy event) that picks it
// by difficulty, and that difficulty.
type worldDropSource struct {
	branch, difficulty uint32
}

// worldDropSources are the drops (EffectEventDrop / DropTreasure
// parameters) the difficulty branches lead to.
var worldDropSources map[uint32]worldDropSource

// the branches of the drops (world_effect_data ids) the loot knows
const (
	worldBranchNode         = 10000 // an Explorable zone's resource node
	worldBranchSafePawn     = 10001 // a Safe Zone "Pawn" once beaten
	worldBranchPromoted     = 10003 // a Promoted "Pawn" once beaten
	worldBranchContainer    = 10004 // a special container
	worldBranchSafeNode     = 10006 // a Safe Zone resource node, a hidden cache
	worldBranchControl      = 10007 // the Zone Control Reward of a secured zone
	worldBranchRally        = 10008 // a Siren Rally Point destroyed
	worldBranchRare         = 10009 // switch mechanisms, special resource nodes
	worldBranchCrate        = 10012 // resource crates
	worldBranchCrate2       = 10013
	worldBranchRareCrate    = 10014
	worldBranchOtherNode    = 10021
	worldBranchMassProduced = 10022 // a Mass-Produced Siren Fleet once beaten
	worldBranchReinforce    = 10023 // a Stronghold's retaking fleet, or the Siren fleet that retook a node
	worldBranchStronghold   = 10024 // a Siren Stronghold Flagship Fleet
	worldBranchFinal        = 10025 // a Stronghold's final boss
	worldBranchRetake       = 10026 // the Siren Crate of a retake beaten
	worldBranchPawnFirst    = 10027 // the Explorable "Pawns" once beaten, by fleet type
	worldBranchPawnLast     = 10033
)

// motor: the drop of effect 410121, which hundreds of story and map events
// name without a branch (crates, flotsam, allied fleets): in a recording of
// the official game the tutorial's crate (C1) gave an Emergency Repair Pack
// and 28 coins, the 20 of the node there times 1.4
const (
	worldDropEventGeneric  = 1480001
	worldEventCoinsPercent = 140
)

// loadWorldDropSources reads which branch each drop is the end of.
func loadWorldDropSources() {
	worldDropSources = map[uint32]worldDropSource{}
	for id, effect := range worldEffects {
		if id < 10000 || id > 10099 || effect.EffectType != worldEffectCondition {
			continue
		}
		params := effectParams(effect)
		for i := 0; i+1 < len(params); i += 2 {
			var cond []json.RawMessage
			if json.Unmarshal(params[i], &cond) != nil || len(cond) < 2 {
				continue
			}
			var kind string
			if json.Unmarshal(cond[0], &kind) != nil || kind != "difficulty" {
				continue
			}
			target, ok := worldEffects[rawUint(params[i+1])]
			if !ok || (target.EffectType != worldEffectDrop && target.EffectType != worldEffectDropTreasure) {
				continue
			}
			if drop := paramUints(effectParams(target)); len(drop) > 0 {
				worldDropSources[drop[0]] = worldDropSource{branch: id, difficulty: rawUint(cond[1])}
			}
		}
	}
}

// worldEventLoot is an EffectEventDrop / DropTreasure's loot (the drop
// id its effect names): by the branch it ends (worldDropSources) and the
// map's difficulty otherwise. The enemies' event drops after their battle
// give nothing: the battle's loot (worldBattleLoot) is theirs.
func worldEventLoot(rng *rand.Rand, drop, difficulty uint32, zone worldZone) []*protobuf.DROPINFO {
	if show, ok := worldMissionDrops()[drop]; ok { // motor: a mission's reward (worldstorypay.go)
		return configDrops(show)
	}
	source, ok := worldDropSources[drop]
	if ok {
		difficulty = source.difficulty
	}
	h := worldHazard(difficulty)
	lo, hi := spread(worldNodeCoins[h])
	coins := worldLoot{dropTypeWorldItem, worldItemCoins, lo, hi, 0}
	switch source.branch {
	case worldBranchSafePawn, worldBranchPromoted, worldBranchMassProduced:
		return nil
	case worldBranchNode, worldBranchSafeNode, worldBranchOtherNode:
		loot := []worldLoot{coins}
		if zone == worldZoneSafe || source.branch == worldBranchSafeNode {
			loot = append(loot, worldLoot{dropTypeVItem, vitemMetaCoords, worldNodeMeta[h], worldNodeMeta[h], 0})
		} else {
			loot = append(loot, worldLoot{dropTypeItem, worldContainer(h), 1, 1, 25})
		}
		return rollWorldLoot(rng, loot)
	case worldBranchControl:
		return rollWorldLoot(rng, []worldLoot{
			{dropTypeWorldItem, worldItemCoins, 4 * lo, 4 * hi, 0},
			{dropTypeWorldItem, worldItemTokens, 5 * h, 10 * h, 0},
			{dropTypeItem, worldContainer(h), 1, 2, 0},
			{dropTypeVItem, vitemSpecializedCore, worldCoresControl, worldCoresControl, 0}, // motor: worldCoresControl
		})
	case worldBranchRally:
		return rollWorldLoot(rng, []worldLoot{
			{dropTypeWorldItem, worldItemCoins, 2 * lo, 2 * hi, 0},
			{dropTypeWorldItem, worldItemTokens, 3 * h, 5 * h, 0},
			{dropTypeItem, worldContainer(h), 1, 1, 0},
		})
	case worldBranchCrate, worldBranchCrate2:
		return rollWorldLoot(rng, []worldLoot{
			{dropTypeWorldItem, worldItemCoins, 2 * lo, 2 * hi, 0},
			{dropTypeItem, worldContainer(h), 1, 1, 50},
			{dropTypeVItem, vitemSpecializedCore, worldCoresCrate, worldCoresCrate, 0}, // motor: worldCoresCrate
		})
	case worldBranchRareCrate, worldBranchRare:
		loot := []worldLoot{ // motor: the crate's cores and the T4 parts apart, below
			{dropTypeWorldItem, worldItemTokens, 5 * h, 10 * h, 0},
			{dropTypeWorldItem, worldItemSRPlans, 1, 1, 30}, // motor: the T4 parts, below
			{dropTypeWorldItem, worldItemLogger + min(max(h, 2), 6), 1, 1, 10},
		}
		if source.branch == worldBranchRareCrate { // motor: worldCoresCrate
			loot = append(loot, worldLoot{dropTypeVItem, vitemSpecializedCore, worldCoresCrate, worldCoresCrate, 0}) // motor: idem
		} // motor: idem
		// motor: the T4 parts by corrosion
		if chance := worldRareT4Chance(source.branch, h); chance > 0 {
			loot = append(loot, worldLoot{dropTypeWorldItem, worldItemT4Part, 1, 1, chance})
		}
		return rollWorldLoot(rng, loot)
	case worldBranchContainer:
		return rollWorldLoot(rng, []worldLoot{coins, {dropTypeWorldItem, worldItemTokens, 2 * h, 4 * h, 0}})
	case worldBranchStronghold, worldBranchReinforce, worldBranchFinal, worldBranchRetake:
		return rollWorldLoot(rng, worldStrongholdLoot[source.branch])
	}
	if source.branch >= worldBranchPawnFirst && source.branch <= worldBranchPawnLast {
		return nil
	}
	if lo, hi := worldStoryCoins(drop); hi > 0 { // motor: a story map's fleets and nodes (worldstorypay.go)
		return rollWorldLoot(rng, []worldLoot{{dropTypeWorldItem, worldItemCoins, lo, hi, 0}})
	}
	// motor: worldDropEventGeneric
	if drop == worldDropEventGeneric {
		lo, hi := spread(worldNodeCoins[h] * worldEventCoinsPercent / 100)
		return rollWorldLoot(rng, []worldLoot{
			{dropTypeWorldItem, worldItemCoins, lo, hi, 0},
			{dropTypeWorldItem, worldItemRepair, 1, 1, 0},
		})
	}
	return rollWorldLoot(rng, []worldLoot{coins})
}

// worldStrongholdLoot are the wiki's Siren Stronghold rewards (Bosses,
// Reinforcement Boss, Retake Bonus, Final Boss), by the drop's branch; its
// icons are the items the Arbiters' phase_drop_display shows for them
// (UnknownT4Plate the T4 Mystery Gear Part 54018, the T2 / T3 containers
// 150001 / 150002, SR_Gear_Design_Plans item 30914), the repair packs the
// world items of their name (202, 204).
var worldStrongholdLoot = map[uint32][]worldLoot{
	worldBranchStronghold: {
		{dropTypeWorldItem, worldItemCoins, 2056, 3984, 0},
		{dropTypeWorldItem, worldItemTokens, 10, 20, 0},
		{dropTypeItem, itemT4MysteryPart, 0, 2, 0},
		{dropTypeItem, vitemT1Container + 1, 2, 2, 0},
		{dropTypeItem, vitemT1Container + 2, 2, 2, 0},
	},
	worldBranchReinforce: {
		{dropTypeWorldItem, worldItemCoins, 2005, 3958, 0},
		{dropTypeWorldItem, worldItemTokens, 4, 8, 0},
		{dropTypeWorldItem, worldItemTripleRepair, 0, 2, 0},
		{dropTypeWorldItem, worldItemCompleteRepair, 0, 2, 0},
		{dropTypeItem, vitemT1Container + 1, 1, 1, 0},
		{dropTypeItem, vitemT1Container + 2, 0, 1, 0},
	},
	worldBranchRetake: {
		{dropTypeWorldItem, worldItemTokens, 207, 390, 0},
	},
	worldBranchFinal: {
		{dropTypeWorldItem, worldItemCoins, 4221, 7893, 0},
		{dropTypeWorldItem, worldItemTokens, 44, 79, 0},
		{dropTypeItem, itemT4MysteryPart, 6, 6, 0},
		{dropTypeVItem, vitemSpecializedCore, worldCoresStronghold, worldCoresStronghold, 0}, // motor: worldCoresStronghold
		{dropTypeItem, vitemT1Container + 2, 6, 6, 0},
		{dropTypeItem, itemSRPlans, 0, 1, 0},
	},
}

// The meowfficer search (EffectEventCatSalvage): the fleet's meowfficers
// go looking for treasure while it sails (cmd_collection): progress_list
// are the world_catsearch_node ids found, one per turn of movement, the
// search done when progress reaches their number (WorldMapFleet:
// IsSalvageFinish; the wiki: "the Meowfficers return after 8 or more turns
// of movement"); the client then asks for the loot (OpReqCatSalvage), also
// when the fleet leaves the map or the search is called off, the nodes
// reached so far giving theirs. A node's score adds up to the search's
// rarity (gameset world_catsearch_score: blue, purple, yellow paw); its
// step (1-3) is how good its loot is, 3 (special_drop) the wiki's rare
// loot. The four sets of nodes (101-120, 201-220...) are by the best
// meowfficer's rarity; a node's own drop (1000311...) is server-side: the
// loot here is the wiki's regular / rare lists, in tiers.
const worldSalvageNodes = 8

// worldSalvageLoot by node step: 1 the common materials and coins, 2 the
// better ones, 3 the rare loot
var worldSalvageLoot = [4][]worldLoot{
	1: {
		{dropTypeWorldItem, worldItemCoins, 100, 300, 0},
		{dropTypeItem, vitemT1Container, 1, 2, 50},
		{dropTypeResource, 1, 200, 600, 30}, // coins (gold)
	},
	2: {
		{dropTypeWorldItem, worldItemTokens, 10, 30, 0},
		{dropTypeItem, vitemT1Container + 1, 1, 2, 60},
		{dropTypeItem, vitemT1Container + 2, 1, 1, 30},
		{dropTypeWorldItem, worldItemT4Part, 1, 1, 25},
		{dropTypeItem, itemT1Report, 1, 1, 20},
		{dropTypeItem, 20012, 1, 1, 10}, // Elite Cat Box
	},
	3: {
		{dropTypeWorldItem, worldItemTokens, 30, 60, 0},
		{dropTypeWorldItem, worldItemT4Part, 1, 2, 60},
		{dropTypeWorldItem, 2114, 1, 1, 30}, // Prototype Gear Upgrade Part
		{dropTypeWorldItem, 2115, 1, 1, 10}, // Specialized Gear Upgrade Part
		{dropTypeItem, itemT2Report, 1, 1, 30},
		{dropTypeWorldItem, worldItemSRPlans, 1, 1, 25},
		{dropTypeWorldItem, worldItemURPlans, 1, 1, 8},
		{dropTypeItem, 20013, 1, 1, 15}, // Super Rare Cat Box
		{dropTypeWorldItem, 2005, 1, 1, 10},
		{dropTypeWorldItem, 2006, 1, 1, 8},
		{dropTypeWorldItem, 2014, 1, 1, 6},
		{dropTypeWorldItem, 2015, 1, 1, 4},
		{dropTypeWorldItem, 2016, 1, 1, 2},
	},
}

// drawSalvage draws a search's nodes: set (1-4) by the meowfficers'
// rarity, each node's step by weight, better meowfficers and the zone's
// corrosion finding the better ones more often.
func drawSalvage(rng *rand.Rand, set, hazard uint32) []uint32 {
	var nodes []uint32
	byStep := map[uint32][]uint32{}
	for _, id := range slices.Sorted(maps.Keys(worldCatSearchNodes)) {
		if id/100 == set {
			byStep[worldCatSearchNodes[id].Step] = append(byStep[worldCatSearchNodes[id].Step], id)
		}
	}
	weights := []uint32{0, 70, 25 + 2*set + hazard, 3 + set + hazard/2}
	for range worldSalvageNodes {
		steps := []uint32{1, 2, 3}
		pick := weightedPick(func(n uint32) uint32 { return rng.Uint32N(n) }, steps, func(step uint32) uint32 {
			if len(byStep[step]) == 0 {
				return 0
			}
			return weights[step]
		})
		if pick < 0 {
			break
		}
		pool := byStep[steps[pick]]
		nodes = append(nodes, pool[rng.IntN(len(pool))])
	}
	return nodes
}

// salvageLoot is the loot of the nodes a search reached.
func salvageLoot(rng *rand.Rand, nodes []uint32) []*protobuf.DROPINFO {
	var drops []*protobuf.DROPINFO
	for _, id := range nodes {
		step := min(max(worldCatSearchNodes[id].Step, 1), 3)
		for _, drop := range rollWorldLoot(rng, worldSalvageLoot[step]) {
			drops = mergeDrop(drops, drop.GetType(), drop.GetId(), drop.GetNumber())
		}
	}
	return drops
}
