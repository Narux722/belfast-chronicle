package game

// The Valentine's Day gift by mail (motor, 2026-12-06: the activity type 29,
// ACTIVITY_TYPE_LOVE_LETTER, of 2018 to 2025). The official server, at login
// while the activity runs, sends once the Valentine's gift of the main
// secretary (CN wiki, 情人节礼物/2024 and /2025: "登陆游戏会收获来自一份秘书舰的
// 情人节纪念礼 ... 纪念礼可在邮件内查收 ... 无法打开会一直作为纪念呆在仓库",
// "联动角色为秘书舰时情人节礼物会由明石送出"; EN wiki, Operation Valentine:
// "the old Valentine's Day system of simply receiving a letter in the mail
// from your main secretary"):
//   - the activity's config_data is [{2: the ship that sends it instead}, {2:
//     the gift}] (5201: Akashi 312011 and Valentine Gift 44002), its mark the
//     day of its year (20240206);
//   - the sender is the leftmost secretary; a ship without a letter that year
//     (a collab character, one without a lover_letter_content row) gives way
//     to the activity's own ship; a retrofit, μ or II form counts as the
//     ship whose letters list it (lover_character_template relate_group_id);
//   - the mail carries the letter's text (love_letters.json) and the gift as
//     a DROP_TYPE_LOVE_LETTER (19) drop: id the gift, number the ship group,
//     which the client keeps as the item's extra (Drop: addItemById(id, 1,
//     group); BagProxy.extraItemData, from SC_15001.item_misc_list). The gift
//     is then what LoveLetterGiftCollectLayer realizes (CS_12404).
// The groups each gift was given for are kept in a synthetic activity's
// lists (itemMiscStore: list the item, key the group, value how many) and
// sent at login as item_misc_list.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeLoveLetter = 29 // ActivityConst.ACTIVITY_TYPE_LOVE_LETTER
	dropTypeLoveLetter     = 19 // DROP_TYPE_LOVE_LETTER: id the gift, number the ship group
	// itemMiscStore keeps the ship group each Valentine gift was given for
	itemMiscStore = 990000006
)

// valentineActivity is what a type-29 activity says: its year, the gift (0
// in 2019 to 2021, when each ship sent its own gift item, the first of its
// letter's love_item) and the ship group that sends it when the secretary
// can't.
type valentineActivity struct {
	year, gift, fallback uint32
}

var valentineActivities = sync.OnceValue(func() map[uint32]valentineActivity {
	rows, err := gamedata.Table[struct {
		Type       uint32          `json:"type"`
		Mark       json.RawMessage `json:"mark"`
		ConfigData json.RawMessage `json:"config_data"`
	}]("activity_template")
	out := map[uint32]valentineActivity{}
	if err != nil {
		logger.WithFields("Valentine").Warn("activity_template: " + err.Error())
		return out
	}
	for id, row := range rows {
		if row.Type != activityTypeLoveLetter {
			continue
		}
		mark := uint32(luaNumber(row.Mark))
		var parts []map[string]uint32
		var groups []uint32
		switch {
		case json.Unmarshal(row.ConfigData, &parts) == nil && len(parts) >= 2:
			// 2022 on: [{2: the ship}, {2: the gift}]
			out[id] = valentineActivity{year: mark / 10000, fallback: shipGroup(parts[0]["2"]), gift: parts[1]["2"]}
		case json.Unmarshal(row.ConfigData, &groups) == nil && len(groups) > 0:
			// 2019 to 2021: [the ship group]; each ship's own gift item
			out[id] = valentineActivity{year: mark / 10000, fallback: groups[0]}
		}
	}
	return out
})

// valentineLetterGroup is the ship group whose letter of year a ship of
// group sends: its own, or the one whose relate_group_id lists it.
func valentineLetterGroup(group, year uint32) (uint32, uint32, bool) {
	if letter, ok := loveLetterByYear[[2]uint32{group, year}]; ok {
		return group, letter, true
	}
	for owner, character := range loverCharacters {
		if slices.Contains(character.RelateGroupID, group) {
			if letter, ok := loveLetterByYear[[2]uint32{owner, year}]; ok {
				return owner, letter, true
			}
		}
	}
	return 0, 0, false
}

// valentineSender is the ship group that sends the gift, its letter and its
// name: the main secretary's, or the activity's own ship.
func (tx *Tx) valentineSender(valentine valentineActivity) (group, letter uint32, name string, err error) {
	secretaries, err := tx.ListSecretaries(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, 0, "", err
	}
	if len(secretaries) > 0 {
		ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: secretaries[0].ShipID, CommanderID: tx.commanderID})
		if err == nil {
			if g, l, ok := valentineLetterGroup(shipGroup(ship.TemplateID), valentine.year); ok {
				name := ship.Name
				if name == "" {
					name = shipStatistics[ship.TemplateID].Name
				}
				return g, l, name, nil
			}
		}
	}
	g, l, ok := valentineLetterGroup(valentine.fallback, valentine.year)
	if !ok {
		return 0, 0, "", fmt.Errorf("no letter of %d for the fallback ship group %d", valentine.year, valentine.fallback)
	}
	return g, l, shipStatistics[valentine.fallback*10+1].Name, nil
}

// valentineMails sends, at login, the gift of each Valentine's activity
// running that wasn't sent yet (data1 1 once sent).
func (game *Game) valentineMails(ctx context.Context, commander db.Commander, now time.Time) error {
	for _, config := range openActivities(now) {
		valentine, ok := valentineActivities()[config.ID]
		if config.Type != activityTypeLoveLetter || !ok {
			continue
		}
		err := game.DB.InTx(ctx, func(queries *db.Queries) error {
			tx := newTx(ctx, queries, commander.ID)
			state, err := activityState(ctx, queries, commander.ID, config)
			if err != nil || state.Data1 != 0 {
				return err
			}
			group, letter, name, err := tx.valentineSender(valentine)
			if err != nil {
				logger.WithFields("Valentine", logger.FieldValue("act_id", config.ID)).Warn(err.Error())
				return nil
			}
			if _, err := SendMail(ctx, queries, commander.ID, Mail{
				Title:       fmt.Sprintf("Valentine's Day %d", valentine.year),
				Sender:      name,
				Content:     loveLetterTexts[letter],
				Attachments: []*protobuf.DROPINFO{valentineGift(valentine, group, letter)},
			}, now); err != nil {
				return err
			}
			state.Data1 = 1
			return queries.SaveActivity(ctx, db.SaveActivityParams(state))
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// addLoveLetterGift puts a Valentine gift in the bag, given for group.
func (tx *Tx) addLoveLetterGift(item, group uint32) error {
	if err := tx.AddItem(item, 1); err != nil {
		return err
	}
	stored, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, itemMiscStore, item)
	if err != nil {
		return err
	}
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, itemMiscStore, item, group, stored[group]+1)
}

// itemMiscList is SC_15001.item_misc_list: each gift once per group it was
// given for.
func itemMiscList(ctx context.Context, queries *db.Queries, commanderID uint32) ([]*protobuf.ITEMMISC, error) {
	rows, err := queries.ListActivityKeyValues(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	var list []*protobuf.ITEMMISC
	for _, row := range rows {
		if row.ActivityID != itemMiscStore {
			continue
		}
		for range row.Value {
			list = append(list, &protobuf.ITEMMISC{Id: proto.Uint32(row.ListKey), Data: proto.Uint32(row.ItemKey)})
		}
	}
	return list, nil
}

// valentineGift is the gift of a ship group's letter: the year's Valentine
// Gift for that group (drop type 19), or, in 2019 to 2021, the ship's own
// gift item.
func valentineGift(valentine valentineActivity, group, letter uint32) *protobuf.DROPINFO {
	if valentine.gift != 0 {
		return dropInfo(dropTypeLoveLetter, valentine.gift, group)
	}
	if items := loverLetters[letter].LoveItem; len(items) > 0 {
		return dropInfo(dropTypeItem, items[0], 1)
	}
	return nil
}
