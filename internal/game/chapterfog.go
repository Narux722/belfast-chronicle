package game

// The fog of war (16-3 and 16-4).
//
// A stage with misc_arg fog is covered by it [client: model/vo/chapter.lua
// IsFogStage]; in Clearing Mode, whose row has no misc_arg, it isn't. What it
// does:
//
//   - each surface fleet has a visibility, GROUPINCHAPTER_P13.vision_lv: the
//     cells it uncovers around it are the vision_range of that
//     chapter_model_fog row, the last one's past it [client: model/vo/
//     chaptercell/chapterfleet.lua GetFogVisibleLV, GetVisibleRange]. The
//     client has no row 0: without a visibility it can't open the map.
//   - a fleet enters with the level whose attr_air has its aviation, the one
//     the formation screen shows [client: chapter_model_fog.attr_air; W EN:
//     Chapter 16 § Fog of War, "as displayed in the Fleet Formation screen";
//     W CN: 编队界面航空值]: GetPropertiesSum's air, the sum of its ships'
//     floored ones [client: model/vo/fleet.lua].
//   - each battle a fleet wins raises its own by 1, an ambush's doesn't
//     [client: model/vo/chapterleveldata.lua writeBack; W EN, W CN, W JP].
//   - boss_refresh is the visibility of the fleets together that brings the
//     boss, 9 and 10 [W EN, W CN]; in Clearing Mode, battles won, as in every
//     other stage, 5 and 4.
//   - the enemies' evasion bonus by the part of the map uncovered
//     (fog_visible_buff) is the client's alone (GetFogStageStrategy).
//
// Its land bases (land_based, land_based_template type 5) stand on their
// cells from the start; the support carriers' airstrike destroys the ones in
// its area a fleet uncovers, and hurts only the uncovered enemies [the
// official notes of 2026-01-08, JP and CN]. The enemy's air support in the
// battles goes with how many stand, a status of the sortie (extra_flag_list):
// misc_arg fog lists them, from every base standing to none (121 to 123, 124
// to 127), "Air Support I (Enemy)" to "All enemy land bases have been
// destroyed" [client: chapter_status_effect, strategy_data_template 1009 to
// 1015]. The harbour stages have theirs (chapterharbour.go), and so do the
// Floating Fortress of Inverted Orthant and the stages with coastal guns
// (chapterguns.go).

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	attachLandBase  = 100 // ChapterConst.AttachLandbase
	landBaseAirport = 13  // ChapterConst.LBIDAirport

	fogFirstLevel = 1 // chapter_model_fog's first row
)

// fogLevel is a chapter_model_fog row: the cells a fleet uncovers, [rows,
// columns] from its own, and the aviation it enters with that level at ([]
// for the levels only battles give).
type fogLevel struct {
	Range [][2]int  `json:"vision_range"`
	Air   []float64 `json:"attr_air"`
}

// fogLevels are chapter_model_fog's rows by level, none in a region without
// the table.
var fogLevels = sync.OnceValue(func() map[uint32]fogLevel {
	var rows map[uint32]fogLevel
	if _, err := gamedata.Feature(gamedata.Load("chapter_model_fog", &rows)); err != nil {
		logger.WithFields("Chapter").Warn("chapter_model_fog: " + err.Error())
		return nil
	}
	return rows
})

// readFog fills whether the stage is in the fog and the land bases it hides,
// [row, column, land_based_template id].
func (template *chapterTemplate) readFog(row chapterConfig) {
	for _, arg := range row.MiscArg {
		if len(arg) == 2 && arg[0] == "fog" {
			template.fog = true
			statuses, _ := arg[1].([]any)
			for _, status := range statuses {
				id, _ := status.(float64)
				template.baseStatuses = append(template.baseStatuses, uint32(id))
			}
		}
	}
	_, harbour := harbourStages()[template.id]
	var bases [][3]uint32
	_ = json.Unmarshal(row.LandBased, &bases) // "" on a stage without any
	for _, base := range bases {
		// a harbour and its guns too (chapterharbour.go), and the Floating
		// Fortress, whose side the client draws by the status (chapterevents.go)
		if template.fog || harbour || base[2] == landBaseAirport || landBases()[base[2]].Type == landBaseCoastalGun {
			template.landBases = append(template.landBases, base)
		}
	}
}

// placeLandBases puts the fog's land bases on the map.
func (session *chapterSession) placeLandBases() {
	for _, base := range session.template.landBases {
		if cell := session.cell(base[0], base[1]); cell != nil {
			setCell(cell, attachLandBase, base[2], cellFlagActive)
		}
	}
	session.updateBaseStatus()
}

// updateBaseStatus gives the sortie the status of the land bases still
// standing in place of the one it had, and tells what changed.
func (session *chapterSession) updateBaseStatus() (added, removed []uint32) {
	statuses := session.template.baseStatuses
	if len(statuses) == 0 {
		return nil, nil
	}
	down := 0
	for _, cell := range session.info.GetCellList() {
		if cell.GetItemType() == attachLandBase && cell.GetItemFlag() == cellFlagDisabled {
			down++
		}
	}
	now := statuses[min(down, len(statuses)-1)]
	if slices.Contains(session.info.GetExtraFlagList(), now) {
		return nil, nil
	}
	session.info.ExtraFlagList = slices.DeleteFunc(session.info.ExtraFlagList, func(flag uint32) bool {
		old := slices.Contains(statuses, flag)
		if old {
			removed = append(removed, flag)
		}
		return old
	})
	session.info.ExtraFlagList = append(session.info.ExtraFlagList, now)
	return []uint32{now}, removed
}

// startVisibility is the level a fleet of that aviation enters with.
func startVisibility(aviation float64) uint32 {
	start := uint32(fogFirstLevel)
	for level, row := range fogLevels() {
		if len(row.Air) > 0 && aviation >= row.Air[0] {
			start = max(start, level)
		}
	}
	return start
}

// setStartVisibility gives a sortie's surface fleets the visibility they
// enter the fog with.
func (game *Game) setStartVisibility(ctx context.Context, commanderID uint32, session *chapterSession) error {
	if !session.template.fog {
		return nil
	}
	tech, err := fleetTechAdditions(ctx, game.DB.Queries, commanderID)
	if err != nil {
		return err
	}
	augments, err := game.DB.Queries.ListShipSpWeapons(ctx, commanderID)
	if err != nil {
		return err
	}
	augmentAir := make(map[uint32]float64, len(augments))
	for _, augment := range augments {
		augmentAir[augment.ShipID] = spweaponAttr(augment.Spweapon, attributeAir)
	}
	for _, group := range session.info.GetMainGroupList() {
		recon, err := readGroupRecon(ctx, game.DB.Queries, commanderID, group, tech)
		if err != nil {
			return err
		}
		aviation := recon.aviation
		for _, ship := range group.GetShipList() {
			aviation += augmentAir[ship.GetId()]
		}
		group.VisionLv = proto.Uint32(startVisibility(aviation))
	}
	return nil
}

// spweaponAttr is what an augment adds to an attribute of the ship that
// wears it (SpWeapon:GetAttributes: its value and what it rolled).
func spweaponAttr(row db.Spweapon, attribute string) float64 {
	config, value := spweapons[row.TemplateID], 0.0
	if config.Attribute1 == attribute {
		value += config.Value1 + float64(row.Attr1)
	}
	if config.Attribute2 == attribute {
		value += config.Value2 + float64(row.Attr2)
	}
	return math.Floor(value)
}

// mendVisibility gives the first level to the fleets of a sortie saved
// without one, which the client can't open.
func (session *chapterSession) mendVisibility() {
	if !session.template.fog {
		return
	}
	for _, group := range session.info.GetMainGroupList() {
		group.VisionLv = proto.Uint32(max(group.GetVisionLv(), fogFirstLevel))
	}
}

// gainVisibility raises a fleet's visibility for the battle it won on cell.
func (session *chapterSession) gainVisibility(group *protobuf.GROUPINCHAPTER_P13, cell *protobuf.CHAPTERCELLINFO_P13) {
	if session.template.fog && cell.GetItemType() != attachAmbush {
		group.VisionLv = proto.Uint32(group.GetVisionLv() + 1)
	}
}

// bossProgress is what boss_refresh is compared with: the battles won but the
// ambushes', one more with the opening battle's boss sunk (chaptersub.go), or in the fog the
// visibility of the surface fleets together.
func (session *chapterSession) bossProgress() uint32 {
	if !session.template.fog {
		sunk, _ := session.marker(markOpening)
		return session.battlesForBoss() + sunk // chapterwaves.go
	}
	total := uint32(0)
	for _, group := range session.info.GetMainGroupList() {
		total += group.GetVisionLv()
	}
	return total
}

// uncovered is whether (row, column) is out of the fog: a surface fleet has
// it in its range (every cell is in a region without the table).
func (session *chapterSession) uncovered(row, column uint32) bool {
	levels := fogLevels()
	if !session.template.fog || len(levels) == 0 {
		return true
	}
	for _, group := range session.info.GetMainGroupList() {
		level := levels[min(group.GetVisionLv(), uint32(len(levels)))]
		for _, offset := range level.Range {
			if int(group.GetPos().GetRow())+offset[0] == int(row) && int(group.GetPos().GetColumn())+offset[1] == int(column) {
				return true
			}
		}
	}
	return false
}
