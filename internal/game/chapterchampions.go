package game

// The Siren fleets of the campaign and event maps.
//
// A chapter's grids of kind 12 hold Siren fleets (AttachChampion): the client
// reads them from CURRENTCHAPTERINFO.ai_list and SC_13105.ai_list
// (ChapterLevelData, ChapterProxy:OnBattleFinished -> mergeChampion), fights
// one like an enemy (getStageId, existEnemy) and drops it once won
// (writeBack: Iter, then RemoveChampion; a reload skips the ones with flag 1).
// Its win counts as an enemy's (writeBack's AchieveType2, the boss's
// boss_refresh).
//
// How many and when: wave n of the map brings ai_refresh[n] of them, drawn
// from ai_expedition_list, next to its enemy_refresh[n] enemies. The EN
// wiki's map pages give the same numbers wave by wave (SirenSpawnOrder, next
// to MobSpawnOrder and EliteSpawnOrder; 494 of the 499 maps it lists with a
// chapter id agree), and count them in "Defeat all (N) enemies" (A Legend
// Reenacted, 1750001: 5 mobs, 1 elite and 1 Siren, "all (7)").
//
// They chase the fleets on the map every ai_mov friendly moves
// (chapterchampionmove.go, the JP wiki's rule). Not known (no source):
// which of ai_expedition_list comes (any of them, here); a fleet of several
// battles in a row (extra_id): one battle each. A few chapter_template_loop
// rows name fleets that no EN client had (six of Iris of Light and Dark's):
// they don't come, for the client can't draw them (ChapterChampionNormal's
// expedition_data_template row).

import (
	"encoding/json"
	"math/rand/v2"
	"slices"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

const attachChampion = 12

// championRules are a chapter_template row's Siren fleets per wave
// (ai_refresh) and what they are (ai_expedition_list); none without grids of
// kind 12.
func championRules(row chapterConfig) ([]int, []uint32) {
	var refresh []int
	if json.Unmarshal(row.AIRefresh, &refresh) != nil {
		return nil, nil
	}
	champions := slices.DeleteFunc(gamedata.IDs(row.AIExpeditionList), func(id uint32) bool {
		_, known := expeditionTemplates[id]
		return !known
	})
	if len(champions) == 0 {
		return nil, nil
	}
	return refresh, champions
}

// champion is the Siren fleet standing on (row, column), nil if none or if it
// is down.
func (session *chapterSession) champion(row, column uint32) *protobuf.CHAPTERCELLINFO_P13 {
	for _, champion := range session.info.GetAiList() {
		if champion.GetPos().GetRow() == row && champion.GetPos().GetColumn() == column && champion.GetItemFlag() != cellFlagDisabled {
			return champion
		}
	}
	return nil
}

// enemyAt is what a fleet fights on (row, column): a Siren fleet, else an
// enemy cell; nil when there is nothing to fight.
func (session *chapterSession) enemyAt(row, column uint32) *protobuf.CHAPTERCELLINFO_P13 {
	if champion := session.champion(row, column); champion != nil {
		return champion
	}
	if cell := session.cell(row, column); isEnemyCell(cell) {
		return cell
	}
	return nil
}

// fleetsOnMap are the map's cells and its AI fleets: every place an enemy
// fleet is kept in.
func (session *chapterSession) fleetsOnMap() []*protobuf.CHAPTERCELLINFO_P13 {
	return slices.Concat(session.info.GetCellList(), session.info.GetAiList())
}

// fleetAt is the AI fleet standing on (row, column), or its cell.
func (session *chapterSession) fleetAt(row, column uint32) *protobuf.CHAPTERCELLINFO_P13 {
	if champion := session.champion(row, column); champion != nil {
		return champion
	}
	return session.cell(row, column)
}

// isFleetCell is whether an entry of either list is an enemy fleet that
// stands.
func isFleetCell(cell *protobuf.CHAPTERCELLINFO_P13) bool {
	return isEnemyCell(cell) || cell.GetItemType() == attachChampion && cell.GetItemFlag() != cellFlagDisabled
}

// untouchable is whether an AI fleet is one that can't be attacked: a wall for
// every fleet [client: ChapterConst.ExpeditionTypeUnTouchable, existBarrier].
func untouchable(champion *protobuf.CHAPTERCELLINFO_P13) bool {
	return champion.GetItemType() == attachChampion && expeditionTemplates[champion.GetItemId()].Type == expeditionTypeUntouchable
}

// championsLeft counts the AI fleets still standing, but for the ones nobody can
// sink.
func (session *chapterSession) championsLeft() int {
	left := 0
	for _, champion := range session.info.GetAiList() {
		if champion.GetItemFlag() != cellFlagDisabled && !untouchable(champion) {
			left++
		}
	}
	return left
}

// spawnChampions puts the Siren fleets of the waves up to wave on the map
// (all of them with the last wave of enemies), on the grids of kind 12 no
// fleet and no standing Siren fleet holds. The ones placed are kept in
// session.newChampions for SC_13105.
func (session *chapterSession) spawnChampions(wave int, last bool) {
	template := session.template
	if len(template.champions) == 0 {
		return
	}
	due := 0
	for i, count := range template.aiRefresh {
		if i <= wave || last {
			due += max(count, 0)
		}
	}
	missing := due - session.sirensBrought()
	if missing <= 0 {
		return
	}
	var free []chapterGrid
	for _, grid := range template.grids {
		if grid.kind == gridChampion && !session.occupied(grid.row, grid.column) && session.champion(grid.row, grid.column) == nil {
			free = append(free, grid)
		}
	}
	rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	for _, grid := range free[:min(missing, len(free))] {
		session.addChampion(grid.row, grid.column, template.champions[rand.IntN(len(template.champions))])
	}
	session.setMarker(markSirens, uint32(due-missing+min(missing, len(free))))
}

// addChampion puts an AI fleet on (row, column).
func (session *chapterSession) addChampion(row, column, expedition uint32) {
	champion := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(row, column)}
	setCell(champion, attachChampion, expedition, cellFlagActive)
	session.info.AiList = append(session.info.AiList, champion)
	session.newChampions = append(session.newChampions, champion)
}

// markSirens is [markSirens, how many of the stage's Siren fleets its waves
// brought]: the common fleets that move share their list.
const markSirens = markWaves + 7

// sirensBrought is how many Siren fleets the waves brought; a sortie of
// before the counter has no others in the list.
func (session *chapterSession) sirensBrought() int {
	if n, ok := session.marker(markSirens); ok {
		return int(n)
	}
	n := 0
	for _, champion := range session.info.GetAiList() {
		if slices.Contains(session.template.champions, champion.GetItemId()) {
			n++
		}
	}
	return n
}

// takeNewChampions are the Siren fleets placed since the last call, as
// SC_13105.ai_list carries them.
func (session *chapterSession) takeNewChampions() []*protobuf.CHAPTERCELLINFO_P13 {
	var list []*protobuf.CHAPTERCELLINFO_P13
	for _, champion := range session.newChampions {
		list = append(list, proto.CloneOf(champion))
	}
	session.newChampions = nil
	return list
}
