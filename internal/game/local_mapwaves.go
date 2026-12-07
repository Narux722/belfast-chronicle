//go:build !core

package game

// Maps whose waves can't reach the boss (local, 2026-12-04, static
// audit of the rotations, A1): 17 event chapters (the SPs of h02-r07, TS1/HTS1
// of h02, TP of r07...) put fewer enemies on the map than the
// victories their boss asks for (boss_refresh): the μSP of Heart-Linking
// Harmony (1800041, r05) has one wave of 6 enemies and the boss comes at 7
// (enemy_refresh [6], boss_refresh 7; the EN wiki says the same of A Moment's
// Respite, 1750041: MobSpawnOrder 6, BossBattleReq 7). The engine places the
// Siren fleets of ai_refresh (chapterchampions.go), which make up the rest on
// most maps; on these the table has none (ai_refresh [0]) and what brings the
// last ones in the official game, no source says. Without them the map stays
// empty and the boss never comes.
//
// Here: once every wave is down and the boss still waits, the enemies it lacks
// come back on the enemy cells already cleared (drawn like the wave's,
// expedition_id_weight_list), less the Siren fleets still standing. Off, the
// map stays as the engine leaves it.
//
// data/<region>/server/map_waves.json:
//
//	{"enabled": true, "refill_until_boss": true}

import (
	"fmt"
	"math/rand/v2"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type mapWavesRules struct {
	Enabled         bool `json:"enabled"`
	RefillUntilBoss bool `json:"refill_until_boss"`
}

// mapWavesLayer is map_waves.json, nil when off (no file, enabled false or an
// error in it: logged).
var mapWavesLayer = sync.OnceValue(func() *mapWavesRules {
	raw, err := gamedata.ServerFile("map_waves.json")
	if err != nil || raw == nil {
		return nil
	}
	var config mapWavesRules
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		logger.WithFields("MapWaves").Warn(fmt.Sprintf("map_waves.json: %v (the maps keep their waves)", err))
		return nil
	}
	logger.WithFields("MapWaves").Info(fmt.Sprintf("map waves: %v (refill until the boss %v)", config.Enabled, config.RefillUntilBoss))
	if !config.Enabled {
		return nil
	}
	return &config
})

// localRefillWave are the enemies put back once every wave is down and the
// boss still waits for victories: as many as it lacks, on cleared enemy cells
// no fleet stands on. Nil when the layer is off or nothing is missing.
func (session *chapterSession) localRefillWave() []*protobuf.CHAPTERCELLINFO_P13 {
	if config := mapWavesLayer(); config == nil || !config.RefillUntilBoss {
		return nil
	}
	template := session.template
	kills := session.info.GetKillCount()
	if len(template.bosses) == 0 || len(template.enemies) == 0 || kills+uint32(session.championsLeft()) >= template.bossRefresh {
		return nil
	}
	lacking := template.bossRefresh - kills - uint32(session.championsLeft())
	for _, cell := range session.info.CellList {
		if cell.GetItemType() == attachBoss {
			return nil
		}
	}
	var cleared []*protobuf.CHAPTERCELLINFO_P13
	for _, grid := range template.grids {
		if grid.kind != gridEnemy || session.occupied(grid.row, grid.column) {
			continue
		}
		cell := session.cell(grid.row, grid.column)
		if cell == nil {
			continue
		}
		if cell.GetItemType() == attachNone || (cell.GetItemType() == attachEnemy && cell.GetItemFlag() == cellFlagDisabled) {
			cleared = append(cleared, cell)
		}
	}
	rand.Shuffle(len(cleared), func(i, j int) { cleared[i], cleared[j] = cleared[j], cleared[i] })
	var cells []*protobuf.CHAPTERCELLINFO_P13
	for i, cell := range cleared {
		if uint32(i) >= lacking {
			break
		}
		expedition := uint32(0)
		if pick := weightedPick(rand.Uint32N, template.enemies, func(enemy weightedExpedition) uint32 { return enemy.weight }); pick >= 0 {
			expedition = template.enemies[pick].id
		}
		setCell(cell, attachEnemy, expedition, cellFlagActive)
		cells = append(cells, cell)
	}
	return cells
}

// The layer comes in through the engine's extension points.
func init() {
	refillWaveExt = (*chapterSession).localRefillWave
}
