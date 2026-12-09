package game

// Guild donations: GuildCommitDonateCommand and, outside a guild,
// PublicGuildCommitDonateCommand (CS_62002). Each donation of the day
// charges its cost, gives its guild coins and swaps that request for another
// (the client replaces its list with the answer's); past the day's
// contribution_task_num it is refused.

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func donateTest(t *testing.T, game *Game, commanderID, id uint32) *protobuf.SC_62003 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleGuildDonate(client, &protobuf.CS_62002{Id: proto.Uint32(id)}); err != nil {
		t.Fatal(err)
	}
	for _, e := range sentPackets(t, client) {
		if reply, ok := e.Msg.(*protobuf.SC_62003); ok {
			return reply
		}
	}
	t.Fatal("no SC_62003")
	return nil
}

// TestEngine_Guild_Donate: outside a guild, the day's donations charge, pay
// their coins, rotate the donated request and run out at
// contribution_task_num.
func TestEngine_Guild_Donate(t *testing.T) {
	if guildDonateTaskNum == 0 || len(guildContributions) == 0 {
		t.Fatal("no donation data")
	}
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	var requests []uint32
	inTx(t, game, cmd, func(tx *Tx) error {
		user, err := tx.guildUser(serverNow())
		requests = user.DonateTasks
		// what all the day's donations cost, with room to spare
		for _, config := range guildContributions {
			switch config.Type {
			case dropTypeResource:
				err = tx.AddResource(config.TypeID, config.Consume*guildDonateTaskNum)
			case dropTypeItem:
				err = tx.AddItem(config.TypeID, config.Consume*guildDonateTaskNum)
			}
			if err != nil {
				return err
			}
		}
		return err
	})
	if len(requests) == 0 {
		t.Fatal("no donation requests")
	}

	for i := uint32(0); i < guildDonateTaskNum; i++ {
		id := requests[0]
		config := guildContributions[id]
		before := resources(t, game, cmd)
		item := amountItem(t, game, cmd, config.TypeID)
		reply := donateTest(t, game, cmd, id)
		if reply.GetResult() != 0 {
			t.Fatalf("donation %d (request %d): result %d", i+1, id, reply.GetResult())
		}
		after := resources(t, game, cmd)
		if got := after[ResourceGuildCoin] - before[ResourceGuildCoin]; got != config.AwardContribution {
			t.Errorf("request %d: %d guild coins (%d)", id, got, config.AwardContribution)
		}
		switch config.Type {
		case dropTypeResource:
			if got := before[config.TypeID] - after[config.TypeID]; got != config.Consume && config.TypeID != ResourceGuildCoin {
				t.Errorf("request %d: it cost %d of resource %d (%d)", id, got, config.TypeID, config.Consume)
			}
		case dropTypeItem:
			if got := item - amountItem(t, game, cmd, config.TypeID); got != config.Consume {
				t.Errorf("request %d: it cost %d of item %d (%d)", id, got, config.TypeID, config.Consume)
			}
		}
		if len(reply.GetDonateTasks()) != len(requests) || slices.Equal(reply.GetDonateTasks(), requests) {
			t.Errorf("request %d: the list did not change the donated one: %v → %v", id, requests, reply.GetDonateTasks())
		}
		requests = reply.GetDonateTasks()
	}
	if reply := donateTest(t, game, cmd, requests[0]); reply.GetResult() == 0 {
		t.Errorf("one donation more than the day's %d was accepted", guildDonateTaskNum)
	}
}
