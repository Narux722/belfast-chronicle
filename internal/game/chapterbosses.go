package game

// The stages with several bosses, one after another (15-3 and 15-4).
//
// Their boss_expedition_id is empty and their grids have no boss cell: the
// bosses are chapter_model_multistageboss's, in order, with how many battles
// each takes since the one before went down (boss_refresh: 3 and 2; 3, 2 and
// 1). Where each stands is the wikis' (map_spawns.json) [W EN: 15-3, 15-4
// node maps and BossBattleReq "3, 6" and "3, 6, 8", the bosses' own battles
// counted; W CN: BOSS位置, 旗舰几战刷新 3、2 and 3、2、1].
//
//   - Only the last one is the stage's boss (AttachBoss): beating one of
//     those wins the sortie (win_condition 1 [client: model/vo/
//     chapterleveldata.lua CheckChapterWin]). The ones before are enemies
//     (AttachEnemy) whose expedition is a boss's, type 94: the client treats
//     them as bosses on the map (ChapterConst.IsBossCell) and as escorts for
//     the stars (writeBack), and plays their retreat (BossRetreatBar).
//   - A boss that goes down brings as many fleets as battles the next one
//     takes [W EN: Chapter 15 § Multiple Bosses: "always spawns two more mob
//     fleets", then "one more"], with which the stages have the 11 and 14
//     battles the CN wiki counts.
//   - The next boss waits those battles from then on ("after defeating the
//     first boss, two more mob fleets are required").
//   - An escort pushed onto a boss's cell makes it come out nearby [W EN:
//     Chapter 15 § Tactical Isolation]: the nearest free cell.
//
//   - The fleet that beats one before the last gets guild_buff (the strategy
//     96, Data Analyzed: 30% less damage dealt and 30% more taken against the
//     next boss), and the fleet that goes next loses it [client: writeBack].
//     The client puts it on by itself; the server keeps it in the fleet's
//     strategy_ids, for a login in the middle of the sortie.

import (
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	markBosses   = markWaves + 2 // [markBosses, bosses that came out]
	markFallen   = markWaves + 3 // [markFallen, the ones down whose fleets came]
	markFallenAt = markWaves + 4 // [markFallenAt, battles won when the last of them fell]
)

// stageBoss is one of a stage's bosses: what it is, how many battles it
// takes since the one before went down and its cell.
type stageBoss struct {
	expedition, battles uint32
	cell                [2]uint32
}

var multiStageBosses = sync.OnceValue(func() map[uint32][]stageBoss {
	var rows map[uint32]struct {
		Expeditions []uint32 `json:"boss_expedition_id"`
		Refresh     []uint32 `json:"boss_refresh"`
	}
	if _, err := gamedata.Feature(gamedata.Load("chapter_model_multistageboss", &rows)); err != nil {
		logger.WithFields("Chapter").Warn("chapter_model_multistageboss: " + err.Error())
		return nil
	}
	stages := make(map[uint32][]stageBoss, len(rows))
	for id, row := range rows {
		cells := mapSpawns()[id].Bosses
		for i, expedition := range row.Expeditions {
			if i < len(row.Refresh) && i < len(cells) {
				stages[id] = append(stages[id], stageBoss{expedition: expedition, battles: row.Refresh[i], cell: cells[i]})
			}
		}
	}
	return stages
})

// bossDebuffs are the strategies a boss before the last leaves on the fleet that
// beats it (chapter_model_multistageboss guild_buff), by stage.
var bossDebuffs = sync.OnceValue(func() map[uint32][]uint32 {
	var rows map[uint32]struct {
		GuildBuff []uint32 `json:"guild_buff"`
	}
	if _, err := gamedata.Feature(gamedata.Load("chapter_model_multistageboss", &rows)); err != nil {
		return nil // multiStageBosses says so
	}
	debuffs := make(map[uint32][]uint32, len(rows))
	for id, row := range rows {
		debuffs[id] = row.GuildBuff
	}
	return debuffs
})

// debuffFleet leaves a beaten boss's debuffs on the fleet that beat it, and
// takes them off the next surface fleet still afloat (getNextValidIndex).
func (session *chapterSession) debuffFleet(group *protobuf.GROUPINCHAPTER_P13, cell *protobuf.CHAPTERCELLINFO_P13) {
	debuffs := bossDebuffs()[session.template.id]
	if len(debuffs) == 0 || !earlierBoss(cell) || session.info.GetLoopFlag() == 1 {
		return
	}
	for _, id := range debuffs {
		if !slices.Contains(group.StrategyIds, id) {
			group.StrategyIds = append(group.StrategyIds, id)
		}
	}
	fleets := session.info.GetMainGroupList()
	for i, at := 1, slices.Index(fleets, group); at >= 0 && i < len(fleets); i++ {
		next := fleets[(at+i)%len(fleets)]
		if !slices.ContainsFunc(next.GetShipList(), func(ship *protobuf.SHIPINCHAPTER_P13) bool { return ship.GetHpRant() > 0 }) {
			continue
		}
		next.StrategyIds = slices.DeleteFunc(next.StrategyIds, func(id uint32) bool { return slices.Contains(debuffs, id) })
		return
	}
}

// earlierBoss is whether cell holds one of a stage's bosses before the last:
// an enemy with a boss's expedition.
func earlierBoss(cell *protobuf.CHAPTERCELLINFO_P13) bool {
	return cell.GetItemType() == attachEnemy && expeditionTemplates[cell.GetItemId()].isBoss()
}

// bossesOut are how many of the stage's bosses came out, and whether the last
// that did still stands.
func (session *chapterSession) bossesOut() (out int, standing bool) {
	n, _ := session.marker(markBosses)
	return int(n), slices.ContainsFunc(session.info.GetCellList(), func(cell *protobuf.CHAPTERCELLINFO_P13) bool {
		return cell.GetItemFlag() != cellFlagDisabled && (cell.GetItemType() == attachBoss || earlierBoss(cell))
	})
}

// followingBoss is, once the boss that came out last goes down, the fleets it
// brings on the enemies' free cells: as many as battles the next one takes,
// which count from here.
func (session *chapterSession) followingBoss() []*protobuf.CHAPTERCELLINFO_P13 {
	bosses := session.template.stageBosses
	out, standing := session.bossesOut()
	if out == 0 || out >= len(bosses) || standing {
		return nil
	}
	if fallen, _ := session.marker(markFallen); fallen == uint32(out) {
		return nil // its fleets came already
	}
	session.setMarker(markFallen, uint32(out))
	session.setMarker(markFallenAt, session.battlesForBoss())
	var cells [][2]uint32
	for _, grid := range session.template.grids {
		if grid.kind == gridEnemy {
			cells = append(cells, [2]uint32{grid.row, grid.column})
		}
	}
	return session.placeGroup(spawnGroup{cells: cells, count: int(bosses[out].battles)})
}

// spawnStageBoss is spawnBoss on a stage with several: the next one, once the
// one before is down and its battles are won.
func (session *chapterSession) spawnStageBoss() *protobuf.CHAPTERCELLINFO_P13 {
	bosses := session.template.stageBosses
	out, standing := session.bossesOut()
	fallen, _ := session.marker(markFallen)
	if standing || out >= len(bosses) || fallen != uint32(out) {
		return nil
	}
	if since, _ := session.marker(markFallenAt); session.battlesForBoss() < since+bosses[out].battles {
		return nil
	}
	cell := session.nearestFree(bosses[out].cell)
	if cell == nil {
		return nil
	}
	kind := uint32(attachEnemy)
	if out == len(bosses)-1 {
		kind = attachBoss
	}
	setCell(cell, kind, bosses[out].expedition, cellFlagActive)
	session.setMarker(markBosses, uint32(out)+1)
	return cell
}

// bossComesOut is the cell a stage's boss comes out on: one of its boss cells
// with nobody there, drawn, whatever wreck it has (the SP of Effulgence Before
// Eclipse has one of its fleets on the boss's only cell). With a fleet of the
// player's waiting on every one, it comes out on one of them all the same [W
// JP: 俗語集, 穴熊: moving the fleet for the boss onto the cell it comes out on
// beforehand is how to keep the way to it from closing]; and with an enemy on
// them, nearby [W EN: Chapters 15 and 16 § Tactical Isolation].
func (session *chapterSession) bossComesOut() *protobuf.CHAPTERCELLINFO_P13 {
	var free, waited, taken []*protobuf.CHAPTERCELLINFO_P13
	for _, grid := range session.template.grids {
		cell := session.cell(grid.row, grid.column)
		switch {
		case grid.kind != gridBoss || cell == nil:
		case session.enemyAt(grid.row, grid.column) != nil:
			taken = append(taken, cell)
		case session.occupied(grid.row, grid.column):
			waited = append(waited, cell)
		default:
			free = append(free, cell)
		}
	}
	for _, cells := range [][]*protobuf.CHAPTERCELLINFO_P13{free, waited} {
		if len(cells) > 0 {
			return cells[rand.IntN(len(cells))]
		}
	}
	if len(taken) == 0 {
		return nil
	}
	at := taken[rand.IntN(len(taken))].GetPos()
	return session.nearestFree([2]uint32{at.GetRow(), at.GetColumn()})
}

// nearestFree is the walkable cell nearest to at, itself the first, that
// nothing holds: neither a fleet, an enemy nor a box.
func (session *chapterSession) nearestFree(at [2]uint32) *protobuf.CHAPTERCELLINFO_P13 {
	var nearest *protobuf.CHAPTERCELLINFO_P13
	least := uint32(0)
	for _, grid := range session.template.grids {
		cell := session.cell(grid.row, grid.column)
		if !grid.walkable || cell == nil || session.occupied(grid.row, grid.column) || session.champion(grid.row, grid.column) != nil || !emptySea(cell) {
			continue
		}
		if distance := absDiff(grid.row, at[0]) + absDiff(grid.column, at[1]); nearest == nil || distance < least {
			nearest, least = cell, distance
		}
	}
	return nearest
}
