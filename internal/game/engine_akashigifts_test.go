package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// akashiMails are the titles and attachments of the commander's mails from
// Akashi, oldest first.
func akashiMails(t *testing.T, game *Game, commanderID uint32) (titles []string, presents []db.Drops) {
	t.Helper()
	mails, err := game.DB.ListInboxMails(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(mails, func(a, b db.Mail) int { return int(a.ID) - int(b.ID) })
	for _, mail := range mails {
		if mail.Sender == "Akashi" {
			titles, presents = append(titles, mail.Title), append(presents, mail.Attachments)
		}
	}
	return titles, presents
}

// setAffection leaves Akashi's affection at exp, with no tap today.
func setAffection(t *testing.T, game *Game, commanderID, exp uint32) {
	t.Helper()
	if err := game.DB.SaveChargeExp(context.Background(), db.SaveChargeExpParams{CommanderID: commanderID, Exp: exp}); err != nil {
		t.Fatal(err)
	}
}

// TestEngine_Akashi_GiftOfEachLevel: a tap that reaches a level of
// pay_level_award brings its mail there and then, with the mailbox told, and
// one that doesn't brings none. The gifts never came.
func TestEngine_Akashi_GiftOfEachLevel(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	tap := func() *protobuf.SC_30001 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleClickMingShi(client, &protobuf.CS_11506{State: proto.Uint32(0)}); err != nil {
			t.Fatal(err)
		}
		if reply := firstOne[*protobuf.SC_11507](t, client, 11507); reply.GetResult() != 0 {
			t.Fatalf("tap: result %d", reply.GetResult())
		}
		for _, packet := range sentPackets(t, client) {
			if told, ok := packet.Msg.(*protobuf.SC_30001); ok {
				return told
			}
		}
		return nil
	}
	if told := tap(); told != nil { // 5 of 6
		t.Errorf("5 of affection already told of a mail: %v", told)
	}
	if told := tap(); told.GetUnreadNumber() == 0 { // 10
		t.Error("level 1: the game isn't told of a mail")
	}
	titles, presents := akashiMails(t, game, c.ID)
	if len(titles) != 1 || !slices.Equal(presents[0], db.Drops{{dropTypeResource, ResourceGold, 300}}) {
		t.Fatalf("level 1: %v %v, expected 300 coins", titles, presents)
	}
	setAffection(t, game, c.ID, 145) // level 5 is at 100, 6 at 150, without a gift
	tap()
	if titles, _ = akashiMails(t, game, c.ID); len(titles) != 5 {
		t.Errorf("at 150 there are %d mails, expected those of levels 1 to 5", len(titles))
	}
	tap()
	if titles, _ = akashiMails(t, game, c.ID); len(titles) != 5 {
		t.Errorf("level 6 gives nothing and there are %d mails", len(titles))
	}
}

// TestEngine_Akashi_GiftsOwed: whoever reached levels before gets their gifts
// at the next login, once.
func TestEngine_Akashi_GiftsOwed(t *testing.T) {
	game := newGame(t)
	ctx := context.Background()
	c := newTestCommander(t, game.DB, time.Now())
	login := func() {
		t.Helper()
		if err := game.akashiGiftsLogin(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	login()
	setAffection(t, game, c.ID, 35)
	for range 2 {
		login()
	}
	titles, presents := akashiMails(t, game, c.ID)
	if len(titles) != 3 {
		t.Fatalf("35 of affection: %d mails, expected those of levels 1 to 3 once", len(titles))
	}
	if box := presents[2]; len(box) != 1 || box[0][0] != dropTypeItem || !slices.Contains([]uint32{30013, 30023, 30033, 30043}, box[0][1]) || box[0][2] != 1 {
		t.Errorf("level 3: %v, expected a T3 Tech Pack", box)
	}
	setAffection(t, game, c.ID, 5000)
	login()
	if titles, _ = akashiMails(t, game, c.ID); len(titles) != 21 {
		t.Errorf("past the last level: %d mails, expected the 21", len(titles))
	}
	login()
	if titles, _ = akashiMails(t, game, c.ID); len(titles) != 21 {
		t.Errorf("they came again: %d mails", len(titles))
	}
}

// TestOracle_Akashi_Levels: every gift is of a level the client has, in order,
// and none of the four without one.
func TestOracle_Akashi_Levels(t *testing.T) {
	table := tableClient(t, "pay_level_award")
	if len(table) != 25 {
		t.Fatalf("%d levels in the client", len(table))
	}
	previous := uint32(0)
	for _, gift := range akashiGifts {
		if gift.level <= previous || akashiGiftExp()[gift.level] == 0 {
			t.Errorf("level %d after %d", gift.level, previous)
		}
		previous = gift.level
	}
	if len(akashiGifts) != 21 || previous != 25 || akashiGiftExp()[25] != 1500 {
		t.Errorf("%d gifts up to level %d, at %d", len(akashiGifts), previous, akashiGiftExp()[25])
	}
	for _, none := range []uint32{6, 14, 20, 23} {
		if slices.ContainsFunc(akashiGifts, func(gift akashiGift) bool { return gift.level == none }) {
			t.Errorf("level %d gives nothing", none)
		}
	}
}
