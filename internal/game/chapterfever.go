package game

// motor: Fever Mode on the DOA collab's maps:
// r12's Vacation Lane - Beachside Brilliance
// (6036) and its h03 rerun (50804), chapter_template model 11.
//
// What the client fixes [client: model/const/chapterconst.lua TypeDOALink
// 11; model/vo/chapter.lua getPlayType (the row's model); view/level/
// levelstagedoafeverpanel.lua (the gauge: the chapter's defeated enemies,
// kill_count, against gameset doa_fever_count, 4, full from then on);
// model/vo/chapterleveldata.lua GetBuffOfLinkAct (Fever is gameset
// doa_fever_buff's buff, 8761, in the chapter's buff_list, which only the
// server fills: ChapterProxy UpdateBuffList, SC_13105 buff_list)]; and from
// the wiki EN (Vacation Lane, "New Mechanics", medium): "Winning battles will
// fill up a tension gauge. When the tension gauge becomes full (4 battles),
// Fever Mode will be activated. Fever Mode: Heals 2% max HP for the entire
// fleet at the start of each battle" (buff 8761 adds 8762 to the flagship).
//
// So: once a model 11 chapter's kill_count reaches doa_fever_count, the
// battle's SC_13105 adds the buff to buff_list for the rest of the sortie;
// a battle won with a buff of the chapter's buff_list on counts for task
// sub_type 13 with that buff as its target ("Win 60 battles while in Fever
// Mode", target_id 8761: 18481, 25408, 25518).
// The Idolmaster collab (Azur Anthem, July 2021; its maps are the same model, with a
// gauge of their own, levelstageimasfeverpanel.lua) had three, 8765, 8767 and 8769, one
// of them each time: "This can randomly have one of the following three effects"
// [wiki EN, Azur Anthem, "New Mechanics"; gameset doa_fever_buff of then, whose
// order the gauge's banner still follows]. Today's gameset only names the DOA's.
// SSSS's "Achieve 60 victories with the Ally Support Gauge maxed" (18981)
// counts the same way, with chapterssss.go's flags.

import (
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
)

const (
	taskSubBuffWin      = 13 // battles won with buff target_id of the chapter on
	chapterModelDOALink = 11 // ChapterConst.TypeDOALink
)

// feverRules are gameset doa_fever_count and doa_fever_buff, and the
// chapters whose model is TypeDOALink.
var feverRules = sync.OnceValue(func() (rules struct {
	count    uint32
	buffs    []uint32
	chapters map[uint32]bool
}) {
	if gameset, err := gamedata.Gameset(); err == nil {
		rules.count = gameset["doa_fever_count"]
	}
	_ = gamedata.GamesetDescription("doa_fever_buff", &rules.buffs)
	rules.chapters = map[uint32]bool{}
	rows, err := gamedata.Table[struct {
		Model uint32 `json:"model"`
	}]("chapter_template")
	if err != nil {
		return rules
	}
	for id, row := range rows {
		if row.Model == chapterModelDOALink {
			rules.chapters[id] = true
		}
	}
	return rules
})

// startFever adds the Fever buff, one of them, to a chapter's buff_list once
// its gauge is full; it tells whether it did.
func (session *chapterSession) startFever() bool {
	rules := feverRules()
	if !rules.chapters[session.template.id] || rules.count == 0 || len(rules.buffs) == 0 ||
		session.info.GetKillCount() < rules.count ||
		slices.ContainsFunc(session.info.GetBuffList(), func(buff uint32) bool { return slices.Contains(rules.buffs, buff) }) {
		return false
	}
	session.info.BuffList = append(session.info.BuffList, rules.buffs[rand.IntN(len(rules.buffs))])
	return true
}

// buffWinEvents are a won chapter battle's sub_type 13 events: one per buff
// the chapter had on.
func buffWinEvents(session *chapterSession) []TaskEvent {
	var events []TaskEvent
	for _, buff := range session.info.GetBuffList() {
		events = append(events, TaskEvent{SubType: taskSubBuffWin, Target: buff, Count: 1})
	}
	return events
}
