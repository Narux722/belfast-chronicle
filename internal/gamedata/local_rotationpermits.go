//go:build !core

package gamedata

// The Handover Permits an event's points give last until the event ends: the
// client's rows say it with the date of the official run or with an activity of
// its own [client: model/vo/chapterauto/chapterautoticket.lua
// GetExpireTimeByArg]. In a rotation the date is long gone and that activity may
// be closed, and a permit that already expired is thrown away when it is given.
// The ones an open page gives last as long as that page, and their text says so.

import (
	"encoding/json"
	"slices"
	"strings"
)

// permitKinds are the virtual types of the permits (Operation Siren's, an hour
// more, the campaign's).
var permitKinds = []uint32{32, 33, 34}

// permitRules are the rules of the permits the open pages give.
func permitRules(rotation string, open []uint32) ([]Rule, error) {
	raw, err := tableWithRuns("activity_event_pt")
	if err != nil {
		return nil, err
	}
	pages, err := rows[struct {
		Drops [][]uint32 `json:"drop_client"`
	}](raw)
	if err != nil {
		return nil, err
	}
	if raw, err = tableWithRuns("item_virtual_data_statistics"); err != nil {
		return nil, err
	}
	items, err := rows[struct {
		Kind uint32 `json:"virtual_type"`
		Text string `json:"display"`
	}](raw)
	if err != nil {
		return nil, err
	}
	seen := map[uint32]bool{}
	var rules []Rule
	for _, page := range open {
		for _, drop := range pages[page].Drops {
			if len(drop) < 3 || seen[drop[1]] || !slices.Contains(permitKinds, items[drop[1]].Kind) {
				continue
			}
			seen[drop[1]] = true
			until, err := json.Marshal([]any{"act", page})
			if err != nil {
				return nil, err
			}
			set := map[string]json.RawMessage{"drop_arg": until}
			if use, _, dated := strings.Cut(items[drop[1]].Text, "Removed after"); dated {
				if set["display"], err = json.Marshal(use + "Removed after the event ends."); err != nil {
					return nil, err
				}
			}
			rules = append(rules, Rule{
				Comment: "rotation " + rotation + ": the Handover Permits of an open page last as long as it",
				IDs:     []uint32{drop[1]},
				Set:     set,
			})
		}
	}
	return rules, nil
}
