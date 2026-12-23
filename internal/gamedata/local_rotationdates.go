//go:build !core

package gamedata

// Some event pages keep a date of their own in config_client, besides their
// activity's window: the Black Friday pages (30853, 5081), the day their shop's
// sale ends, after which their button answers that the event is over
// [client: BlackFridayPage endTime]. In a rotation it is the official one, years
// gone, so it moves to the rotation's end with the window. The first one (100004,
// 2021) has it as the page wrote it then, the date alone where today's page reads a
// list that starts with it, and failed on it.
//
// The portrait frame pages of the Calls to Arms of 2021 and 2022 keep the window of
// their second phase, the one with the frame's missions [client:
// FrameTemplatePage OnFirstFlush, inTime(config_client)]: past, the page stays in
// the first one, without its button. The two phases run together here.
//
// The main page of an event since 2025 does the same with a skin: its Shop button
// shows the days left of one it names, and one without an end (the skins are
// always on sale here) reads as a sale that ended [client: DALMainPage updateUI].
// Those skins are sold in the rotation's window, as they were in the event's.

import (
	"encoding/json"
	"slices"
)

// pageSkinsInCode are the shop_template rows of the pages that name their skin in
// their code and not in config_client.shopItemID [client: local var_0_1 of each].
var pageSkinsInCode = map[string]uint32{
	"FulankelinMainPage":     71122,
	"HeLanMainPage":          71132,
	"HeLanMainRePage":        71132,
	"TrinidadMainPage":       71136,
	"ZengKeMainPage":         71151,
	"SecretsAbyssMainPage":   71165,
	"TianYuTianYuanMainPage": 71207,
	"SailingShip3MainPage":   71226,
}

// pageSkins are the skins the open activities' pages look at.
func pageSkins(open []uint32, rows map[uint32]map[string]json.RawMessage) []uint32 {
	var skins []uint32
	for _, id := range open {
		var page struct {
			Class string `json:"class_name"`
		}
		var settings struct {
			Skin uint32 `json:"shopItemID"`
		}
		_ = json.Unmarshal(rows[id]["page_info"], &page)         // "" without a page
		_ = json.Unmarshal(rows[id]["config_client"], &settings) // a list or "" when it names none
		for _, skin := range []uint32{settings.Skin, pageSkinsInCode[page.Class]} {
			if skin != 0 && !slices.Contains(skins, skin) {
				skins = append(skins, skin)
			}
		}
	}
	slices.Sort(skins)
	return skins
}

// pageDates are the rules that move those dates of the open activities.
func pageDates(rotation string, open []uint32, rows map[uint32]map[string]json.RawMessage, end [2][3]int) []Rule {
	moved, _ := json.Marshal(end)
	var rules []Rule
	for _, id := range open {
		var settings []json.RawMessage
		if json.Unmarshal(rows[id]["config_client"], &settings) != nil || len(settings) == 0 {
			continue
		}
		var client json.RawMessage
		switch {
		case isDate(rows[id]["config_client"]):
			client, _ = json.Marshal([]json.RawMessage{moved})
		case isWindow(settings):
			client = json.RawMessage(`"always"`)
		case isDate(settings[0]):
			settings[0] = moved
			client, _ = json.Marshal(settings)
		default:
			continue
		}
		rules = append(rules, Rule{
			Comment: "rotation " + rotation + ": the date of the page",
			IDs:     []uint32{id},
			Set:     map[string]json.RawMessage{"config_client": client},
		})
	}
	return rules
}

// isWindow says whether a config_client is only a window: ["timer", start, end], or
// the two moments, as the game's clock reads both [client: TimeMgr inTime].
func isWindow(settings []json.RawMessage) bool {
	if len(settings) == 3 && string(settings[0]) == `"timer"` {
		settings = settings[1:]
	}
	return len(settings) == 2 && isDate(settings[0]) && isDate(settings[1])
}

// isDate says whether a value is a [[year, month, day], [hour, minute,
// second]], as the client's tables write a moment.
func isDate(raw json.RawMessage) bool {
	var date [][]int
	return json.Unmarshal(raw, &date) == nil && len(date) == 2 && len(date[0]) == 3 && len(date[1]) == 3 && date[0][0] >= 2017
}
