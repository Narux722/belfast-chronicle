package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Guild_FundsLogInOrder: the funds log goes to the game in the
// order things happened, whatever the order they were written in, and those
// of the same moment in the order written.
func TestEngine_Guild_FundsLogInOrder(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, commander.ID, func(tx *Tx) error {
		ctx := context.Background()
		guild, err := tx.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: 100})
		if err != nil {
			return err
		}
		if err := tx.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: commander.ID, GuildID: guild, Duty: guildDutyCommander, JoinTime: 100}); err != nil {
			return err
		}
		for i, at := range []uint32{300, 120, 200, 120} {
			if err := tx.AddGuildCapitalLog(ctx, db.AddGuildCapitalLogParams{
				GuildID: guild, MemberID: uint32(i + 1), Name: "member", EventType: guildCapitalDonate, EventTarget: db.IDList{1}, Time: at,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	client := fakeClient(commander.ID)
	if err := game.handleGuildCapitalLog(client, &protobuf.CS_62011{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	var members []uint32
	for _, line := range firstOne[*protobuf.SC_62012](t, client, 62012).GetInclog() {
		members = append(members, line.GetMemberId())
	}
	if want := []uint32{2, 4, 3, 1}; !slices.Equal(members, want) {
		t.Errorf("the lines came as %v, not %v", members, want)
	}
}

// TestEngine_Guild_LogNewestFirst: the guild's log goes whole with the newest
// line first, where the client also puts the ones that come later
// (Guild:addLog, GuildThemePage:AppendLog): the oldest first turned the log
// upside down at each login.
func TestEngine_Guild_LogNewestFirst(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	var guildID uint32
	inTx(t, game, commander.ID, func(tx *Tx) (err error) {
		if guildID, err = tx.CreateGuild(tx.ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: 100}); err != nil {
			return err
		}
		for _, duty := range []uint32{guildDutyPicked, guildDutyOrdinary, guildDutyDeputy} {
			if _, err := tx.addGuildLog(guildID, guildLogSetDuty, commander, duty); err != nil {
				return err
			}
		}
		return nil
	})
	info, err := game.guildInfo(context.Background(), game.DB.Queries, guildID)
	if err != nil {
		t.Fatal(err)
	}
	var duties []uint32
	for _, line := range info.GetLog() {
		duties = append(duties, line.GetArg1())
	}
	if want := []uint32{guildDutyDeputy, guildDutyOrdinary, guildDutyPicked}; !slices.Equal(duties, want) {
		t.Errorf("the lines came as %v, not %v", duties, want)
	}
}
