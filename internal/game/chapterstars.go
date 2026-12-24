package game

// Campaign stars and Clearing Mode (local).
//
// Stars. A chapter's three stars are chapter_template star_require_i /
// num_i (ChapterConst.AchieveType1..6), and the client reads each one's
// count from the progress counter at the same position: kill_boss_count,
// kill_enemy_count, take_box_count (Chapter:Ctor, model/vo/chapter.lua). A
// star is achieved when its count reaches num (types 4 and 5: 1)
// (ChapterConst.IsAchieved). Upstream counted boss kills in the first and
// enemy kills in the second (battle.go) and never the third, which in 976
// of 1158 chapters is "Defeat all enemies" (type 3): it only showed during
// the session it was earned, and Hard mode, which needs three stars on
// every chapter of the map (Map:isHardMapUnlock... model/vo/map.lua), stayed
// shut. Here, when a won chapter ends (retreat), every star of type 3 to 6
// the sortie met is recorded at its position:
//   - 3 "Defeat all enemies": no enemy left on the map;
//   - 4 "Deployed ships <= N": the ships the sortie started with;
//   - 5 "No ship of type N": none of the deployed ships is of that type;
//   - 6 "Clear with a Full Combo": no battle of the sortie
//     scored D or C and the combo (continuous_kill_count) reached N
//     [client: chapterleveldata.lua AchieveType6: count = combo when
//     scoreHistory[D] + scoreHistory[C] is 0; UpdateComboHistory]. The
//     server keeps scoreHistory as CURRENTCHAPTERINFO.battle_statistics,
//     which the client reads back (a resync or a login lost it before).
//
// The local layer can give every won chapter its three stars
// (chapter_stars.json all_stars_on_win).
//
// Clearing Mode. CS_13101 carries loop_flag (Clearing Mode, the auto search
// of a cleared chapter) and fleet_duties; upstream always sent loop_flag 0
// back, which the client takes as its own (ChapterLevelData:9), so auto
// search (ChapterLevelData:2368 wants isLoop) never started. Here loop_flag
// is kept when the chapter is cleared (Chapter:canActivateLoop: progress
// 100), with the fleet duties; and in that mode ambushes don't spring on a
// move, since the client doesn't handle them then (activateAmbush = not
// isLoop()).

import (
	"context"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// chapter star types (ChapterConst.AchieveType*)
const (
	starEscorts    = 2
	starAllEnemies = 3
	starMaxShips   = 4
	starNoShipType = 5
	starFullCombo  = 6
)

// chapterStarRules are chapter_template's star_require_i and num_i by
// chapter.
var chapterStarRules = sync.OnceValue(func() map[uint32][3][2]uint32 {
	rows, err := gamedata.Table[struct {
		Star1 uint32 `json:"star_require_1"`
		Num1  uint32 `json:"num_1"`
		Star2 uint32 `json:"star_require_2"`
		Num2  uint32 `json:"num_2"`
		Star3 uint32 `json:"star_require_3"`
		Num3  uint32 `json:"num_3"`
	}]("chapter_template")
	rules := map[uint32][3][2]uint32{}
	if err != nil {
		logger.WithFields("ChapterStars").Warn("chapter_template: " + err.Error())
		return rules
	}
	for id, row := range rows {
		rules[id] = [3][2]uint32{{row.Star1, row.Num1}, {row.Star2, row.Num2}, {row.Star3, row.Num3}}
	}
	return rules
})

// countsEscorts is whether the escorts a sortie beats go to the chapter's
// second counter: not where its second star is another one (a few stages ask
// for a small fleet there), which one of them would achieve. The client adds
// them to the star of type 2 only [client: ChapterLevelData:writeBack].
func countsEscorts(chapterID uint32) bool {
	rules, ok := chapterStarRules()[chapterID]
	return !ok || rules[1][0] == 0 || rules[1][0] == starEscorts
}

// starNeed is the counter that achieves a star (ChapterConst.IsAchieved).
func starNeed(kind, num uint32) uint32 {
	if kind == starMaxShips || kind == starNoShipType {
		return 1
	}
	return max(num, 1)
}

// chapterStarsAchieved is how many of a chapter's stars its progress
// counters achieve (Chapter:Ctor, ChapterConst.IsAchieved); 0 for a
// chapter without star rules.
func chapterStarsAchieved(id uint32, row db.ChapterProgress) uint32 {
	rules, ok := chapterStarRules()[id]
	if !ok {
		return 0
	}
	counters := [3]uint32{row.KillBossCount, row.KillEnemyCount, row.TakeBoxCount}
	stars := uint32(0)
	for i, rule := range rules {
		if rule[0] != 0 && counters[i] >= starNeed(rule[0], rule[1]) {
			stars++
		}
	}
	return stars
}

// recordChapterStars sets, for a won chapter, the progress counter of each
// type 3 to 6 star the sortie met to what achieves it. It tells whether the
// client has to hear of them (pushChapterStars): the ones it judges by the
// same rules on retreat it has already counted itself.
func recordChapterStars(ctx context.Context, queries *db.Queries, commanderID uint32, session *chapterSession, progress *db.ChapterProgress) (bool, error) {
	rules, ok := chapterStarRules()[session.template.id]
	if !ok {
		return false, nil
	}
	counters := [3]*uint32{&progress.KillBossCount, &progress.KillEnemyCount, &progress.TakeBoxCount}
	before := [3]uint32{*counters[0], *counters[1], *counters[2]}
	raised := func() bool {
		return *counters[0] > before[0] || *counters[1] > before[1] || *counters[2] > before[2]
	}
	if allStarsExt(rules, counters) { // motor: an extension point (motor_ext.go)
		return raised(), nil
	}
	var shipTypes []uint32
	shipTypesRead := false
	for i, rule := range rules {
		kind, num := rule[0], rule[1]
		met := false
		switch kind {
		case starAllEnemies:
			met = session.enemiesLeft() == 0
		case starMaxShips:
			met = session.info.GetInitShipCount() <= num
		case starNoShipType:
			if !shipTypesRead {
				var err error
				if shipTypes, err = session.deployedShipTypes(ctx, queries, commanderID); err != nil {
					return false, err
				}
				shipTypesRead = true
			}
			met = true
			for _, kind := range shipTypes {
				if kind == num {
					met = false
				}
			}
		case starFullCombo:
			met = session.fullCombo(num)
		default:
			continue
		}
		if !met {
			continue
		}
		*counters[i] = max(*counters[i], starNeed(kind, num))
	}
	return false, nil
}

// pushChapterStars sends SC_13001 again after a sortie whose chapter got
// stars the client didn't count. The client keeps its own copy of the
// counters during a sortie: kill_boss_count and kill_enemy_count go up with
// its own battles (ChapterLevelData, AchieveType1 / AchieveType2) and the
// types 3 to 6 are judged by itself on retreat (UpdateProgressOnRetreat).
// The stars the server gives besides (all_stars_on_win: a boss beaten with
// escorts left, "Defeat all enemies" with enemies left) only showed after
// the next login. SC_13001 is a push the client takes any time
// (ChapterProxy, ChapterAutoProxy and StageProxy rebuild their data from
// it), so the elite fleets, the handover records and tickets go whole. Of
// the chapters only the won one goes: the client builds again each one it is
// sent, without the ships it knew the chapter drops, and it doesn't ask for
// them twice in a session. Sent after the retreat's reply, which the
// client applies first; on Auto-Repeat too: a stage repeated before it was
// cleared (clearingModeOpenExt) gets them with its first win, and the next
// sortie only starts once the map is back on screen.
func pushChapterStars(ctx context.Context, queries *db.Queries, client *connection.Client, chapterID uint32) error {
	ships, err := queries.ListShipsByCommander(ctx, client.CommanderID)
	if err != nil {
		return err
	}
	msg, err := chapterList(ctx, queries, client.CommanderID, ships)
	if err != nil {
		return err
	}
	msg.ChapterList = slices.DeleteFunc(msg.ChapterList, func(chapter *protobuf.CHAPTERINFO) bool { return chapter.GetId() != chapterID })
	if err := fillChapterAuto(ctx, queries, client.CommanderID, time.Now(), msg); err != nil {
		return err
	}
	return client.PushAfterReply(msg)
}

// enemiesLeft counts the enemy cells and the Siren fleets (chapterchampions.go)
// still on the map.
func (session *chapterSession) enemiesLeft() int {
	left := session.championsLeft()
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			left++
		}
	}
	return left
}

// deployedShipTypes are the ship types (ship_data_statistics type) of the
// fleets' ships.
func (session *chapterSession) deployedShipTypes(ctx context.Context, queries *db.Queries, commanderID uint32) ([]uint32, error) {
	var types []uint32
	squad := session.squadShips() // motor: the ships the stage lends aren't in the dock (npcsquads.go)
	for _, group := range session.info.MainGroupList {
		for _, ship := range group.ShipList {
			if lent, ok := squad[ship.GetId()]; ok { // motor: idem
				types = append(types, shipStatistics[lent.TemplateID].Type)
				continue
			}
			row, err := queries.GetShip(ctx, db.GetShipParams{ID: ship.GetId(), CommanderID: commanderID})
			if err != nil {
				continue
			}
			types = append(types, shipStatistics[row.TemplateID].Type)
		}
	}
	return types, nil
}

// sortieLoopMode tells whether CS_13101 asks for Clearing Mode on a cleared
// chapter (loop_flag 1, Chapter:canActivateLoop: progress 100); the sortie
// then runs on its chapter_template_loop row (chapterloop.go).
func sortieLoopMode(ctx context.Context, queries *db.Queries, commanderID uint32, req *protobuf.CS_13101) (bool, error) {
	if req.GetLoopFlag() != 1 {
		return false, nil
	}
	progress, err := chapterProgress(ctx, queries, commanderID, req.GetId())
	if err != nil {
		return false, err
	}
	return progress.Progress >= 100 || clearingModeOpenExt(), nil // an extension point (motor_ext.go)
}

// setLoopMode marks a sortie in Clearing Mode as such, with the fleets'
// duties CS_13101 sent (TrackingCommand sends none outside it).
func setLoopMode(info *protobuf.CURRENTCHAPTERINFO, req *protobuf.CS_13101, loop bool) {
	if !loop {
		return
	}
	info.LoopFlag = proto.Uint32(1)
	info.FleetDuties = req.GetFleetDuties()
}

// loopMode tells whether the sortie runs in Clearing Mode.
func (session *chapterSession) loopMode() bool {
	return session.info.GetLoopFlag() == 1
}

// scoreD is ys.Battle.BattleConst.BattleScore.D.
const scoreD = 0

// recordBattleScore is UpdateComboHistory's scoreHistory: one more battle of
// that score in battle_statistics (the combo itself is continuous_kill_count).
func (session *chapterSession) recordBattleScore(score uint32) {
	setStrategy(&session.info.BattleStatistics, score, strategyList(session.info.GetBattleStatistics())[score]+1)
}

// fullCombo is AchieveType6 met: no battle scored D or C and a combo of at
// least num.
func (session *chapterSession) fullCombo(num uint32) bool {
	scores := strategyList(session.info.GetBattleStatistics())
	return scores[scoreD]+scores[scoreC] == 0 && session.info.GetContinuousKillCount() >= num
}
