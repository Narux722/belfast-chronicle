package game

// The stages whose enemies come by groups of cells.
//
// Three campaign stages have enemy_refresh, elite_refresh and ai_refresh [0]:
// their rows don't say how many fleets stand on the map, nor on which cells
// (16-3 and 16-4 have no enemy cell in grids either).
//
//   - 14-4 (1404) is chapter_group_refresh's only stage: grids_group_list are
//     its groups of cells and enemy_refresh, by group, how many fleets come
//     out on them in each wave [client: model/vo/chapterleveldata.lua
//     getWaveCount sums enemy_refresh[group][wave] over the groups]: 2, 3, 2,
//     2, 1 and 1, each on a group of its own, the wiki's MobSpawnOrder [W EN:
//     14-4]. The waves come as every other stage's (chapterwaves.go), what
//     comes out is drawn from expedition_id_weight_list.
//   - 16-3 and 16-4 (1603, 1604): no table of the client has their fleets.
//     Where they stand is the wiki's (map_spawns.json, with its sources).
//     Inferred: that all of them are on the map from the start, in both modes.
//     It is what makes the published numbers true: the boss's cell is 5
//     battles away on 16-3 and 4 on 16-4 because of the fleets in the way [W
//     EN: Chapter 16 § Fog of War], the battles their Clearing Mode asks for,
//     the ones chapter_auto_statistics' oil_limit pays (320 and 276: 5 and 4
//     capped battles and the boss) and the ones the client's auto search takes
//     on 16-4, whose order of targets has a tie break of its own [client:
//     view/level/levelstageview.lua TryAutoFight]. Inferred too: 16-4 has 14
//     battles to clear [W CN: 16-4] on 13 known cells, the last fleet comes
//     when no other is left, on one of them.
//
// Chapters 14 and 15 have fleets on cells of their own when the stage opens,
// out of the waves (map_spawns.json, with its sources): 14-3's and 14-4's
// special spawn, which Clearing Mode doesn't have, and on every stage of 15
// the Large Reconnaissance Fleets that guard the way and the Special Aviation
// Fleets, which Clearing Mode changes for a Large Air Formation.

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// spawnGroup is a group of cells and how many enemy fleets come out on it.
type spawnGroup struct {
	cells [][2]uint32
	count int
}

// chapterGroupWaves are chapter_group_refresh's stages: the groups each wave
// comes out on. None in a region without the table.
var chapterGroupWaves = sync.OnceValue(func() map[uint32][][]spawnGroup {
	var rows map[uint32]struct {
		Cells   [][][2]uint32 `json:"grids_group_list"`
		Refresh [][]int       `json:"enemy_refresh"` // by group, by wave
	}
	if _, err := gamedata.Feature(gamedata.Load("chapter_group_refresh", &rows)); err != nil {
		logger.WithFields("Chapter").Warn("chapter_group_refresh: " + err.Error())
		return nil
	}
	stages := make(map[uint32][][]spawnGroup, len(rows))
	for id, row := range rows {
		var waves [][]spawnGroup
		for group, counts := range row.Refresh {
			for wave, count := range counts {
				for len(waves) <= wave {
					waves = append(waves, nil)
				}
				if count > 0 && group < len(row.Cells) {
					waves[wave] = append(waves[wave], spawnGroup{cells: row.Cells[group], count: count})
				}
			}
		}
		stages[id] = waves
	}
	return stages
})

const mapSpawnsFile = "map_spawns.json"

// mapSpawn is a map_spawns.json stage: the cells its fleets stand on and how
// many they are; the ones there when it opens, [row, column, expedition,
// expedition in Clearing Mode (0: none)]; and its bosses' cells
// (chapterbosses.go).
type mapSpawn struct {
	Cells   [][2]uint32 `json:"cells"`
	Fleets  int         `json:"fleets"`
	Special [][4]uint32 `json:"special"`
	Bosses  [][2]uint32 `json:"bosses"`
}

var mapSpawns = sync.OnceValue(func() map[uint32]mapSpawn {
	raw, err := gamedata.ServerFile(mapSpawnsFile)
	if err == nil && raw == nil {
		return nil // the region has none
	}
	var file struct {
		Stages map[uint32]mapSpawn `json:"stages"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &file)
	}
	if err != nil {
		logger.WithFields("Chapter").Warn(mapSpawnsFile + ": " + err.Error())
	}
	return file.Stages
})

// readSpawns fills the groups of cells a stage's enemies come out on, and
// the fleets of its own.
func (template *chapterTemplate) readSpawns() {
	template.groupWaves = chapterGroupWaves()[template.id]
	spawn := mapSpawns()[template.id]
	template.special = spawn.Special
	template.stageBosses = multiStageBosses()[template.id]
	if len(spawn.Cells) > 0 {
		first := min(spawn.Fleets, len(spawn.Cells))
		template.groupWaves = [][]spawnGroup{{{cells: spawn.Cells, count: first}}}
		template.lastFleets = spawnGroup{cells: spawn.Cells, count: spawn.Fleets - first}
	}
}

// clearingSpecial are the fleets a stage opens with as Clearing Mode has
// them.
func clearingSpecial(special [][4]uint32) [][4]uint32 {
	var list [][4]uint32
	for _, fleet := range special {
		if fleet[3] != 0 {
			list = append(list, [4]uint32{fleet[0], fleet[1], fleet[3], fleet[3]})
		}
	}
	return list
}

// waves are how many waves of enemies the stage has: enemy_refresh's, or up
// to the last one that brings an elite or a Siren fleet when those come later
// (the Dreamwaker's Butterfly stage of the event of that name: a fleet, an
// elite and a Siren fleet, one wave each [W EN: its MobSpawnOrder 1,
// EliteSpawnOrder 0, 1 and SirenSpawnOrder 0, 0, 1]).
func (template *chapterTemplate) waves() int {
	if len(template.groupWaves) > 0 {
		return len(template.groupWaves)
	}
	waves := len(template.enemyRefresh)
	for _, refresh := range [][]int{template.eliteRefresh, template.aiRefresh} {
		for wave, count := range refresh {
			if count > 0 {
				waves = max(waves, wave+1)
			}
		}
	}
	return waves
}

// escortsOf are how many common fleets wave brings.
func (template *chapterTemplate) escortsOf(wave int) int {
	if wave >= len(template.enemyRefresh) {
		return 0
	}
	return max(template.enemyRefresh[wave], 0)
}

// placeGroup puts group's fleets on its cells, as far as the free ones go:
// no fleet on them, empty or with a wreck.
func (session *chapterSession) placeGroup(group spawnGroup) []*protobuf.CHAPTERCELLINFO_P13 {
	var free []*protobuf.CHAPTERCELLINFO_P13
	for _, at := range group.cells {
		cell := session.cell(at[0], at[1])
		if cell == nil || session.occupied(at[0], at[1]) {
			continue
		}
		if cell.GetItemType() == attachNone || cell.GetItemType() == attachEnemy && cell.GetItemFlag() == cellFlagDisabled {
			free = append(free, cell)
		}
	}
	rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	enemies := session.template.enemies
	placed := free[:min(group.count, len(free))]
	for _, cell := range placed {
		expedition := uint32(0)
		if pick := weightedPick(rand.Uint32N, enemies, func(enemy weightedExpedition) uint32 { return enemy.weight }); pick >= 0 {
			expedition = enemies[pick].id
		}
		setCell(cell, attachEnemy, expedition, cellFlagActive)
	}
	return placed
}

// placeGroupWave is placeWave on a stage whose waves come by groups.
func (session *chapterSession) placeGroupWave(wave int) []*protobuf.CHAPTERCELLINFO_P13 {
	var cells []*protobuf.CHAPTERCELLINFO_P13
	for _, group := range session.template.groupWaves[wave] {
		cells = append(cells, session.placeGroup(group)...)
	}
	if wave > 0 { // the first ones come when the map is laid out (newChapter)
		cells = append(cells, session.spawnBoxes(wave)...)
	}
	return cells
}

// placeSpecial puts the stage's own fleets on the map that opens.
func (session *chapterSession) placeSpecial() {
	for _, fleet := range session.template.special {
		if cell := session.cell(fleet[0], fleet[1]); cell != nil {
			setCell(cell, attachEnemy, fleet[2], cellFlagActive)
		}
	}
	session.updateAirSupport()
}

// statusEnemyAirSupport is the chapter_status_effect of the Enemy Air Support
// (strategy 94).
const statusEnemyAirSupport = 101

// updateAirSupport keeps the enemy's air support status on the sortie while
// one of its Special Aviation Fleets stands [W EN: Chapter 15 § Special
// Aviation Fleet: extra planes in every battle, until all of them are down],
// and tells what changed. They are the fleets Clearing Mode changes for
// others.
func (session *chapterSession) updateAirSupport() (added, removed []uint32) {
	standing := slices.ContainsFunc(session.template.special, func(fleet [4]uint32) bool {
		return fleet[3] != 0 && fleet[3] != fleet[2] && slices.ContainsFunc(session.info.GetCellList(), func(cell *protobuf.CHAPTERCELLINFO_P13) bool {
			return cell.GetItemType() == attachEnemy && cell.GetItemId() == fleet[2] && cell.GetItemFlag() != cellFlagDisabled
		})
	})
	at := slices.Index(session.info.GetExtraFlagList(), statusEnemyAirSupport)
	switch {
	case standing && at < 0:
		session.info.ExtraFlagList = append(session.info.ExtraFlagList, statusEnemyAirSupport)
		return []uint32{statusEnemyAirSupport}, nil
	case !standing && at >= 0:
		session.info.ExtraFlagList = slices.Delete(session.info.ExtraFlagList, at, at+1)
		return nil, []uint32{statusEnemyAirSupport}
	}
	return nil, nil
}

// escortsLeft is whether an escort fleet still stands, on any cell.
func (session *chapterSession) escortsLeft() bool {
	return session.championsLeft() > 0 || slices.ContainsFunc(session.info.GetCellList(), func(cell *protobuf.CHAPTERCELLINFO_P13) bool {
		return cell.GetItemType() == attachEnemy && cell.GetItemFlag() != cellFlagDisabled
	})
}

// placeLastFleets brings the fleets that had no cell to stand on when their
// wave came, once no escort is left: they count as one wave more.
func (session *chapterSession) placeLastFleets() []*protobuf.CHAPTERCELLINFO_P13 {
	waves := session.template.waves()
	if session.template.lastFleets.count <= 0 || session.wavesPlaced() > waves {
		return nil
	}
	session.setMarker(markWaves, uint32(waves)+1)
	return session.placeGroup(session.template.lastFleets)
}
