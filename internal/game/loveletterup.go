package game

// motor: the Sweet Memories delegation (activity type 133, LOVE_LETTER_UP):
// 50400, the Valentine's event of 2026 that raises a character's
// love letter medal.
//
// What the client fixes [cliente: model/vo/activityvos/loveletteractivity.lua;
// model/vo/drop.lua (virtual_type 30); model/vo/loveletter.lua (AddExp);
// view/loveletter/loveletterselectcharconfirmmediator.lua;
// controller/command/activity/activityoperationcommand.lua (LOVE_LETTER_UP)]:
//   - data1 is the character chosen (a lover_character_template group), data3
//     how many times it was chosen, at most config_data[3]; CS_11202 cmd 1
//     chooses arg1 (the page doesn't ask for the one already chosen);
//   - a drop of a virtual_type 30 item whose link_id is the activity is exp
//     for the chosen character's medal, up to the medal's exp_upper_limit.
//     Of the item config_data[1] only config_data[2] a day since the start
//     counts (data2 is what counted so far); the other items have no such
//     limit. The medal levels up with its own request (CS_12408,
//     loveletters.go).
//
// The Valentine's mails aren't here: type 29 (2019 to 2025) is
// valentinemail.go, its letters' text love_letters.json; type 134 isn't done.

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeLoveLetterUp = 133 // ACTIVITY_TYPE_LOVE_LETTER_UP
	vitemTypeLoveLetterExp   = 30  // item_virtual_data_statistics.virtual_type
)

var errLoveLetterTarget = refusal{"not a character with a love letter medal, the one chosen already, or no changes left", resultFailed}

// loveLetterUpRules is config_data: {the item with a daily limit, how much of
// it counts a day, how many times the character can be chosen}.
type loveLetterUpRules struct {
	limited, perDay, changes uint32
}

func loveLetterUpRulesOf(config activityConfig) loveLetterUpRules {
	var data []uint32
	_ = json.Unmarshal(config.ConfigData, &data)
	if len(data) < 3 {
		return loveLetterUpRules{}
	}
	return loveLetterUpRules{limited: data[0], perDay: data[1], changes: data[2]}
}

// loveLetterExpItems are the virtual_type 30 items, by item: the delegation
// (their link_id) they give exp in.
var loveLetterExpItems = sync.OnceValue(func() map[uint32]uint32 {
	rows, _ := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	items := map[uint32]uint32{}
	for id, row := range rows {
		if row.VirtualType == vitemTypeLoveLetterExp && activityConfigs[row.LinkID].Type == activityTypeLoveLetterUp {
			items[id] = row.LinkID
		}
	}
	return items
})

// addLoveLetterExp is a drop of a delegation's exp item: exp for the medal of
// the character chosen, as the client adds it. Without a delegation running
// or a character chosen it is kept as any other virtual item.
func (tx *Tx) addLoveLetterExp(id, count uint32, now time.Time) error {
	config, open := openActivity(loveLetterExpItems()[id], now)
	if !open {
		return tx.AddVirtualItem(id, count)
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	character, known := loverCharacters[state.Data1]
	if state.Data1 == 0 || !known {
		return tx.AddVirtualItem(id, count)
	}
	rules := loveLetterUpRulesOf(config)
	limited := id == rules.limited
	if limited {
		// LoveLetterActivity:FilterExp
		allowed := rules.perDay * uint32(max(activityDayIndex(config, now), 1))
		count = min(count, allowed-min(allowed, state.Data2))
	}
	medals, err := tx.ListLoveLetterMedals(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	medal := db.ListLoveLetterMedalsRow{GroupID: state.Data1}
	for _, row := range medals {
		if row.GroupID == state.Data1 {
			medal = row
		}
	}
	// LoveLetter:AddExp
	added := min(count, character.ExpUpperLimit-min(character.ExpUpperLimit, medal.Exp))
	if added == 0 {
		return nil
	}
	if err := tx.SetLoveLetterMedal(tx.ctx, db.SetLoveLetterMedalParams{CommanderID: tx.commanderID, GroupID: medal.GroupID, Exp: medal.Exp + added, Level: medal.Level}); err != nil {
		return err
	}
	if !limited {
		return nil
	}
	state.Data2 += added
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// loveLetterUpOperation is CS_11202 cmd 1: the character chosen.
func (game *Game) loveLetterUpOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	err := game.tx(ctx, client, func(tx *Tx) error {
		if req.GetCmd() != 1 {
			return errActivityUnhandled
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		group := req.GetArg1()
		if character, known := loverCharacters[group]; !known || character.ExpUp == 0 || group == state.Data1 || state.Data3 >= loveLetterUpRulesOf(config).changes {
			return errLoveLetterTarget
		}
		state.Data1 = group
		state.Data3++
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: result(nil)})
}
