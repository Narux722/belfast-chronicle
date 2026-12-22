package game

// The weather of the campaign maps: the night of chapter 14 and of 16-1 and
// 16-2, and the sea fog of 14-4.
//
// The client draws and fights the weather of a cell from its flags
// (CELLFLAG): the ones with a weather_data_template row, 101 Poor Visibility
// and 102 Dense Fog [client: model/vo/chaptercell/chaptercell.lua
// GetWeatherFlagList; view/battle/battlemediator.lua ChapterWeatherIDS, the
// weather of the fleet's cell]. It doesn't read where they go: that is
// chapter_template's weather_grids, [wave, flag, cells], each cell [row,
// column] or a rectangle [row, column, row, column], flag 0 for clear.
//
// Night covers the whole map from the start. On 14-4 the sea fog changes
// places after each battle [W CN: 第十四章 § 海雾天气: only on 14-4, on part of
// the map, "changes after a battle"], as its waves do: the rows of a wave
// are its. The fog comes over the night, whose concealment it makes last [W
// CN, the same; the client's text of 102], so a cell has both and clearing
// it takes both, which is why weather_grids gives the night back after a 0
// (inferred from the table).
//
// Clearing Mode has the same weather. Its rows (chapter_template_loop) have no
// weather_grids, and what they don't have is the stage's own [client:
// model/vo/chapter.lua getConfig]; what the mode does away with, they say: 16-3's
// and 16-4's have misc_arg and land_based empty. The official notes agree: they
// list what it takes from chapter 16, the fog of war, the visibility and the
// land bases, and not the night (JP and CN, 2026-03-19), and gave chapter 14 its
// lighthouse back in it (CN, 2021-12-23), which only lights up what the night
// hides. 16-1's and 16-2's keep the opening submarine battle, whose prize is how
// fast that concealment wears off (JP, 2026-01-08).

import (
	"encoding/json"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// weatherFlags are weather_data_template's ids (ChapterConst.FlagWeather*).
var weatherFlags = []uint32{101, 102, 103}

// weatherRule is a weather_grids row: the flag wave puts on cells, 0 to clear
// them.
type weatherRule struct {
	wave  int
	flag  uint32
	cells [][2][2]uint32 // corners, both in
}

func newWeatherRules(raw json.RawMessage) []weatherRule {
	var rows [][3]json.RawMessage
	if json.Unmarshal(raw, &rows) != nil {
		return nil // "" on a stage without weather
	}
	var rules []weatherRule
	for _, row := range rows {
		var rule weatherRule
		var cells [][]uint32
		if json.Unmarshal(row[0], &rule.wave) != nil || json.Unmarshal(row[1], &rule.flag) != nil || json.Unmarshal(row[2], &cells) != nil {
			continue
		}
		for _, cell := range cells {
			switch len(cell) {
			case 2:
				rule.cells = append(rule.cells, [2][2]uint32{{cell[0], cell[1]}, {cell[0], cell[1]}})
			case 4:
				rule.cells = append(rule.cells, [2][2]uint32{{cell[0], cell[1]}, {cell[2], cell[3]}})
			}
		}
		rules = append(rules, rule)
	}
	return rules
}

// covers is whether the rule reaches (row, column).
func (rule weatherRule) covers(row, column uint32) bool {
	return slices.ContainsFunc(rule.cells, func(corners [2][2]uint32) bool {
		return row >= corners[0][0] && row <= corners[1][0] && column >= corners[0][1] && column <= corners[1][1]
	})
}

// cellFlags is the flags of (row, column) on the map, made if it has none.
func (session *chapterSession) cellFlags(row, column uint32) *protobuf.CELLFLAG {
	for _, flags := range session.info.GetCellFlagList() {
		if flags.GetPos().GetRow() == row && flags.GetPos().GetColumn() == column {
			return flags
		}
	}
	flags := &protobuf.CELLFLAG{Pos: cellPos(row, column)}
	session.info.CellFlagList = append(session.info.CellFlagList, flags)
	return flags
}

// changeWeather applies wave's weather and keeps the cells it changed in
// session.newWeather for SC_13105.
func (session *chapterSession) changeWeather(wave int) {
	for _, rule := range session.template.weather {
		if rule.wave != wave {
			continue
		}
		for _, grid := range session.template.grids {
			if !rule.covers(grid.row, grid.column) {
				continue
			}
			flags := session.cellFlags(grid.row, grid.column)
			if rule.flag == 0 {
				flags.FlagList = slices.DeleteFunc(flags.FlagList, func(flag uint32) bool { return slices.Contains(weatherFlags, flag) })
			} else if !slices.Contains(flags.FlagList, rule.flag) {
				flags.FlagList = append(flags.FlagList, rule.flag)
			}
			if !slices.Contains(session.newWeather, flags) {
				session.newWeather = append(session.newWeather, flags)
			}
		}
	}
}

// takeNewWeather are the cells whose weather changed since the last call, as
// SC_13105.cell_flag_list carries them: the client puts the list in place of
// the cell's.
func (session *chapterSession) takeNewWeather() []*protobuf.CELLFLAG {
	var list []*protobuf.CELLFLAG
	for _, flags := range session.newWeather {
		list = append(list, proto.CloneOf(flags))
	}
	session.newWeather = nil
	return list
}
