package game

// Akashi's oath gifts: the furniture she mails when a commander has made an
// Oath with three, five and seven characters (JP wiki, ケッコン § 専用家具, with
// the three mails; EN wiki, Affinity § Furniture and Decorations: Kimono Hanger,
// Shrine and Maple Leaf Wallpaper). Nothing else gives the three. The JP page
// has the words of each mail, and what is here says the same: no source keeps
// the EN ones.
//
// The characters are the archive's entries with their Oath (marry_flag), which
// stay when the ship is gone.

import (
	"context"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	// oathGiftStore is the synthetic activity holding the Oaths of the last gift
	// mailed
	oathGiftStore = 990000010
	oathGiftList  = 1
)

type oathGift struct {
	oaths       uint32
	title, text string
	furniture   uint32
}

var oathGifts = []oathGift{
	{3, "Congratulations, nya!", "Congratulations on your Oath, Commander, nya! It's just a little something from Akashi, nya~", 12102},
	{5, "A gift for the newlyweds, nya!", "This is to celebrate the Commander's Oath, nya! Be happy, nya!\nAnd don't forget to come to Akashi's shop, nya♪", 12103},
	{7, "I'm jealous, nya...", "Seeing the Commander put a ring on another girl makes me a little jealous, nya...\nA-anyway, take this present from Akashi, nya!", 12002},
}

// mailOathGifts mails the gifts of the Oaths made since the last one mailed.
func (tx *Tx) mailOathGifts() error {
	groups, err := tx.ListShipGroups(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	oaths := uint32(0)
	for _, group := range groups {
		if group.MarryFlag != 0 {
			oaths++
		}
	}
	if oaths < oathGifts[0].oaths {
		return nil
	}
	stored, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, oathGiftStore, oathGiftList)
	if err != nil {
		return err
	}
	mailed := stored[0]
	for _, gift := range oathGifts {
		if gift.oaths <= mailed || oaths < gift.oaths {
			continue
		}
		if err := tx.SendMail(Mail{
			Title:       gift.title,
			Sender:      "Akashi",
			Content:     gift.text,
			Attachments: []*protobuf.DROPINFO{dropInfo(dropTypeFurniture, gift.furniture, 1)},
		}); err != nil {
			return err
		}
		mailed = gift.oaths
	}
	if mailed == stored[0] {
		return nil
	}
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, oathGiftStore, oathGiftList, 0, mailed)
}

// oathGiftsLogin mails, at login, the gifts of the Oaths made before they were
// sent.
func (game *Game) oathGiftsLogin(ctx context.Context, commanderID uint32) error {
	return game.DB.InTx(ctx, func(queries *db.Queries) error {
		return newTx(ctx, queries, commanderID).mailOathGifts()
	})
}
