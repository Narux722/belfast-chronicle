package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Island_DrawEnds: when a Stellar Prize Draw ends the tickets left
// are used for the prizes left, the ones too many give back their price in
// gems, and all of it goes by mail, once (island_draw_help, rule 5).
func TestEngine_Island_DrawEnds(t *testing.T) {
	const gem = 14
	for id, draw := range islandDraw.configs {
		for _, prize := range append(draw.RewardList, draw.RewardAcc...) {
			if reward := islandDraw.rewards[prize[0]]; !mailStorable(reward.DropType, reward.DropID) {
				t.Errorf("draw %d: a mail can't carry the prize %d (%d:%d)", id, prize[0], reward.DropType, reward.DropID)
			}
		}
		if draw.Convert[0] != dropTypeResource || draw.Convert[1] != gem || draw.Convert[2] == 0 {
			t.Errorf("draw %d: a ticket converts to %v", id, draw.Convert)
		}
	}
	const id = 990031
	config, draw := activityConfigs[id], islandDraw.configs[id]
	t.Cleanup(func() { activityConfigs[id] = config })
	midnight := nextDay(time.Now())
	window := func(end time.Time) {
		open := config
		open.Time = gamedata.Window{Start: midnight.AddDate(0, 0, -60), End: end}
		activityConfigs[id] = open
	}
	// a commander with tickets and all the prizes drawn but left of them
	withTickets := func(game *Game, commander, tickets, left uint32) {
		inTx(t, game, commander, func(tx *Tx) error {
			total := uint32(0)
			for _, prize := range draw.RewardList {
				total += prize[1]
			}
			for _, prize := range draw.RewardList {
				if n := min(prize[1], total-min(total, left)); n > 0 {
					if err := tx.addActivityItem(id, prize[0], n); err != nil {
						return err
					}
					total -= n
				}
			}
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(db.CommanderActivity{CommanderID: commander, ActivityID: id, Data1: tickets}))
		})
	}
	// what the mails carry: prizes and gems, and the tickets kept
	got := func(game *Game, commander uint32) (prizes, gems, tickets uint32) {
		mails, err := game.DB.ListInboxMails(context.Background(), commander)
		if err != nil {
			t.Fatal(err)
		}
		for _, mail := range mails {
			if mail.Title != "Stellar Prize Draw" {
				continue // another of the login's
			}
			for _, drop := range mail.Attachments {
				if drop[0] == dropTypeResource && drop[1] == gem {
					gems += drop[2]
				} else {
					prizes += drop[2]
				}
			}
		}
		state, err := activityState(context.Background(), game.DB.Queries, commander, config)
		if err != nil {
			t.Fatal(err)
		}
		return prizes, gems, state.Data1
	}
	for _, c := range []struct{ tickets, left, prizes, gems uint32 }{
		{5, 3, 3, 2 * 30}, // too many
		{3, 8, 3, 0},      // too few
		{4, 0, 0, 4 * 30}, // nothing left
		{200, 172, 172, 28 * 30},
		{0, 9, 0, 0},
	} {
		game := newGame(t)
		commander := newTestCommander(t, game.DB, time.Now()).ID
		withTickets(game, commander, c.tickets, c.left)
		window(midnight.Add(time.Hour))
		client := fakeClient(commander)
		if err := game.newDay(client, midnight); err != nil {
			t.Fatal(err)
		}
		if prizes, gems, tickets := got(game, commander); prizes != 0 || gems != 0 || tickets != c.tickets {
			t.Fatalf("%+v: still running, %d prizes and %d gems mailed, %d tickets", c, prizes, gems, tickets)
		}
		window(midnight.Add(-time.Second))
		for range 2 { // once
			client = fakeClient(commander)
			if err := game.newDay(client, midnight); err != nil {
				t.Fatal(err)
			}
			if prizes, gems, tickets := got(game, commander); prizes != c.prizes || gems != c.gems || tickets != 0 {
				t.Fatalf("%+v: %d prizes and %d gems mailed, %d tickets", c, prizes, gems, tickets)
			}
		}
		// a client that wasn't playing gets them at login
		other := newTestCommander(t, game.DB, time.Now())
		withTickets(game, other.ID, c.tickets, c.left)
		if err := game.engineOnLogin(context.Background(), other, midnight); err != nil {
			t.Fatal(err)
		}
		if prizes, gems, tickets := got(game, other.ID); prizes != c.prizes || gems != c.gems || tickets != 0 {
			t.Fatalf("%+v: at login, %d prizes and %d gems mailed, %d tickets", c, prizes, gems, tickets)
		}
	}
	// the mailbox of a client playing is told
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	withTickets(game, commander, 2, 2)
	client := fakeClient(commander)
	if err := game.newDay(client, midnight); err != nil {
		t.Fatal(err)
	}
	if counts := firstOne[*protobuf.SC_30001](t, client, 30001); counts.GetUnreadNumber() == 0 {
		t.Errorf("the mailbox: %v", counts)
	}
}
