package game

// The stage whose enemies come by groups of cells: 14-4 (1404),
// chapter_group_refresh's only one. Its enemy_refresh, elite_refresh and
// ai_refresh are [0]; grids_group_list are its groups of cells and
// enemy_refresh, by group, how many fleets come out on them in each wave
// [client: model/vo/chapterleveldata.lua getWaveCount sums
// enemy_refresh[group][wave] over the groups]: 2, 3, 2, 2, 1 and 1, each on a
// group of its own, the wiki's MobSpawnOrder [W EN: 14-4]. The waves come as
// every other stage's (chapterwaves.go), what comes out is drawn from
// expedition_id_weight_list.
//
// The fleets a stage has beside its waves are its events' (chapterevents.go).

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

// mapSpawn is a map_spawns.json stage: its bosses' cells (chapterbosses.go).
type mapSpawn struct {
	Bosses [][2]uint32 `json:"bosses"`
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
// its bosses.
func (template *chapterTemplate) readSpawns() {
	template.groupWaves = chapterGroupWaves()[template.id]
	template.stageBosses = multiStageBosses()[template.id]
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

// escortsLeft is whether an escort fleet still stands, on any cell.
func (session *chapterSession) escortsLeft() bool {
	return session.championsLeft() > 0 || slices.ContainsFunc(session.info.GetCellList(), func(cell *protobuf.CHAPTERCELLINFO_P13) bool {
		return cell.GetItemType() == attachEnemy && cell.GetItemFlag() != cellFlagDisabled
	})
}
