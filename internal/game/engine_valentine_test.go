package game

import (
	"context"
	"testing"
	"time"
)

// TestEngine_SanValentine_Mail: with the 2024 Valentine's activity (5201,
// type 29) open, on login the main secretary's gift arrives once by mail
// (without a secretary with a letter, Akashi's, the activity's ship): the
// letter in the text and Valentine Gift 44002 as a type 19 attachment with
// the ship's group; on claiming it, the gift stays in the bag and the group
// in item_misc_list.
func TestEngine_SanValentine_Mail(t *testing.T) {
	v, ok := valentineActivities()[5201]
	if !ok || v.year != 2024 || v.gift != 44002 || v.fallback != 31201 {
		t.Fatalf("5201: %+v", v)
	}
	openTestActivity(t, 5201, activityTypeLoveLetter)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	for range 2 {
		if err := game.valentineMails(ctx, c, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	mails, err := game.DB.ListInboxMails(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	var gifts int
	var group uint32
	for _, m := range mails {
		for _, a := range m.Attachments {
			if a[0] == dropTypeLoveLetter && a[1] == 44002 {
				gifts++
				group = a[2]
				if m.Content == "" {
					t.Error("the mail does not bring the letter")
				}
			}
		}
	}
	if gifts != 1 || group == 0 {
		t.Fatalf("mails with the gift: %d (group %d)", gifts, group)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeLoveLetter, 44002, group}})) })
	list, err := itemMiscList(ctx, game.DB.Queries, c.ID)
	if err != nil || len(list) != 1 || list[0].GetId() != 44002 || list[0].GetData() != group {
		t.Errorf("item_misc_list: %v %v", list, err)
	}
}

// TestEngine_SanValentine_OldFormat: 2020 (30321) brings only Akashi's group;
// the gift is the ship's own item (love_item[0] of its letter).
func TestEngine_SanValentine_OldFormat(t *testing.T) {
	v, ok := valentineActivities()[30321]
	if !ok || v.year != 2020 || v.gift != 0 || v.fallback != 31201 {
		t.Fatalf("30321: %+v", v)
	}
	group, letter, ok := valentineLetterGroup(v.fallback, v.year)
	if !ok {
		t.Fatal("Akashi without a 2020 letter")
	}
	theGift := valentineGift(v, group, letter)
	if theGift == nil || theGift.GetType() != dropTypeItem || theGift.GetId() != loverLetters[letter].LoveItem[0] {
		t.Errorf("gift of 2020: %v", theGift)
	}
}
