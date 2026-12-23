package game

// The New Year's gift of the secretary (activity type 134, LOVE_LETTER_MAIL):
// 6024, "New Year's Warmth", from February 17 to March 3 of 2026 on the EN
// server.
//
// What the client fixes [client: view/playervitae/pages/playervitaeshipspage.lua;
// controller/command/loveletter/acceptlovelettermailcommand.lua; model/vo/
// activity.lua readyToAchieveDic]: the button of the secretaries' page is there
// from the level in config_id on and while data1 is 0; CS_11202 cmd 1 asks for the
// gift, and 0 sets data1. Its texts say the rest: "The leftmost secretary shipgirl
// in your list will send a message to your mailbox", "A gift has been sent to your
// mailbox!" and, for the result 22, "This shipgirl cannot send you a New Year gift.
// Please change your Secretary shipgirl and try again."
//
// config_data has the shape of the Valentine's of 2022 on (valentinemail.go): a
// ship, Akashi, and the gift, 44004, a keepsake with the name of the one who gave
// it. It goes in the mail the same way, for that ship's group.
//
// Inferred: which ones can't send it, the ones without a love letter medal (a
// collab's, the special secretaries), who neither sent a Valentine's; Akashi isn't
// used, since the game tells to change the secretary instead.
//
// Not the official ones: the words of the mail. No source has them, and the client
// has no letters of 2026.

import (
	"context"
	"encoding/json"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const activityTypeLoveLetterMail = 134 // ActivityConst.ACTIVITY_TYPE_LOVE_LETTER_MAIL

var (
	errNewYearGiftSender = refusal{"the main secretary can't send a New Year's gift", 22} // spring_present_tips2
	errNewYearGiftTaken  = refusal{"the New Year's gift was sent, or the level isn't enough", resultFailed}
)

// The words of the mail are this server's own, the least they can say: the original
// ones aren't published.
const (
	newYearGiftTitle   = "New Year gift"
	newYearGiftContent = "A New Year gift from %s."
)

// newYearGift is the gift of config_data, [{2: a ship}, {2: the gift}].
func newYearGift(config activityConfig) uint32 {
	var data []map[string]uint32
	if json.Unmarshal(config.ConfigData, &data) != nil || len(data) < 2 {
		return 0
	}
	return data[1]["2"]
}

// newYearGiftSender is the ship group the gift is from, the main secretary's (the
// standard form's for a Muse ship or a Type II), and her name.
func (tx *Tx) newYearGiftSender() (uint32, string, error) {
	secretaries, err := tx.ListSecretaries(tx.ctx, tx.commanderID)
	if err != nil {
		return 0, "", err
	}
	if len(secretaries) == 0 {
		return 0, "", errNewYearGiftSender
	}
	ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: secretaries[0].ShipID, CommanderID: tx.commanderID})
	if err != nil {
		return 0, "", err
	}
	name := ship.Name
	if name == "" {
		name = shipStatistics[ship.TemplateID].Name
	}
	if character, ok := letterCharacter(shipGroup(ship.TemplateID)); ok {
		return character, name, nil
	}
	return 0, "", errNewYearGiftSender
}

// newYearGiftOperation is the secretaries' page's CS_11202: cmd 1 has the main
// secretary send her gift, once.
func (game *Game) newYearGiftOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		gift := newYearGift(config)
		if req.GetCmd() != 1 || gift == 0 {
			return errActivityUnhandled
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
		if err != nil {
			return err
		}
		if state.Data1 != 0 || commander.Level < config.ConfigID {
			return errNewYearGiftTaken
		}
		group, name, err := tx.newYearGiftSender()
		if err != nil {
			return err
		}
		if err := tx.SendMail(Mail{
			Title:       newYearGiftTitle,
			Sender:      name,
			Content:     fmt.Sprintf(newYearGiftContent, name),
			Attachments: []*protobuf.DROPINFO{dropInfo(dropTypeLoveLetter, gift, group)},
		}); err != nil {
			return err
		}
		state.Data1 = 1
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if refused(err) {
		logActivityRefusal(req, config, true, err)
		return client.Send(&protobuf.SC_11203{Result: result(err)}) // with its own code: 22 has its text
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: proto.Uint32(0)})
}
