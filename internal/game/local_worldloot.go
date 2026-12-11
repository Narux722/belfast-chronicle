//go:build !core

package game

// Operation Siren loot, raised (local, 2026-11-29).
//
// Belfast's Siren loot (worldloot.go, from the wiki) is mostly Operation
// Supply Coins, Special Item Tokens and a Development Materials Container
// now and then (3 loose materials at most), so the Gear Lab's materials
// hardly came. The Gear Lab (equip_upgrade_data, 289 upgrades) takes, all
// told, ~6,100 T3 materials (Military-Grade Electronic Components most),
// ~5,500 T2 ones, ~780 SR and ~100 UR Gear Design Plans and Ordnance Testing
// Reports (T2 most); enhancing gold gear takes T3 / T4 parts and Prototype
// Gear Upgrade Parts. With data/EN/server/world_loot.json:
//
//	{"enabled": true, "multiplier": 3, "chance_floor": 50,
//	 "containers_t3": true, "lab_materials": true, "lab_scale": 2,
//	 "gear_parts": true, "parts_scale": 1}
//
//   - multiplier: every count of every Siren loot table (battles, bosses'
//     phases, nodes and crates, meowfficer searches, handover) times it
//     (rollWorldLoot);
//   - chance_floor: an entry drawn with a chance below it (in 1/100) gets it;
//   - containers_t3: the T1 / T2 Development Materials Containers are T3;
//   - lab_materials: Gear Lab materials straight into the bag on top: T3 and
//     T2 development materials, weighted like the Gear Lab takes them, SR /
//     UR Gear Design Plans and T2 / T3 Ordnance Testing Reports, times
//     lab_scale;
//   - gear_parts: enhancement parts on top as well (T3 and T4 of each kind,
//     weighted like gold gear takes them, Prototype / Specialized Gear
//     Upgrade Parts), times parts_scale.
//
// What a source adds is its bundle (a fleet, an elite, a boss's phase or
// death, a node, a Stronghold's drop, a search, a delegated sector); the
// materials and parts go up with the zone's corrosion (x1.5 at C1 to x4.5 at
// C7), the plans and reports don't. They are ordinary items (drop type 2)
// in the replies' drop lists, which is what the server grants
// (grantWorldDrops) and the client shows.

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type worldLootPlusConfig struct {
	on           bool
	multiplier   uint32
	chanceFloor  uint32
	containersT3 bool
	labMaterials bool
	labScale     float64
	gearParts    bool
	partsScale   float64
}

// worldLootPlus is world_loot.json, read the first time Siren loot is drawn.
var worldLootPlus = sync.OnceValue(func() worldLootPlusConfig {
	raw, err := gamedata.ServerFile("world_loot.json")
	if err != nil || raw == nil {
		return worldLootPlusConfig{}
	}
	file := struct {
		Enabled      bool     `json:"enabled"`
		Multiplier   uint32   `json:"multiplier"`
		ChanceFloor  uint32   `json:"chance_floor"`
		ContainersT3 bool     `json:"containers_t3"`
		LabMaterials bool     `json:"lab_materials"`
		LabScale     *float64 `json:"lab_scale"`
		GearParts    bool     `json:"gear_parts"`
		PartsScale   *float64 `json:"parts_scale"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("WorldLoot").Warn(fmt.Sprintf("world_loot.json: %v (off)", err))
		return worldLootPlusConfig{}
	}
	if !file.Enabled {
		return worldLootPlusConfig{}
	}
	scale := func(v *float64) float64 {
		if v == nil {
			return 1
		}
		return min(max(*v, 0), 50)
	}
	config := worldLootPlusConfig{
		on:           true,
		multiplier:   min(max(file.Multiplier, 1), 50),
		chanceFloor:  min(file.ChanceFloor, worldLootPercent),
		containersT3: file.ContainersT3,
		labMaterials: file.LabMaterials,
		labScale:     scale(file.LabScale),
		gearParts:    file.GearParts,
		partsScale:   scale(file.PartsScale),
	}
	logger.WithFields("WorldLoot").Info(fmt.Sprintf("on: Siren loot x%d, chances at least %d%%, T3 containers: %v, Gear Lab materials: %v (x%g), gear parts: %v (x%g)",
		config.multiplier, config.chanceFloor, config.containersT3, config.labMaterials, config.labScale, config.gearParts, config.partsScale))
	return config
})

// boostWorldLoot is a loot table with world_loot.json's multiplier, chance
// floor and container tier applied (rollWorldLoot).
func boostWorldLoot(loot []worldLoot) []worldLoot {
	config := worldLootPlus()
	if !config.on {
		return loot
	}
	boosted := make([]worldLoot, len(loot))
	for i, entry := range loot {
		if config.containersT3 && entry.kind == dropTypeItem && entry.id >= vitemT1Container && entry.id < vitemT1Container+2 {
			entry.id = vitemT1Container + 2
		}
		if entry.chance > 0 && entry.chance < config.chanceFloor {
			entry.chance = config.chanceFloor
		}
		entry.lo *= config.multiplier
		entry.hi *= config.multiplier
		boosted[i] = entry
	}
	return boosted
}

// worldPick is an item of a pool and how often it's drawn.
type worldPick struct{ id, weight uint32 }

// the pools (item_data_statistics), weighted by what the Gear Lab
// (equip_upgrade_data material_consume, all 289 upgrades) and gold gear's
// enhancement (the commander's 79 gold gear to +10/+13) take
var (
	worldPoolLabT3 = []worldPick{
		{18106, 1863}, // Military-Grade Electronic Components
		{18109, 1245}, // HBX Blend Gunpowder
		{18103, 1066}, // Ultra High-Purity Metals
		{18114, 1035}, // Superconductive Metals
		{18116, 731},  // Corrosion-Resistant Alloys
		{18112, 182},  // High-Durability Elastomers
	}
	worldPoolLabT2 = []worldPick{
		{18105, 1469}, // Industrial-Grade Electronic Components
		{18102, 1236}, // Specially Smelted Metals
		{18108, 1171}, // Poudre B Gunpowder
		{18111, 930},  // Synthetic Elastic Materials
		{18113, 387},  // Conductive Metals
		{18115, 334},  // Lightweight Alloys
	}
	worldPoolPlanSR   = []worldPick{{18117, 320}, {18123, 236}, {18121, 125}, {18119, 96}} // Main Gun, Aircraft, Anti-Air, Torpedo
	worldPoolPlanUR   = []worldPick{{18120, 45}, {18118, 29}, {18122, 18}, {18124, 9}}     // Torpedo, Main Gun, Anti-Air, Aircraft
	worldPoolReportT2 = []worldPick{{18126, 1}}                                            // T2 Ordnance Testing Report
	worldPoolReportT3 = []worldPick{{18127, 1}}                                            // T3 Ordnance Testing Report
	worldPoolPartsT4  = []worldPick{{17014, 30}, {17044, 30}, {17024, 15}, {17004, 13}, {17034, 12}}
	worldPoolPartsT3  = []worldPick{{17013, 30}, {17043, 30}, {17023, 15}, {17003, 13}, {17033, 12}}
	worldPoolProto    = []worldPick{{17990, 1}} // Prototype Gear Upgrade Part (SR or below, the last levels)
	worldPoolSpecial  = []worldPick{{17991, 1}} // Specialized Gear Upgrade Part (UR or below)
)

// worldBundleEntry is n draws from a pool with a chance (in 1/100, 100
// always); byHazard multiplies n by the corrosion's factor; lab tells
// lab_scale from parts_scale.
type worldBundleEntry struct {
	pool     []worldPick
	n        float64
	chance   uint32
	byHazard bool
	lab      bool
}

func lab(pool []worldPick, n float64, chance uint32, byHazard bool) worldBundleEntry {
	return worldBundleEntry{pool, n, chance, byHazard, true}
}

func parts(pool []worldPick, n float64, chance uint32, byHazard bool) worldBundleEntry {
	return worldBundleEntry{pool, n, chance, byHazard, false}
}

// what each source adds
var (
	worldBundleFleet = []worldBundleEntry{
		lab(worldPoolLabT3, 4, 100, true), lab(worldPoolLabT2, 3, 100, true),
		lab(worldPoolPlanSR, 1, 50, false), lab(worldPoolPlanUR, 1, 10, false),
		lab(worldPoolReportT2, 1, 30, false), lab(worldPoolReportT3, 1, 5, false),
		parts(worldPoolPartsT4, 2, 100, true), parts(worldPoolPartsT3, 3, 100, true),
		parts(worldPoolProto, 1, 100, false), parts(worldPoolSpecial, 1, 15, false),
	}
	worldBundleElite = []worldBundleEntry{
		lab(worldPoolLabT3, 8, 100, true), lab(worldPoolLabT2, 6, 100, true),
		lab(worldPoolPlanSR, 1, 100, false), lab(worldPoolPlanUR, 1, 30, false),
		lab(worldPoolReportT2, 1, 60, false), lab(worldPoolReportT3, 1, 20, false),
		parts(worldPoolPartsT4, 4, 100, true), parts(worldPoolPartsT3, 6, 100, true),
		parts(worldPoolProto, 2, 100, false), parts(worldPoolSpecial, 1, 40, false),
	}
	worldBundleBossPhase = []worldBundleEntry{
		lab(worldPoolLabT3, 15, 100, true), lab(worldPoolLabT2, 10, 100, true),
		lab(worldPoolPlanSR, 2, 100, false), lab(worldPoolPlanUR, 1, 100, false),
		lab(worldPoolReportT2, 2, 100, false), lab(worldPoolReportT3, 1, 100, false),
		parts(worldPoolPartsT4, 10, 100, true), parts(worldPoolPartsT3, 10, 100, true),
		parts(worldPoolProto, 4, 100, false), parts(worldPoolSpecial, 2, 100, false),
	}
	worldBundleBossDeath = []worldBundleEntry{
		lab(worldPoolLabT3, 30, 100, true), lab(worldPoolLabT2, 20, 100, true),
		lab(worldPoolPlanSR, 4, 100, false), lab(worldPoolPlanUR, 2, 100, false),
		lab(worldPoolReportT2, 3, 100, false), lab(worldPoolReportT3, 2, 100, false),
		parts(worldPoolPartsT4, 20, 100, true), parts(worldPoolPartsT3, 20, 100, true),
		parts(worldPoolProto, 8, 100, false), parts(worldPoolSpecial, 4, 100, false),
	}
	worldBundleNode = []worldBundleEntry{
		lab(worldPoolLabT3, 2, 100, true), lab(worldPoolLabT2, 2, 100, true),
		lab(worldPoolPlanSR, 1, 20, false),
		parts(worldPoolPartsT4, 1, 100, true), parts(worldPoolPartsT3, 2, 100, true),
		parts(worldPoolProto, 1, 30, false),
	}
	worldBundleStronghold = []worldBundleEntry{
		lab(worldPoolLabT3, 15, 100, true), lab(worldPoolLabT2, 10, 100, true),
		lab(worldPoolPlanSR, 2, 100, false), lab(worldPoolPlanUR, 1, 50, false),
		lab(worldPoolReportT2, 1, 100, false), lab(worldPoolReportT3, 1, 30, false),
		parts(worldPoolPartsT4, 8, 100, true), parts(worldPoolPartsT3, 10, 100, true),
		parts(worldPoolProto, 3, 100, false), parts(worldPoolSpecial, 1, 50, false),
	}
	worldBundleSearch = []worldBundleEntry{
		lab(worldPoolLabT3, 1, 100, true), lab(worldPoolLabT2, 1, 100, true),
		parts(worldPoolPartsT4, 1, 100, false), parts(worldPoolPartsT3, 2, 100, false),
	}
	worldBundleSearchRare = []worldBundleEntry{
		lab(worldPoolLabT3, 3, 100, true), lab(worldPoolPlanSR, 1, 50, false), lab(worldPoolPlanUR, 1, 15, false),
		parts(worldPoolPartsT4, 2, 100, false), parts(worldPoolPartsT3, 2, 100, false),
		parts(worldPoolProto, 1, 100, false), parts(worldPoolSpecial, 1, 20, false),
	}
	worldBundleSector = []worldBundleEntry{
		lab(worldPoolLabT3, 5, 100, true), lab(worldPoolLabT2, 4, 100, true),
		lab(worldPoolPlanSR, 1, 100, false),
		parts(worldPoolPartsT4, 3, 100, true), parts(worldPoolPartsT3, 5, 100, true),
		parts(worldPoolProto, 1, 100, false),
	}
)

// worldBundleDrops draws a bundle into drops for a zone of difficulty.
func worldBundleDrops(rng *rand.Rand, drops []*protobuf.DROPINFO, bundle []worldBundleEntry, difficulty uint32) []*protobuf.DROPINFO {
	config := worldLootPlus()
	if !config.on {
		return drops
	}
	factor := float64(2+worldHazard(difficulty)) / 2
	for _, entry := range bundle {
		scale := config.partsScale
		if entry.lab {
			if !config.labMaterials {
				continue
			}
			scale = config.labScale
		} else if !config.gearParts {
			continue
		}
		if entry.chance < worldLootPercent && rng.Uint32N(worldLootPercent) >= entry.chance {
			continue
		}
		n := entry.n * scale
		if entry.byHazard {
			n *= factor
		}
		total := uint32(0)
		for _, pick := range entry.pool {
			total += pick.weight
		}
		for range uint32(math.Round(n)) {
			draw := rng.Uint32N(total)
			for _, pick := range entry.pool {
				if draw < pick.weight {
					drops = mergeDrop(drops, dropTypeItem, pick.id, 1)
					break
				}
				draw -= pick.weight
			}
		}
	}
	return drops
}

// worldBattlePartsPlus adds a won battle's bundle to its loot: an elite's
// (a Promoted "Pawn", types 98 / 99) or a fleet's, the story's enemies
// included; none for the bosses fought over phases (worldBossPartsPlus)
// nor the battles whose loot is their events' (worldBattleOwnLoot).
func worldBattlePartsPlus(rng *rand.Rand, drops []*protobuf.DROPINFO, m *worldMap, enemy, difficulty uint32) []*protobuf.DROPINFO {
	if !worldBattleOwnLoot(m, enemy) {
		return drops
	}
	switch worldEnemyKind(enemy, difficulty) {
	case worldEnemyBoss:
		return drops
	case worldEnemyPromoted:
		return worldBundleDrops(rng, drops, worldBundleElite, difficulty)
	}
	return worldBundleDrops(rng, drops, worldBundleFleet, difficulty)
}

// worldBossPartsPlus adds each hp phase crossed its bundle, the death (hp 0)
// the bigger one.
func worldBossPartsPlus(rng *rand.Rand, phases []*protobuf.HPDROPINFO, difficulty uint32) []*protobuf.HPDROPINFO {
	for _, phase := range phases {
		bundle := worldBundleBossPhase
		if phase.GetHp() == 0 {
			bundle = worldBundleBossDeath
		}
		phase.DropInfo = worldBundleDrops(rng, phase.DropInfo, bundle, difficulty)
	}
	return phases
}

// worldEventPartsPlus adds an event drop's bundle when it gives something (a
// node, a crate, a zone's control reward, a Stronghold's rewards): the
// Strongholds' and the control reward the bigger ones.
func worldEventPartsPlus(rng *rand.Rand, drops []*protobuf.DROPINFO, drop, difficulty uint32) []*protobuf.DROPINFO {
	if len(drops) == 0 {
		return drops
	}
	source, ok := worldDropSources[drop]
	if ok {
		difficulty = source.difficulty
	}
	switch source.branch {
	case worldBranchStronghold, worldBranchReinforce, worldBranchFinal, worldBranchRetake:
		return worldBundleDrops(rng, drops, worldBundleStronghold, difficulty)
	case worldBranchControl, worldBranchRally, worldBranchRare, worldBranchRareCrate:
		return worldBundleDrops(rng, drops, worldBundleElite, difficulty)
	}
	return worldBundleDrops(rng, drops, worldBundleNode, difficulty)
}

// worldSearchPartsPlus adds a meowfficer search's bundles, by the nodes it
// reached (step 3 the rare ones).
func worldSearchPartsPlus(rng *rand.Rand, drops []*protobuf.DROPINFO, nodes []uint32, difficulty uint32) []*protobuf.DROPINFO {
	for _, id := range nodes {
		bundle := worldBundleSearch
		if worldCatSearchNodes[id].Step >= 3 {
			bundle = worldBundleSearchRare
		}
		drops = worldBundleDrops(rng, drops, bundle, difficulty)
	}
	return drops
}

// worldSectorPartsPlus adds a delegated sector's bundle (handover).
func worldSectorPartsPlus(rng *rand.Rand, drops []*protobuf.DROPINFO, hazard uint32) []*protobuf.DROPINFO {
	return worldBundleDrops(rng, drops, worldBundleSector, hazard)
}

// The layer comes in through the engine's extension points.
func init() {
	worldLootExt = boostWorldLoot
	worldBattleDropsExt = worldBattlePartsPlus
	worldBossDropsExt = worldBossPartsPlus
	worldEventDropsExt = worldEventPartsPlus
	worldSearchDropsExt = worldSearchPartsPlus
	worldSectorDropsExt = worldSectorPartsPlus
}
