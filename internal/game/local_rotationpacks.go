//go:build !core

package game

// A rotation's packs (local, 2026-11-29).
// The client builds its gem shop from its own tables and dates, so an old
// event's packs never show; they are
// bought with "$ pack <id>" in the world chat (extrapacks.go). Every gem
// pack of the 15 rotations is in extra_packs.json already (the event ones
// are generic: Limited Build Supplies, Decor Tokens...), so what was
// missing is knowing their ids: `events check` and the startup log (with a
// rotation active) list them.
//
//   - gem packs: the rotation's shop_template rows of genre gift_package;
//   - real-money packs: pay_data_display (server/, as freepacks.go reads
//     it) rows starting the day one of the
//     rotation's events or shop rows started (the event's own packs, a
//     guess by date: no table ties them to an event);
//   - the skin shop rows (skin_shop, skin_shop_timelimit: skins, or
//     rentals paid with the event's skin tickets) are only counted:
//     dar-todo.mjs gives every skin.

import (
	"encoding/json"
	"fmt"
)

type rotationPack struct {
	id    uint32
	name  string
	price int  // gems, 0 for a real-money pack (mailed free here)
	sold  bool // in extra_packs.json: "$ pack <id>" sells it
}

func (pack rotationPack) String() string {
	text := fmt.Sprintf("%d %s", pack.id, pack.name)
	if pack.price > 0 {
		text += fmt.Sprintf(" (%d gems)", pack.price)
	}
	if !pack.sold {
		text += " [not in extra_packs.json]"
	}
	return text
}

type rotationPackList struct {
	gift, pay []rotationPack
	skins     int
}

// tableStart is a table time's start day (YYYY-MM-DD), "" for "always",
// "stop" or a window it can't read. It takes [[[y,m,d],[h,m,s]], [...]] and
// ["timer", [[y,m,d],[h,m,s]], [...]].
func tableStart(raw json.RawMessage) string {
	var window []json.RawMessage
	if json.Unmarshal(raw, &window) != nil || len(window) == 0 {
		return ""
	}
	var kind string
	if json.Unmarshal(window[0], &kind) == nil {
		window = window[1:]
	}
	if len(window) == 0 {
		return ""
	}
	var start [][]int
	if json.Unmarshal(window[0], &start) != nil || len(start) == 0 || len(start[0]) < 3 {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", start[0][0], start[0][1], start[0][2])
}

// rotationPacksMailed is the settings key keeping, per commander, the
// rotation activation whose packs were mailed ("<rotation>:<activated_at>").
const rotationPacksMailed = "local_rotation_packs_mailed_%d"

