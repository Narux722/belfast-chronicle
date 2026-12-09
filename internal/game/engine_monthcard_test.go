package game

import (
	"context"
	"testing"
	"time"
)

// TestEngine_TradeLicense: the monthly card (pay_data_display row 1,
// extra_service 2) on buying it stays in card_list with the client's expiry
// (the next midnight + 28 days), sends the day's package (1 cube, 1000
// coins, 200 oil), cannot be bought again until the last week, and each day
// that goes by sends one more package, only once per day.
func TestEngine_TradeLicense(t *testing.T) {
	config := monthCard()
	if config.id != 1 || config.limitArg != 7 || len(config.daily) != 3 {
		t.Fatalf("card: %+v", config)
	}
	game := newGame(t)
	now := time.Now()
	c := newTestCommander(t, game.DB, now)
	ctx := context.Background()
	bundles := func() int {
		mails, err := game.DB.ListInboxMails(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, m := range mails {
			if m.Title == "Trade License" {
				n++
			}
		}
		return n
	}
	var bought bool
	inTx(t, game, c.ID, func(tx *Tx) (err error) { bought, err = tx.buyMonthCard(now); return err })
	if !bought {
		t.Fatal("the first purchase was not made")
	}
	cards, err := monthCardInfo(ctx, game.DB.Queries, c.ID)
	if err != nil || len(cards) != 1 || cards[0].GetType() != vipCardMonth {
		t.Fatalf("card_list: %v %v", cards, err)
	}
	if want := uint32(nextDay(now).Unix() + monthCardFirst); cards[0].GetLeftDate() != want {
		t.Errorf("left_date %d, expected %d", cards[0].GetLeftDate(), want)
	}
	if got := bundles(); got != 1 {
		t.Errorf("after buying: %d packages, expected 1", got)
	}
	inTx(t, game, c.ID, func(tx *Tx) (err error) { bought, err = tx.buyMonthCard(now); return err })
	if bought {
		t.Error("it could be bought again with 29 days ahead")
	}
	in3 := now.Add(3 * 24 * time.Hour)
	inTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			if _, err := tx.monthCardMails(in3); err != nil {
				return err
			}
		}
		return nil
	})
	if got := bundles(); got != 4 {
		t.Errorf("three days later: %d packages, expected 4", got)
	}
	lastWeek := now.Add(24 * 24 * time.Hour)
	inTx(t, game, c.ID, func(tx *Tx) (err error) { bought, err = tx.buyMonthCard(lastWeek); return err })
	if !bought {
		t.Error("in the last week it could not be extended")
	}
	if cards, _ := monthCardInfo(ctx, game.DB.Queries, c.ID); len(cards) != 1 || cards[0].GetLeftDate() != uint32(nextDay(now).Unix()+monthCardFirst+monthCardLength) {
		t.Errorf("extendida: %v", cards)
	}
}
