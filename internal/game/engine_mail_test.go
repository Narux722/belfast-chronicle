package game

// The mail: DealMailOperationCommand (CS_30006) on the mailbox, as
// MailProxy:DealMailOperation (model/proxy/mailproxy.lua) expects it:
// claiming gives the attachments only once, simulating the claim changes
// nothing, "Delete Read" leaves the important ones, the unread ones and
// those with something to claim, and archiving claims and respects the
// Archive's cap.

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	freeGems = ResourceFreeGem
	itemMail  = 20001 // a common inventory item (Wisdom Cube)
)

// mailWith sends a mail with attachments to the commander and returns its id.
func mailWith(t *testing.T, game *Game, commanderID uint32, title string, attached ...[3]uint32) uint32 {
	t.Helper()
	mail := Mail{Title: title, Sender: "Tester", Content: "-"}
	for _, a := range attached {
		mail.Attachments = append(mail.Attachments, &protobuf.DROPINFO{Type: proto.Uint32(a[0]), Id: proto.Uint32(a[1]), Number: proto.Uint32(a[2])})
	}
	id, err := SendMail(context.Background(), game.DB.Queries, commanderID, mail, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// operateMail sends a CS_30006 and returns its SC_30007.
func operateMail(t *testing.T, game *Game, commanderID, cmd uint32, ids ...uint32) *protobuf.SC_30007 {
	t.Helper()
	req := &protobuf.CS_30006{Cmd: proto.Uint32(cmd)}
	if len(ids) > 0 {
		req.MatchList = []*protobuf.MATCH_EXPRESSION{{Type: proto.Uint32(mailMatchIDs), ArgList: ids}}
	}
	client := fakeClient(commanderID)
	if err := game.handleMailOperation(client, req); err != nil {
		t.Fatal(err)
	}
	for _, e := range sentPackets(t, client) {
		if reply, ok := e.Msg.(*protobuf.SC_30007); ok {
			return reply
		}
	}
	t.Fatal("no SC_30007")
	return nil
}

func mailsOfMailbox(t *testing.T, game *Game, commanderID uint32) map[uint32]db.Mail {
	t.Helper()
	mails, err := game.DB.ListInboxMails(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[uint32]db.Mail{}
	for _, m := range mails {
		out[m.ID] = m
	}
	return out
}

func amountItem(t *testing.T, game *Game, commanderID, item uint32) uint32 {
	t.Helper()
	rows, err := game.DB.ListItems(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ItemID == item {
			return r.Count
		}
	}
	return 0
}

// TestEngine_Mail_ClaimOnce: claiming a mail gives its attachments in
// drop_list, adds them and marks it claimed and read; claiming it again
// gives nothing.
func TestEngine_Mail_ClaimOnce(t *testing.T) {
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	id := mailWith(t, game, cmd, "reward", [3]uint32{dropTypeResource, freeGems, 60}, [3]uint32{dropTypeItem, itemMail, 3})
	gems, items := resources(t, game, cmd)[freeGems], amountItem(t, game, cmd, itemMail)

	reply := operateMail(t, game, cmd, mailCmdAttachment, id)
	if reply.GetResult() != 0 || len(reply.GetDropList()) != 2 || !slices.Contains(reply.GetMailIdList(), id) {
		t.Fatalf("first claim: result %d, drops %v, ids %v", reply.GetResult(), reply.GetDropList(), reply.GetMailIdList())
	}
	if got := resources(t, game, cmd)[freeGems]; got != gems+60 {
		t.Errorf("gems %d → %d (+60)", gems, got)
	}
	if got := amountItem(t, game, cmd, itemMail); got != items+3 {
		t.Errorf("item %d → %d (+3)", items, got)
	}
	if m := mailsOfMailbox(t, game, cmd)[id]; !m.IsClaimed || !m.IsRead {
		t.Errorf("claimed mail: %+v", m)
	}

	reply = operateMail(t, game, cmd, mailCmdAttachment, id)
	if len(reply.GetDropList()) != 0 || resources(t, game, cmd)[freeGems] != gems+60 {
		t.Errorf("second claim: drops %v, gems %d", reply.GetDropList(), resources(t, game, cmd)[freeGems])
	}
}

// TestEngine_Mail_Cosmetics: a mail can carry an avatar frame, a chat one, a
// background, a combat UI and an earned chat sticker; on claiming it they
// stay the commander's. One that does not exist, the one everyone has (0)
// or a sticker that belongs to everyone cannot be sent.
func TestEngine_Mail_Cosmetics(t *testing.T) {
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	ctx := context.Background()
	const frame, bubble, background, ui, sticker = 101, 101, 100101, 102, 33
	for _, bad := range [][3]uint32{{dropTypeIconFrame, 999999, 1}, {dropTypeChatFrame, 0, 1}, {dropTypeCover, 5, 1}, {dropTypeCombatUI, 999999, 1}, {dropTypeEmoji, 1, 1}} {
		mail := Mail{Title: "bad", Attachments: []*protobuf.DROPINFO{{Type: proto.Uint32(bad[0]), Id: proto.Uint32(bad[1]), Number: proto.Uint32(bad[2])}}}
		if _, err := mail.check(); err == nil {
			t.Errorf("a mail with attachment %v was accepted", bad)
		}
	}
	id := mailWith(t, game, cmd, "cosmetics", [3]uint32{dropTypeIconFrame, frame, 1}, [3]uint32{dropTypeChatFrame, bubble, 1},
		[3]uint32{dropTypeCover, background, 1}, [3]uint32{dropTypeCombatUI, ui, 1}, [3]uint32{dropTypeEmoji, sticker, 1})
	reply := operateMail(t, game, cmd, mailCmdAttachment, id)
	if reply.GetResult() != 0 || len(reply.GetDropList()) != 5 {
		t.Fatalf("claim: result %d, drops %v", reply.GetResult(), reply.GetDropList())
	}
	owned, err := attireFrames(ctx, game.DB.Queries, cmd)
	if err != nil {
		t.Fatal(err)
	}
	has := func(list []*protobuf.IDTIMEINFO, id uint32) bool {
		return slices.ContainsFunc(list, func(f *protobuf.IDTIMEINFO) bool { return f.GetId() == id })
	}
	if !has(owned.icons, frame) || !has(owned.chats, bubble) || !slices.Contains(owned.covers, background) || !slices.Contains(owned.combatUIs, ui) {
		t.Errorf("the commander's cosmetics: %+v", owned)
	}
	stickers, err := earnedEmojis(ctx, game.DB.Queries, cmd)
	if err != nil || !slices.Contains(stickers, sticker) {
		t.Errorf("stickers: %v (%v)", stickers, err)
	}
}

// TestEngine_Mail_SimulateClaim: the simulated claim (cmd 6, the one the
// client asks for before claiming in a batch) returns what would be claimed,
// added up by attachment, and changes neither the mail nor the inventory.
func TestEngine_Mail_SimulateClaim(t *testing.T) {
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	a := mailWith(t, game, cmd, "a", [3]uint32{dropTypeResource, freeGems, 10})
	b := mailWith(t, game, cmd, "b", [3]uint32{dropTypeResource, freeGems, 5}, [3]uint32{dropTypeItem, itemMail, 1})
	gems := resources(t, game, cmd)[freeGems]

	reply := operateMail(t, game, cmd, mailCmdOverflow)
	total := map[[2]uint32]uint32{}
	for _, d := range reply.GetDropList() {
		total[[2]uint32{d.GetType(), d.GetId()}] += d.GetNumber()
	}
	if reply.GetResult() != 0 || total[[2]uint32{dropTypeResource, freeGems}] != 15 || total[[2]uint32{dropTypeItem, itemMail}] != 1 || len(reply.GetDropList()) != 2 {
		t.Errorf("simulated: result %d, drops %v", reply.GetResult(), reply.GetDropList())
	}
	if !slices.Contains(reply.GetMailIdList(), a) || !slices.Contains(reply.GetMailIdList(), b) {
		t.Errorf("ids %v (%d y %d)", reply.GetMailIdList(), a, b)
	}
	if resources(t, game, cmd)[freeGems] != gems {
		t.Error("the simulated claim added gems")
	}
	for id, m := range mailsOfMailbox(t, game, cmd) {
		if m.IsClaimed || m.IsRead {
			t.Errorf("mail %d changed: %+v", id, m)
		}
	}
}

// TestEngine_Mail_DeleteRead: "Delete Read" (cmd 4 without ids) deletes only
// the read ones that are not important and have nothing to claim; by id it
// also deletes an unread one, but never an important one.
func TestEngine_Mail_DeleteRead(t *testing.T) {
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	read := mailWith(t, game, cmd, "read")
	withoutRead := mailWith(t, game, cmd, "unread")
	byClaim := mailWith(t, game, cmd, "to claim", [3]uint32{dropTypeResource, freeGems, 1})
	important := mailWith(t, game, cmd, "importante")
	operateMail(t, game, cmd, mailCmdRead, read, byClaim, important)
	operateMail(t, game, cmd, mailCmdImportant, important)

	reply := operateMail(t, game, cmd, mailCmdDelete)
	if !slices.Equal(reply.GetMailIdList(), []uint32{read}) {
		t.Errorf("Delete Read deleted %v (only %d)", reply.GetMailIdList(), read)
	}
	reply = operateMail(t, game, cmd, mailCmdDelete, withoutRead, important)
	if !slices.Equal(reply.GetMailIdList(), []uint32{withoutRead}) {
		t.Errorf("by id it deleted %v (only %d)", reply.GetMailIdList(), withoutRead)
	}
	stay := mailsOfMailbox(t, game, cmd)
	if _, ok := stay[byClaim]; !ok || len(stay) != 2 {
		t.Errorf("%v left (to claim and important)", stay)
	}
	if reply.GetUnreadNumber() != 0 {
		t.Errorf("unread: %d (0)", reply.GetUnreadNumber())
	}
}

// TestEngine_Mail_Archive: moving to the Archive claims what is pending and
// takes the mails out of the mailbox; if they do not fit (the level's
// max_markmail), result 6 and nothing changes.
func TestEngine_Mail_Archive(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	cmd := commander.ID
	limitCap := mailLevels[commander.Level].MaxMarkmail
	if limitCap == 0 {
		t.Fatalf("no Archive cap for level %d", commander.Level)
	}
	id := mailWith(t, game, cmd, "archive", [3]uint32{dropTypeResource, freeGems, 7})
	gems := resources(t, game, cmd)[freeGems]
	reply := operateMail(t, game, cmd, mailCmdMove, id)
	if reply.GetResult() != 0 || len(reply.GetDropList()) != 1 || resources(t, game, cmd)[freeGems] != gems+7 {
		t.Fatalf("archive: result %d, drops %v", reply.GetResult(), reply.GetDropList())
	}
	if _, ok := mailsOfMailbox(t, game, cmd)[id]; ok {
		t.Error("the archived mail is still in the mailbox")
	}

	var ids []uint32
	for range limitCap {
		ids = append(ids, mailWith(t, game, cmd, "full"))
	}
	reply = operateMail(t, game, cmd, mailCmdMove, ids...)
	if reply.GetResult() != 6 {
		t.Errorf("Archive full: result %d (6)", reply.GetResult())
	}
	if len(mailsOfMailbox(t, game, cmd)) != int(limitCap) {
		t.Errorf("with the Archive full the mailbox changed: %d mails (%d)", len(mailsOfMailbox(t, game, cmd)), limitCap)
	}
}
