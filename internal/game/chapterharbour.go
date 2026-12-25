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
// of it.
//
// What the harbour is attacked with [W EN: Ashen Simulacrum and Empyreal
// Tragicomedy § Event Maps; W JP: 開かれし紺碧の砂箱, 防衛戦; medium, the
// three agree]:
//
//   - the harbour stands on its cell of land_based (land_based_template type
//     2), and the anti-air guns of Empyreal Tragicomedy (type 4) on theirs;
//   - the enemy fleets go toward the harbour: their expeditions have ai 8 and
//     a pace of their own, ai_mov. In Clearing Mode they don't move ("the
//     enemies stop moving, so the harbour stays whole");
//   - one that gets into the harbour's cell takes HP off it, damage_by_id's
//     when it is there (3, the Siren fleets') and else the harbour's own
//     function_args, 1; it is gone and port_refresh fleets come in its place,
//     drawn from reinforce_expedition_list ("If a ship reaches the harbor, a
//     new one will spawn to replace it"). The client plays it from an act of
//     the harbour's cell on the fleet's [client: view/level/chapteractions/
//     chapteraiaction.lua applyToHarbor: hp_del, RemoveChampion, map_update];
//   - the air squadrons go two cells at a time and the other fleets one [W JP:
//     悲歎せし焔海の詩, 防衛戦: "it moves as much as 2 cells in a turn"; and a
//     recording of the official game];
//   - Illustrious, on the map of A2 and C2, can't be attacked: "she is there for
//     the squadrons to come out" [the same page]. Every ai_mov friendly moves, 2,
//     she brings one of ai_expedition_list's to a cell next to hers, with the
//     boss on the map too; the recording has them after the moves 2, 4 and 6;
//   - a gun shoots down an air squadron (type 13) that gets in its range,
//     function_args' first, and then needs as many turns as the second one
//     [client: view/level/cell/attachmentlbantiaircell.lua, item_data twice
//     the round it is ready at; W EN: "Anti-Air guns have a few turns of
//     cooldown after single use"];
//   - winning gives, beside the boss's, the prize of what is left of the
//     harbour: score's three marks and evaluation_display_s, _a and _b.
//
// A fleet of the player's in the way stops one that goes to the harbour, as it
// stops a Siren fleet that chases [a recording of A3 of Ashen Simulacrum; W JP:
// イベント87, "渋滞要員"].
//
// Inferred: that the fleets that come in place of the ones that
// got there take the free cells their kind comes out on; and that one of the
// enemies' turns shoots a gun once.

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	harbourAI = 8 // expedition_data_template.ai of a fleet that goes to the harbour
	lairAI    = 6 // ChapterConst.ExpeditionAILair: one that brings others

	landBaseHarbour = 2 // land_based_template.type, ChapterConst.LBHarbor
	landBaseAntiAir = 4 // ChapterConst.LBAntiAir

	expeditionTypeAir         = 13 // expedition_data_template.type of an air squadron
	expeditionTypeUntouchable = 97 // ChapterConst.ExpeditionTypeUnTouchable

	// [markHarbour, 1]: the harbour was hit, so an HP of 0 is a lost one
	markHarbour = markWaves + 8
)

// harbourRow is a chapter_defense row.
type harbourRow struct {
	HP         uint32          `json:"port_hp"`
	Refresh    int             `json:"port_refresh"`
	Reinforce  []uint32        `json:"reinforce_expedition_list"`
	DamageByID [][2]uint32     `json:"damage_by_id"`         // [expedition, HP]
	Score      []uint32        `json:"score"`                // the least HP of each mark: S, A, B
	PrizeS     json.RawMessage `json:"evaluation_display_s"` // [type, id, count] or empty
	PrizeA     json.RawMessage `json:"evaluation_display_a"`
	PrizeB     json.RawMessage `json:"evaluation_display_b"`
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

// landBase is a land_based_template row.
type landBase struct {
	Type uint32  `json:"type"`
	Args []int32 `json:"function_args"` // a coastal gun's reach, by row and column, has its side
}

var landBases = sync.OnceValue(func() map[uint32]landBase {
	rows, err := gamedata.Table[landBase]("land_based_template")
	if err != nil {
		logger.WithFields("Chapter").Warn("land_based_template: " + err.Error())
	}
	return rows
})

// arg is the n-th of a land base's function_args, 0 if it has none.
func (base landBase) arg(n int) uint32 {
	if n >= len(base.Args) {
		return 0
	}
	return uint32(max(base.Args[n], 0))
}

// harbourCell is the harbour's cell, nil on a stage without one.
func (session *chapterSession) harbourCell() *protobuf.CHAPTERCELLINFO_P13 {
	if _, ok := harbourStages()[session.template.id]; !ok {
		return nil
	}
	for _, cell := range session.info.GetCellList() {
		if cell.GetItemType() == attachLandBase && landBases()[cell.GetItemId()].Type == landBaseHarbour {
			return cell
		}
	}
	return nil
}

// harbourDamage is what a fleet that gets into the harbour takes off it.
func harbourDamage(row harbourRow, harbour, expedition uint32) uint32 {
	for _, entry := range row.DamageByID {
		if entry[0] == expedition {
			return entry[1]
		}
	}
	return max(landBases()[harbour].arg(0), 1)
}

// raidHarbour has a fleet that ended its move on the harbour do it its harm:
// the harbour's act, with the fleets that come in its place.
func (session *chapterSession) raidHarbour(harbour, raider *protobuf.CHAPTERCELLINFO_P13) *protobuf.AI_ACT_P13 {
	row := harbourStages()[session.template.id]
	damage := harbourDamage(row, harbour.GetItemId(), raider.GetItemId())
	session.info.ChapterHp = proto.Uint32(session.info.GetChapterHp() - min(damage, session.info.GetChapterHp()))
	session.setMarker(markHarbour, 1)
	session.removeChampion(raider)
	act := &protobuf.AI_ACT_P13{
		AiPos:     proto.CloneOf(harbour.GetPos()),
		TargetPos: proto.CloneOf(harbour.GetPos()),
		HpDel:     proto.Uint32(damage),
	}
	if len(row.Reinforce) > 0 {
		for range row.Refresh {
			if fleet := session.reinforce(row.Reinforce[rand.IntN(len(row.Reinforce))]); fleet != nil {
				act.MapUpdate = append(act.MapUpdate, proto.CloneOf(fleet))
			}
		}
	}
	return act
}

// reinforce brings one more fleet of that expedition to a free cell its kind
// comes out on, or to one of any enemy's.
func (session *chapterSession) reinforce(expedition uint32) *protobuf.CHAPTERCELLINFO_P13 {
	kinds := []uint32{gridEnemy, gridElite, gridChampion}
	if slices.Contains(session.template.champions, expedition) {
		kinds = []uint32{gridChampion, gridEnemy, gridElite}
	}
	for _, kind := range kinds {
		if free := session.freeCells(kind); len(free) > 0 {
			at := free[0].GetPos()
			session.addChampion(at.GetRow(), at.GetColumn(), expedition)
			session.newChampions = session.newChampions[:len(session.newChampions)-1] // told by the act
			return session.info.AiList[len(session.info.AiList)-1]
		}
	}
	if free := session.freePlainCells(); len(free) > 0 { // inferred: with all of those taken, on any other
		session.addChampion(free[0].GetPos().GetRow(), free[0].GetPos().GetColumn(), expedition)
		session.newChampions = session.newChampions[:len(session.newChampions)-1]
		return session.info.AiList[len(session.info.AiList)-1]
	}
	return nil
}

// launch has a fleet that brings others (lairAI) bring one: its act, nil with no
// room next to it.
func (session *chapterSession) launch(lair *protobuf.CHAPTERCELLINFO_P13) *protobuf.AI_ACT_P13 {
	if len(session.template.champions) == 0 {
		return nil
	}
	at := [2]uint32{lair.GetPos().GetRow(), lair.GetPos().GetColumn()}
	free := slices.DeleteFunc(session.wayOut(at), func(way [2]uint32) bool {
		return session.enemyAt(way[0], way[1]) != nil || session.blocked(way[0], way[1])
	})
	if len(free) == 0 {
		return nil
	}
	to := free[rand.IntN(len(free))]
	brought := session.brought()
	if len(brought) == 0 {
		return nil
	}
	session.addChampion(to[0], to[1], brought[rand.IntN(len(brought))])
	session.newChampions = session.newChampions[:len(session.newChampions)-1] // told by the act
	return &protobuf.AI_ACT_P13{
		AiPos:     cellPos(at[0], at[1]),
		MapUpdate: []*protobuf.CHAPTERCELLINFO_P13{proto.CloneOf(session.info.AiList[len(session.info.AiList)-1])},
	}
}

// brought are the fleets a lair brings: the stage's that aren't one themselves.
// Line of Defense has only its Siren Strongholds in ai_expedition_list, and in
// damage_by_id the elite fleets that hurt its harbour, which nothing else brings.
func (session *chapterSession) brought() []uint32 {
	fleets := slices.DeleteFunc(slices.Clone(session.template.champions), func(id uint32) bool { return expeditionTemplates[id].AI == lairAI })
	if len(fleets) == 0 {
		for _, entry := range harbourStages()[session.template.id].DamageByID {
			if expeditionTemplates[entry[0]].AI != lairAI {
				fleets = append(fleets, entry[0])
			}
		}
	}
	return fleets
}

// removeChampion takes an AI fleet off the map, as the client's
// RemoveChampion: it is nobody's win.
func (session *chapterSession) removeChampion(champion *protobuf.CHAPTERCELLINFO_P13) {
	session.info.AiList = slices.DeleteFunc(session.info.AiList, func(other *protobuf.CHAPTERCELLINFO_P13) bool { return other == champion })
}

// fireGuns has the anti-air guns that are ready shoot down an air squadron in
// their range.
func (session *chapterSession) fireGuns() []*protobuf.AI_ACT_P13 {
	if _, ok := harbourStages()[session.template.id]; !ok {
		return nil
	}
	var acts []*protobuf.AI_ACT_P13
	turn := session.info.GetRound() / 2 // getRoundNum
	for _, gun := range session.info.GetCellList() {
		base := landBases()[gun.GetItemId()]
		if gun.GetItemType() != attachLandBase || base.Type != landBaseAntiAir || gun.GetItemFlag() == cellFlagDisabled || turn < (gun.GetItemData()+1)/2 {
			continue
		}
		at := slices.IndexFunc(session.info.GetAiList(), func(fleet *protobuf.CHAPTERCELLINFO_P13) bool {
			return fleet.GetItemFlag() != cellFlagDisabled && expeditionTemplates[fleet.GetItemId()].Type == expeditionTypeAir &&
				absDiff(fleet.GetPos().GetRow(), gun.GetPos().GetRow()) <= base.arg(0) && absDiff(fleet.GetPos().GetColumn(), gun.GetPos().GetColumn()) <= base.arg(0)
		})
		if at < 0 {
			continue
		}
		target := session.info.GetAiList()[at]
		gun.ItemData = proto.Uint32(2 * (turn + base.arg(1)))
		acts = append(acts, &protobuf.AI_ACT_P13{
			AiPos:     proto.CloneOf(gun.GetPos()),
			TargetPos: proto.CloneOf(target.GetPos()),
			MapUpdate: []*protobuf.CHAPTERCELLINFO_P13{proto.CloneOf(gun)},
		})
		session.removeChampion(target)
	}
	return acts
}

// harbourPrize is the prize of what is left of the harbour of a sortie that
// was won.
func (session *chapterSession) harbourPrize() []*protobuf.DROPINFO {
	row, ok := harbourStages()[session.template.id]
	if !ok {
		return nil
	}
	for mark, prize := range []json.RawMessage{row.PrizeS, row.PrizeA, row.PrizeB} {
		if mark < len(row.Score) && session.info.GetChapterHp() >= row.Score[mark] {
			var drop []uint32
			if json.Unmarshal(prize, &drop) != nil || len(drop) != 3 {
				return nil
			}
			return configDrops([][]uint32{drop})
		}
	}
	return nil
}

// mendHarbour gives its harbour's HP to a sortie saved without one, which the
// client takes as lost.
func (session *chapterSession) mendHarbour() {
	if _, hit := session.marker(markHarbour); hit {
		return
	}
	if hp := harbourStages()[session.template.id].HP; session.info.GetChapterHp() == 0 && hp > 0 {
		session.info.ChapterHp = proto.Uint32(hp)
	}
}
