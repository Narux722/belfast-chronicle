package game

// Oracle of star 6 "Clear with a Full Combo".

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// comboClient is chapterleveldata.lua's AchieveType6: count = combo if there
// were no D or C battles, otherwise 0; it is met with count >= num.
func comboClient(history map[uint32]uint32, combo, num uint32) bool {
	count := uint32(0)
	if history[scoreD]+history[scoreC] == 0 {
		count = combo
	}
	return count >= num
}

// TestOracle_Stars_FullCombo: star 6 is met as the client says: without D or
// C battles in the sortie and with the combo at its N; a C battle loses it
// even if the combo rises again. The grades are saved in battle_statistics
// (scoreHistory) and the submarine's opening also counts (writeBack).
func TestOracle_Stars_FullCombo(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"chapter_stars.json": text(`{"enabled": true, "all_stars_on_win": false}`)}) {
		return
	}
	var stage, num uint32
	position := -1
	for id, rules := range chapterStarRules() {
		for i, rule := range rules {
			if rule[0] == starFullCombo && chapterTemplates[id] != nil && (stage == 0 || id < stage) {
				stage, num, position = id, rule[1], i
			}
		}
	}
	if position < 0 {
		t.Fatal("no stage with star 6")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0))
	ctx := context.Background()
	play := func(gradeList []uint32) bool {
		session := &chapterSession{template: chapterTemplates[stage]}
		session.info = newChapter(session.template, sortieFleets{}, 0)
		for _, note := range gradeList {
			session.recordBattleScore(note)
			if note > scoreC {
				session.info.ContinuousKillCount = proto.Uint32(session.info.GetContinuousKillCount() + 1)
			} else {
				session.info.ContinuousKillCount = proto.Uint32(0)
			}
		}
		history := strategyList(session.info.GetBattleStatistics())
		want := comboClient(history, session.info.GetContinuousKillCount(), num)
		progress := db.ChapterProgress{CommanderID: c.ID, ChapterID: stage}
		if _, err := recordChapterStars(ctx, game.DB.Queries, c.ID, session, &progress); err != nil {
			t.Fatal(err)
		}
		got := [3]uint32{progress.KillBossCount, progress.KillEnemyCount, progress.TakeBoxCount}[position] >= num
		if got != want {
			t.Errorf("%d grades %v: star 6 %v, the client %v", stage, gradeList, got, want)
		}
		return got
	}
	all := func(n uint32, note uint32) []uint32 {
		var l []uint32
		for range n {
			l = append(l, note)
		}
		return l
	}
	if !play(all(num, scoreS)) {
		t.Errorf("%d: %d S victories without C or D did not give the star", stage, num)
	}
	if play(all(num-1, scoreA)) {
		t.Errorf("%d: a combo of %d gave the star (it asks for %d)", stage, num-1, num)
	}
	if play(append([]uint32{scoreC}, all(num+2, scoreS)...)) {
		t.Errorf("%d: with a C battle the star was given anyway", stage)
	}

	// the submarine's opening also counts (writeBack, UpdateComboHistory)
	session := &chapterSession{template: chapterTemplates[1601]}
	session.info = newChapter(session.template, sortieFleets{
		main:    []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
		support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{2}}}},
	}, 0)
	session.subStrike(scoreC)
	if strategyList(session.info.GetBattleStatistics())[scoreC] != 1 || session.info.GetContinuousKillCount() != 0 {
		t.Errorf("opening C: battle_statistics %v, combo %d", session.info.GetBattleStatistics(), session.info.GetContinuousKillCount())
	}
	session.subStrike(scoreS)
	if strategyList(session.info.GetBattleStatistics())[scoreS] != 1 || session.info.GetContinuousKillCount() != 1 {
		t.Errorf("opening S: battle_statistics %v, combo %d", session.info.GetBattleStatistics(), session.info.GetContinuousKillCount())
	}
}
