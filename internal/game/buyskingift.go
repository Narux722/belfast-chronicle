package game

// motor: the gift for owning outfits (activity type 138, BUY_SKIN_GIVE_GIFT),
// in the client from 9.4.87 on: a page and a notice on the main screen with a
// list of outfits, and a prize for having enough of them.
//
// What the client fixes [client: model/vo/activityvos/buyskingivegiftactivity.lua;
// controller/command/activity/buyskingivegiftcommand.lua]:
//   - config_data is [how many, the prize [type, id, count], the outfits];
//   - an outfit counts when it is the commander's for good (hasNonLimitSkin:
//     owned, not one that ends), however it was obtained;
//   - CS_11202 cmd 1 takes the prize, once: data1 = 1.

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const activityTypeBuySkinGift = 138 // ACTIVITY_TYPE_BUY_SKIN_GIVE_GIFT

var (
	errSkinGiftTaken = refusal{"the outfits' gift was taken already", resultFailed}
	errSkinGiftFew   = refusal{"not enough outfits for their gift", resultFailed}
)

// skinGift is the activity's config_data.
type skinGift struct {
	need  int
	prize []uint32 // type, id, count
	skins []uint32
}

func readSkinGift(raw json.RawMessage) (gift skinGift, ok bool) {
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) != nil || len(parts) < 3 {
		return gift, false
	}
	ok = json.Unmarshal(parts[0], &gift.need) == nil && json.Unmarshal(parts[1], &gift.prize) == nil &&
		json.Unmarshal(parts[2], &gift.skins) == nil && len(gift.prize) == 3
	return gift, ok
}

// owned is how many of the outfits are among skins for good.
func (gift skinGift) owned(skins []db.ListSkinsRow) int {
	n := 0
	for _, skin := range skins {
		if skin.EndTime == 0 && slices.Contains(gift.skins, skin.SkinID) {
			n++
		}
	}
	return n
}

// skinGiftOperation is the page's CS_11202.
func (game *Game) skinGiftOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		gift, ok := readSkinGift(config.ConfigData)
		if req.GetCmd() != 1 || !ok {
			return errActivityUnhandled
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		if state.Data1 != 0 {
			return errSkinGiftTaken
		}
		skins, err := tx.ListSkins(tx.ctx, db.ListSkinsParams{CommanderID: tx.commanderID, Now: time.Now().Unix()})
		if err != nil {
			return err
		}
		if gift.owned(skins) < gift.need {
			return errSkinGiftFew
		}
		drops := resolveMysteryDrops(mergeDrop(nil, gift.prize[0], gift.prize[1], gift.prize[2])) // motor: mysterydrops.go
		if err := tx.grantDrops(drops); err != nil {
			return err
		}
		reply.AwardList = drops
		state.Data1 = 1
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
