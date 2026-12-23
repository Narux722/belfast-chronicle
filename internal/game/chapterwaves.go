package game

// The campaign maps' reinforcements and what a sortie remembers beside its
// cells.
//
// Waves [W JP: 効率的な海域攻略 § 4, 6 and its per-stage tables, which give
// enemy_refresh as "初期配置, 1戦目後, 2戦目後…"; W EN: Chapter 15 notes]: the
// number of escort fleets placed at the start and after the n-th battle is
// fixed per map: wave n of enemy_refresh/elite_refresh comes after the n-th
// battle won against a fleet the map placed (an escort, an elite, a Siren
// fleet), whether or not the earlier waves are cleared. An ambush doesn't
// count ("待ち伏せ艦隊を倒した時とは違い…戦闘回数にカウントされ"). Before,
// wave n waited until no enemy of wave n - 1 was left standing.
//
// A wave the map can't hold (elite_refresh 1 on the 48 stages without an
// elite cell, 4-1 to 8-4 among them) is placed as far as it goes and counts
// as placed: before, the elite it couldn't place made the next call place
// wave 0 again.
//
// The missile [W JP: アップデート履歴 2022-01-27, the official notes]: it hurts
// every enemy fleet in the 3×3 around the cell it lands on, each fleet once,
// never a boss.
//
// The sortie's waves placed, battles counted and fleets the missile hit are
// kept in its ambushed list (the server's own column, never sent) as pairs
// whose row is past any grid row.

import (
	"slices"

	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	markWaves    = 1 << 16 // [markWaves, waves placed]
	markBattles  = markWaves + 1
	markAmbushes = markWaves + 10 // [markAmbushes, ambushes won]
	markMissiled = 1 << 17 // [markMissiled | row, column]: a fleet the missile hit
)

// marker is the value stored under row, if any.
func (session *chapterSession) marker(row uint32) (uint32, bool) {
	for _, pair := range session.ambushed {
		if pair[0] == row {
			return pair[1], true
		}
	}
	return 0, false
}

func (session *chapterSession) setMarker(row, value uint32) {
	for i, pair := range session.ambushed {
		if pair[0] == row {
			session.ambushed[i][1] = value
			return
		}
	}
	session.ambushed = append(session.ambushed, [2]uint32{row, value})
}

// mapFleetBattles are the battles won against fleets the map placed. A
// sortie of before this counter is counted from its cells: the defeated
// escorts and elites, and the Siren fleets.
func (session *chapterSession) mapFleetBattles() uint32 {
	if n, ok := session.marker(markBattles); ok {
		return n
	}
	n := uint32(0)
	for _, grid := range session.template.grids {
		if grid.kind != gridEnemy && grid.kind != gridElite {
			continue
		}
		if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachEnemy && cell.GetItemFlag() == cellFlagDisabled {
			n++
		}
	}
	for _, champion := range session.info.GetAiList() {
		if champion.GetItemFlag() == cellFlagDisabled {
			n++
		}
	}
	return n
}

// battlesForBoss are the battles won that count for the boss to come out: all
// but the ambushes' [W EN: Combat § Encounters: they contribute neither to the
// star of sinking fleets nor to "the required fleets to spawn the boss"].
// kill_count has them too, as the client's own count does (writeBack,
// defeatEnemies).
func (session *chapterSession) battlesForBoss() uint32 {
	ambushes, _ := session.marker(markAmbushes)
	return session.info.GetKillCount() - min(ambushes, session.info.GetKillCount())
}

// mapFleetBattleWon counts a won battle on cell for the waves: an escort, an
// elite or a Siren fleet, not an ambush nor a boss.
func (session *chapterSession) mapFleetBattleWon(cell *protobuf.CHAPTERCELLINFO_P13) {
	if cell.GetItemType() == attachAmbush {
		ambushes, _ := session.marker(markAmbushes)
		session.setMarker(markAmbushes, ambushes+1)
		return
	}
	if cell.GetItemType() != attachEnemy && cell.GetItemType() != attachChampion || earlierBoss(cell) {
		return
	}
	session.setMarker(markBattles, session.mapFleetBattles()+1)
}

// waveSize is what wave holds that the map can place: its escorts, and its
// elites when the stage has elites to draw and elite cells to put them on.
func (session *chapterSession) waveSize(wave int) uint32 {
	template := session.template
	if len(template.groupWaves) > 0 { // chaptergroups.go
		size := 0
		for _, group := range template.groupWaves[wave] {
			size += group.count
		}
		return uint32(size)
	}
	size := uint32(template.escortsOf(wave))
	if wave < len(template.eliteRefresh) && len(template.elites) > 0 && slices.ContainsFunc(template.grids, func(grid chapterGrid) bool { return grid.kind == gridElite }) {
		size += uint32(max(template.eliteRefresh[wave], 0))
	}
	return size
}

// startWaves notes, on a sortie just laid out (newChapter), that wave 0 is on
// the map and no battle is counted yet, and puts the stage's events there.
func (session *chapterSession) startWaves() {
	if session.template.waves() > 0 {
		session.setMarker(markWaves, 1)
	}
	session.setMarker(markBattles, 0)
	session.openEvents() // the stage's events (chapterevents.go)
}

// wavesPlaced are the waves on the map. A sortie of before this counter
// tells them as Chapter:getWaveCount does: the enemies placed against the
// running sum of the waves.
func (session *chapterSession) wavesPlaced() int {
	if n, ok := session.marker(markWaves); ok {
		return int(n)
	}
	placed := uint32(0)
	for _, grid := range session.template.grids {
		if grid.kind != gridEnemy && grid.kind != gridElite {
			continue
		}
		if cell := session.cell(grid.row, grid.column); cell != nil && cell.GetItemType() == attachEnemy {
			placed++
		}
	}
	if placed == 0 {
		// nothing on the map yet: a first wave without enemies (Siren fleets
		// only) still has to come
		return 0
	}
	waves, total := 0, uint32(0)
	for wave := range session.template.waves() {
		total += session.waveSize(wave)
		if total > placed {
			break
		}
		waves = wave + 1
	}
	return waves
}

// missiled is whether the missile hit the fleet on cell already.
func (session *chapterSession) missiled(cell *protobuf.CHAPTERCELLINFO_P13) bool {
	key := [2]uint32{markMissiled | cell.GetPos().GetRow(), cell.GetPos().GetColumn()}
	for _, pair := range session.ambushed {
		if pair == key {
			return true
		}
	}
	return false
}

func (session *chapterSession) setMissiled(cell *protobuf.CHAPTERCELLINFO_P13) {
	session.ambushed = append(session.ambushed, [2]uint32{markMissiled | cell.GetPos().GetRow(), cell.GetPos().GetColumn()})
}
