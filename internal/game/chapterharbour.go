package game

// The harbour stages (chapter_template model 10): "Port Anti-Air Defense",
// with a friendly harbour on the map.
//
// Their lose_condition has a second way to lose, 2: the harbour's HP, which
// is CURRENTCHAPTERINFO.chapter_hp, down to 0 [client: model/vo/
// chapterleveldata.lua update, CheckChapterLose]. The client checks it as the
// map opens: without an HP it says the harbour was destroyed and the only way
// on is to withdraw (levelstageview.lua SafeCheck, harbour_bomb_tip). A sortie
// starts with chapter_defense's port_hp, the most the map shows ("HP: 8/8"
// [client: levelstageview.lua UpdateDefenseStatus]), and carries what is left
// of it. [W EN: Empyreal Tragicomedy § Event Maps: "The Port has a set amount
// of HP… Sortie will fail if the Port is destroyed".]

import (
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// harbourRow is a chapter_defense row.
type harbourRow struct {
	HP uint32 `json:"port_hp"`
}

// harbourStages are chapter_defense's rows by chapter, none in a region
// without the table.
var harbourStages = sync.OnceValue(func() map[uint32]harbourRow {
	var rows map[uint32]harbourRow
	if _, err := gamedata.Feature(gamedata.Load("chapter_defense", &rows)); err != nil {
		logger.WithFields("Chapter").Warn("chapter_defense: " + err.Error())
		return nil
	}
	return rows
})

// mendHarbour gives its harbour's HP to a sortie saved without one, which the
// client takes as lost.
func (session *chapterSession) mendHarbour() {
	if hp := harbourStages()[session.template.id].HP; session.info.GetChapterHp() == 0 && hp > 0 {
		session.info.ChapterHp = proto.Uint32(hp)
	}
}
