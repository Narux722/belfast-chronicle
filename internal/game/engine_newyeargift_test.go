package game

// The New Year's gift of the secretary (type 134, newyeargift.go).

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_NewYearGift: the main secretary sends her gift once, in a mail the
// client hears of; a collab's can't, with the result the game has a text for;
// below the level of the page nobody does. Claimed, it is in the bag as hers.
func TestEngine_NewYearGift(t *testing.T) {
	const page, gift, laffey = 6024, 44004, 10117
	config := openTestActivity(t, page, activityTypeLoveLetterMail)
	if got := newYearGift(config); got != gift || config.ConfigID != 15 {
		t.Fatalf("the page gives %d from level %d", got, config.ConfigID)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	level := func(level uint32) {
		t.Helper()
		if err := game.DB.SetCommanderExp(t.Context(), db.SetCommanderExpParams{ID: c.ID, Level: level}); err != nil {
			t.Fatal(err)
		}
	}
	ask := func() (uint32, bool) {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1)}); err != nil {
			t.Fatal(err)
		}
		told := false
		for _, sent := range sentPackets(t, client) {
			if _, ok := sent.Msg.(*protobuf.SC_30001); ok {
				told = true
			}
		}
		return firstOne[*protobuf.SC_11203](t, client, 11203).GetResult(), told
	}
	gifts := func() (found [][]uint32, content, sender string) {
		t.Helper()
		mails, err := game.DB.ListInboxMails(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, mail := range mails {
			for _, attachment := range mail.Attachments {
				if attachment[1] == gift {
					found, content, sender = append(found, attachment[:]), mail.Content, mail.Sender
				}
			}
		}
		return found, content, sender
	}

	setMainSecretary(t, game, c.ID, templateOfGroup(t, laffey))
	level(14)
	if result, _ := ask(); result != resultFailed {
		t.Errorf("at level 14: result %d", result)
	}
	level(15)
	var collab uint32
	for id := range shipTemplates {
		if group := shipGroup(id); group > 10000 && (collab == 0 || group < collab) {
			if _, ok := letterCharacter(group); !ok {
				collab = group
			}
		}
	}
	setMainSecretary(t, game, c.ID, templateOfGroup(t, collab))
	if result, _ := ask(); result != 22 {
		t.Errorf("a secretary without a medal (%d): result %d", collab, result)
	}
	if found, _, _ := gifts(); len(found) != 0 {
		t.Fatalf("nobody could send it and there are %v", found)
	}
	setMainSecretary(t, game, c.ID, templateOfGroup(t, laffey))
	if result, told := ask(); result != 0 || !told {
		t.Errorf("Laffey: result %d, the client hears of the mail: %v", result, told)
	}
	if result, _ := ask(); result == 0 {
		t.Error("the gift was sent twice")
	}
	found, content, sender := gifts()
	if len(found) != 1 || found[0][0] != dropTypeLoveLetter || found[0][2] != laffey || sender != "Laffey" || content != "A New Year gift from Laffey." {
		t.Fatalf("the mail of %q has %v and says %q", sender, found, content)
	}
	if state := stateOf(t, game, c.ID, config); state.Data1 != 1 {
		t.Errorf("at the next login the button is there: data1 %d", state.Data1)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops(found)) })
	list, err := itemMiscList(t.Context(), game.DB.Queries, c.ID)
	if err != nil || len(list) != 1 || list[0].GetId() != gift || list[0].GetData() != laffey {
		t.Errorf("in the bag: %v %v", list, err)
	}
}
