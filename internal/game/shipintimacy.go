package game

import "github.com/ggmolly/belfast/internal/gamedata"

// startIntimacies are the ships obtained above the usual 50.00 affinity, by
// template: gameset favorability_special_character ([[template, intimacy]],
// clients from 9.4.85 on: Le Fantasque, the ship her event lends from its
// first day, at 81.00). The official key carries a zero-width non-joiner
// before its underscore; both spellings are read.
var startIntimacies map[uint32]uint32

func loadStartIntimacies() error {
	startIntimacies = map[uint32]uint32{}
	for _, key := range []string{"favorability‌_special_character", "favorability_special_character"} {
		var rows [][2]uint32
		if gamedata.GamesetDescription(key, &rows) != nil {
			continue
		}
		for _, row := range rows {
			startIntimacies[row[0]] = row[1]
		}
	}
	return nil
}

// startIntimacy is the affinity a ship of template is obtained with.
func startIntimacy(template uint32) uint32 {
	if intimacy, ok := startIntimacies[template]; ok {
		return intimacy
	}
	return newShipIntimacy
}
