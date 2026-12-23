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
//     rentals paid with the event's skin tickets) are only counted.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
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

// rotationPacks lists a rotation's packs.
func rotationPacks(rotation gamedata.RotationEntry) (rotationPackList, error) {
	var list rotationPackList
	shop, err := gamedata.Table[struct {
		Genre       string          `json:"genre"`
		ResourceNum int             `json:"resource_num"`
		EffectArgs  json.RawMessage `json:"effect_args"`
		Time        json.RawMessage `json:"time"`
	}]("shop_template")
	if err != nil {
		return list, err
	}
	// pay_data_display is the client's table kept in server/ (freepacks.go)
	var pay map[string]struct {
		Name string          `json:"name"`
		Time json.RawMessage `json:"time"`
	}
	if raw, err := gamedata.ServerFile("pay_data_display.json"); err != nil {
		return list, err
	} else if raw != nil {
		if err := json.Unmarshal(raw, &pay); err != nil {
			return list, fmt.Errorf("server/pay_data_display.json: %w", err)
		}
	}
	extra, _ := extraPacks()
	starts := map[string]bool{}
	for _, event := range rotation.Events {
		if event.OfficialStart != "" {
			starts[event.OfficialStart] = true
		}
		for _, id := range event.Tables["shop_template"] {
			row, ok := shop[id]
			if !ok {
				continue
			}
			if start := tableStart(row.Time); start != "" {
				starts[start] = true
			}
			switch {
			case strings.HasPrefix(row.Genre, "gift_package"):
				name := fmt.Sprintf("Pack %d", id)
				if items := gamedata.IDs(row.EffectArgs); len(items) > 0 && itemNames()[items[0]] != "" {
					name = strings.TrimSpace(itemNames()[items[0]])
				}
				list.gift = append(list.gift, rotationPack{id: id, name: name, price: row.ResourceNum, sold: slices.Contains(extra.Gift, id)})
			case strings.HasPrefix(row.Genre, "skin_shop"):
				list.skins++
			}
		}
	}
	// a row of the shop carries the date the rotation's window opened, or, of a
	// rotation that isn't on, the one of a later run: a pack that came out that
	// day is of another rotation
	config, _, _, err := gamedata.ReadRotation()
	if err != nil {
		return list, err
	}
	first, end, dated := gamedata.RotationPeriod(config, rotation)
	for key, row := range pay {
		id, err := strconv.ParseUint(key, 10, 32)
		if err != nil || !starts[tableStart(row.Time)] {
			continue
		}
		if start, ok := tableWindowStart(row.Time); ok && dated && (start.Before(first) || !start.Before(end)) {
			continue
		}
		list.pay = append(list.pay, rotationPack{id: uint32(id), name: strings.TrimSpace(row.Name), sold: slices.Contains(extra.Pay, uint32(id))})
	}
	slices.SortFunc(list.gift, func(a, b rotationPack) int { return int(a.id) - int(b.id) })
	slices.SortFunc(list.pay, func(a, b rotationPack) int { return int(a.id) - int(b.id) })
	return list, nil
}

// logRotationPacks logs the active rotation's packs at startup, the ids to
// type after "$ pack".
func logRotationPacks() {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" {
		return
	}
	rotation, found := config.Find(config.Active)
	if !found {
		return
	}
	list, err := rotationPacks(rotation)
	if err != nil {
		logger.WithFields("RotationPacks").Warn(err.Error())
		return
	}
	joined := func(packs []rotationPack) string {
		var parts []string
		for _, pack := range packs {
			parts = append(parts, pack.String())
		}
		return strings.Join(parts, ", ")
	}
	logger.WithFields("RotationPacks").Info(fmt.Sprintf("rotation %s, buy with \"$ pack <id>\" in the world chat: gem packs %s; real-money packs (free) %s; %d skin shop rows (every skin is given already)",
		rotation.ID, joined(list.gift), joined(list.pay), list.skins))
}

// rotationPacksMailed is the settings key keeping, per commander, the
// rotation activation whose packs were mailed ("<rotation>:<activated_at>").
const rotationPacksMailed = "local_rotation_packs_mailed_%d"

// mailRotationPacks mails the active rotation's packs, once per activation
// (extra_packs.json "rotation_mail", asked for on 2026-11-29: "the boxes by
// mail at the start of each event, with everything the packs hold"): each gem
// pack's box free, each real-money pack's contents as "$ pack" gives them
// (freepacks.go). Run at login; a rotation activated again (events use) is
// mailed again. It returns how many packs were mailed.
func (tx *Tx) mailRotationPacks() (int, error) {
	config, err := extraPacks()
	if err != nil || !config.Enabled || !config.RotationMail {
		return 0, nil
	}
	rotations, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || rotations.Active == "" {
		return 0, nil
	}
	rotation, found := rotations.Find(rotations.Active)
	if !found {
		return 0, nil
	}
	key := fmt.Sprintf(rotationPacksMailed, tx.commanderID)
	mark := rotations.Active + ":" + rotations.ActivatedAt
	raw, err := tx.GetLocalSetting(tx.ctx, key)
	if err != nil || string(raw) == mark {
		return 0, err
	}
	list, err := rotationPacks(rotation)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, pack := range list.gift {
		goods, ok := shopTemplate[pack.id]
		if !ok || goods.target == 0 || goods.Num <= 0 || !mailStorable(goods.Type, goods.target) {
			continue
		}
		box := &protobuf.DROPINFO{Type: proto.Uint32(goods.Type), Id: proto.Uint32(goods.target), Number: proto.Uint32(uint32(goods.Num))}
		mail := Mail{
			Title:       pack.name,
			Sender:      "Shop",
			Content:     fmt.Sprintf("Event pack (rotation %s), free when the rotation starts. It cost %d gems in the shop.", rotation.ID, pack.price),
			Attachments: []*protobuf.DROPINFO{box},
		}
		if err := tx.SendMail(mail); err != nil {
			return sent, err
		}
		sent++
	}
	for _, pack := range list.pay {
		purchase, ok := openFreePack(pack.id)
		if !ok {
			continue
		}
		if _, err := tx.applyFreePack(purchase); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, tx.SetLocalSetting(tx.ctx, key, []byte(mark))
}
