package game

// Akashi's gifts: her affection (charge.go) brings a mail with a present the
// first time it reaches most of its levels.
//
// The thresholds are the client's (pay_level_award: 6 of affection for level 1
// up to 1500 for level 25, whose own threshold nothing else in the client
// uses). What each level gives is the EN wiki's (Akashi's Shop § Akashi's
// Gifts), the CN wiki's (明石的礼物) and the JP wiki's (ショップ, 明石のプレゼント),
// which agree on the 21; levels 6, 14, 20 and 23 give nothing. The JP and CN
// pages have each mail's words, and what is here says the same: no source
// keeps the EN ones.
//
// The JP page says a mail may take a while to come; here it comes at once.
// Buying with gems raises her affection too in the official game, by an amount
// no source gives: here only the taps do.

import (
	"context"
	"sync"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const (
	// akashiGiftStore is the synthetic activity holding the last level whose
	// gift was mailed (monthcard.go uses 990000007)
	akashiGiftStore = 990000008
	akashiGiftList  = 1
)

// akashiGift is the mail of a level: its words and its present, [type, id,
// count].
type akashiGift struct {
	level       uint32
	title, text string
	present     [3]uint32
}

const (
	itemQuickFinisher  = 15003
	itemRoyalGourmet   = 50005
	itemMysteryBoxT3   = 54033 // "Mystery T3 Tech Pack": one of the four T3 Tech Packs
	itemMysteryBoxT4   = 54034
	shipUniversalBulin = 100001
	shipPrototypeBulin = 100011
)

var akashiGifts = []akashiGift{
	{1, "Nice to meet you, nya", "I'm Akashi, the face of this shop, nya. I'll be in your care from now on, nya!", [3]uint32{dropTypeResource, ResourceGold, 300}},
	{2, "Thank you for your custom, nya", "Thank you for supporting my little shop, Commander. Come by often, nya!", [3]uint32{dropTypeItem, itemQuickFinisher, 2}},
	{3, "Come again, nya", "Next time, come to the shop to see Akashi again, nya!", [3]uint32{dropTypeItem, itemMysteryBoxT3, 1}},
	{4, "You're a good person, nya", "The Commander is a good person, nya. Akashi is at the shop, ready to welcome you at any time, nya.", [3]uint32{dropTypeItem, itemWisdomCube, 3}},
	{5, "We're friends, nya", "Even when there is nothing you want to buy, come and play with Akashi, nya!\nP.S. If you did buy something, Akashi would be even happier, nya...", [3]uint32{dropTypeResource, ResourceOil, 500}},
	{7, "Stocktaking, nya", "I found these while putting the stock in order, so they're for you, Commander. It's n-not that I had nowhere to put them, nya!", [3]uint32{dropTypeItem, itemRoyalGourmet, 5}},
	{8, "Customer survey, nya", "What does the Commander like, nya? Tell Akashi next time.\nWhat Akashi likes best is shiny coins and salvaged supplies, nya!", [3]uint32{dropTypeItem, itemMysteryBoxT4, 1}},
	{9, "With gratitude, nya", "Thank you so much for everything, Commander, nya.", [3]uint32{dropTypeShip, shipUniversalBulin, 1}},
	{10, "A bonus, nya", "This is a bonus for the Commander who always supports Akashi's business, nya!", [3]uint32{dropTypeResource, ResourceDormMoney, 100}},
	{11, "Something for your hard work, nya", "You've been working hard, nya. Please accept this from Akashi.", [3]uint32{dropTypeItem, itemRoyalGourmet, 8}},
	{12, "A little extra, nya", "A little extra for the Commander who keeps coming by. Please go on supporting Akashi's shop, nya.", [3]uint32{dropTypeResource, ResourceOil, 700}},
	{13, "Thanks as always, nya", "Thank you for supporting Akashi all this time, Commander, nya. Akashi is waiting for you at the shop, nya.", [3]uint32{dropTypeItem, itemMysteryBoxT4, 1}},
	{15, "A present for the Commander, nya", "This is a present for you, Commander, nya. Akashi bought it with her own pocket money, so be grateful, nya!", [3]uint32{dropTypeResource, ResourceGold, 6000}},
	{16, "Behind you all the way, nya", "Akashi's shop always has the Commander's back, nya! Whatever you're short of, come and buy it from Akashi, nya!", [3]uint32{dropTypeResource, ResourceDormMoney, 100}},
	{17, "Maintenance, nya", "Equipment needs regular maintenance to keep running, nya. Do you need some too, Commander? Then leave it to Akashi, nya!", [3]uint32{dropTypeShip, shipUniversalBulin, 1}},
	{18, "Just checking in, nya", "Haven't you been coming to the shop less often lately, nya? Did you know that a cat can die of loneliness, nya?\nP.S. If the Commander doesn't come, the shop's sales are in danger, nya...", [3]uint32{dropTypeResource, ResourceOil, 1000}},
	{19, "A crisis, nya", "Akashi can't go on, nya... It's an economic crisis, nya... The Commander has to save me... Come to the shop soon (with your wallet), nya...", [3]uint32{dropTypeItem, itemRoyalGourmet, 12}},
	{21, "Take a break, nya", "The Commander has to rest as well as work, nya! When you want to take it easy, come and play with Akashi at the shop, nya!", [3]uint32{dropTypeResource, ResourceGold, 9000}},
	{22, "At ease, nya", "When the Commander is in the shop, Akashi feels at ease, nya... So... come and see Akashi more often, nya!", [3]uint32{dropTypeShip, shipPrototypeBulin, 1}},
	{24, "Am I ill?", "When the Commander comes to the shop, Akashi feels hot and her heart beats faster, nya... Is Akashi ill, nya?", [3]uint32{dropTypeResource, ResourceDormMoney, 300}},
	{25, "I like you best!", "Akashi likes the Commander('s wallet) best, nya! Leave your logistics to Akashi from now on too, nya!", [3]uint32{dropTypeItem, itemMysteryBoxT4, 5}},
}

// akashiGiftExp is the affection each level takes (pay_level_award).
var akashiGiftExp = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		Exp uint32 `json:"exp"`
	}]("pay_level_award")
	if err != nil {
		logger.WithFields("Akashi").Warn("pay_level_award: " + err.Error())
	}
	levels := make(map[uint32]uint32, len(rows))
	for level, row := range rows {
		levels[level] = row.Exp
	}
	return levels
})

// mailAkashiGifts mails the gifts of the levels exp reached since the last one
// mailed.
func (tx *Tx) mailAkashiGifts(exp uint32) error {
	stored, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, akashiGiftStore, akashiGiftList)
	if err != nil {
		return err
	}
	mailed := stored[0]
	for _, gift := range akashiGifts {
		needed, known := akashiGiftExp()[gift.level]
		if gift.level <= mailed || !known || exp < needed {
			continue
		}
		if err := tx.SendMail(Mail{
			Title:       gift.title,
			Sender:      "Akashi",
			Content:     gift.text,
			Attachments: resolveContent(nil, gift.present[0], gift.present[1], gift.present[2]),
		}); err != nil {
			return err
		}
		mailed = gift.level
	}
	if mailed == stored[0] {
		return nil
	}
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, akashiGiftStore, akashiGiftList, 0, mailed)
}

// akashiGiftsLogin mails, at login, the gifts of the levels a commander
// reached before they were sent.
func (game *Game) akashiGiftsLogin(ctx context.Context, commanderID uint32) error {
	exp, err := chargeExp(ctx, game.DB.Queries, commanderID)
	if err != nil || exp == 0 {
		return err
	}
	return game.DB.InTx(ctx, func(queries *db.Queries) error {
		return newTx(ctx, queries, commanderID).mailAkashiGifts(exp)
	})
}
