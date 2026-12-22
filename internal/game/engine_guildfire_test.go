package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Guild_FiredMemberIsNotCounted: the client takes a member it fires
// out on the answer and only counts its members again on SC_60031: the log
// line's has to come behind the answer, or the guild stays full with a free
// seat until the next login.
func TestEngine_Guild_FiredMemberIsNotCounted(t *testing.T) {
	official(t)
	game := newGame(t)
	ctx := context.Background()
	now := time.Now()
	chief, member := newTestCommander(t, game.DB, now), newTestCommander(t, game.DB, now)
	err := game.DB.InTx(ctx, func(q *db.Queries) error {
		id, err := q.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: uint32(now.Unix())})
		if err != nil {
			return err
		}
		if err := q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: chief.ID, GuildID: id, Duty: guildDutyCommander, JoinTime: uint32(now.Unix())}); err != nil {
			return err
		}
		return q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: member.ID, GuildID: id, Duty: guildDutyOrdinary, JoinTime: uint32(now.Unix())})
	})
	if err != nil {
		t.Fatal(err)
	}
	client := fakeClient(chief.ID)
	game.online.clients = map[uint32]*connection.Client{chief.ID: client}
	if err := game.handleFireGuildMember(client, &protobuf.CS_60014{PlayerId: proto.Uint32(member.ID)}); err != nil {
		t.Fatal(err)
	}
	// the client's side: its members, counted as GuildProxy does
	members := map[uint32]bool{chief.ID: true, member.ID: true}
	count := len(members)
	for _, sent := range sentPackets(t, client) {
		switch msg := sent.Msg.(type) {
		case *protobuf.SC_60015:
			if msg.GetResult() != 0 {
				t.Fatalf("not fired: result %d", msg.GetResult())
			}
			delete(members, member.ID)
		case *protobuf.SC_60031:
			if len(msg.GetMemberList()) != 0 || len(msg.GetLogList()) != 1 {
				t.Fatalf("SC_60031 with %d members and %d lines, want the line alone", len(msg.GetMemberList()), len(msg.GetLogList()))
			}
			count = len(members)
		}
	}
	if count != 1 {
		t.Fatalf("the client counts %d members, the guild has 1 (sent %v)", count, idsSent(t, client))
	}
}

// TestEngine_Guild_FullGuildTakesAnotherAfterFiring: the last seat goes to one
// that applied and the next is refused (4306); once a member is fired the
// guild takes it. The client, which refuses on its own while its count is the
// guild's most (GuildRequestAcceptCommand), follows every step.
func TestEngine_Guild_FullGuildTakesAnotherAfterFiring(t *testing.T) {
	official(t)
	game := newGame(t)
	ctx := context.Background()
	now := time.Now()
	chief := newTestCommander(t, game.DB, now)
	room := int(guildLevelAt(1).MemberNum)
	members := map[uint32]bool{chief.ID: true} // the client's
	var member, guildID uint32
	err := game.DB.InTx(ctx, func(q *db.Queries) (err error) {
		if guildID, err = q.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: uint32(now.Unix())}); err != nil {
			return err
		}
		return q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: chief.ID, GuildID: guildID, Duty: guildDutyCommander, JoinTime: uint32(now.Unix())})
	})
	if err != nil {
		t.Fatal(err)
	}
	for len(members) < room-1 {
		member = newTestCommander(t, game.DB, now).ID
		if err := game.DB.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: member, GuildID: guildID, Duty: guildDutyOrdinary, JoinTime: uint32(now.Unix())}); err != nil {
			t.Fatal(err)
		}
		members[member] = true
	}
	first, second := newTestCommander(t, game.DB, now).ID, newTestCommander(t, game.DB, now).ID
	count := len(members)
	// ask makes a request of the chief's and gives its client the answer
	ask := func(request func(client *connection.Client) error) (result uint32) {
		t.Helper()
		client := fakeClient(chief.ID)
		game.online.clients = map[uint32]*connection.Client{chief.ID: client}
		if err := request(client); err != nil {
			t.Fatal(err)
		}
		game.online.clients = nil // the others' requests don't reach a fake client
		for _, one := range sentPackets(t, client) {
			switch msg := one.Msg.(type) {
			case *protobuf.SC_60015:
				if result = msg.GetResult(); result == 0 {
					delete(members, member)
				}
			case *protobuf.SC_60021:
				result = msg.GetResult()
			case *protobuf.SC_60031:
				for _, info := range msg.GetMemberList() {
					members[info.GetId()] = true
				}
				count = len(members)
			}
		}
		return result
	}
	apply := func(applicant uint32) {
		t.Helper()
		client := fakeClient(applicant)
		if err := game.handleGuildApply(client, &protobuf.CS_60005{Id: proto.Uint32(guildID), Content: proto.String("")}); err != nil {
			t.Fatal(err)
		}
		if reply := firstOne[*protobuf.SC_60006](t, client, 60006); reply.GetResult() != 0 {
			t.Fatalf("not applied: result %d", reply.GetResult())
		}
	}
	accept := func(applicant uint32) uint32 {
		t.Helper()
		return ask(func(client *connection.Client) error {
			return game.handleAcceptGuildRequest(client, &protobuf.CS_60020{PlayerId: proto.Uint32(applicant)})
		})
	}
	apply(first)
	apply(second)
	if got := accept(first); got != 0 || count != room {
		t.Fatalf("the last seat: result %d, the client counts %d of %d", got, count, room)
	}
	if got := accept(second); got != *result(errGuildFull) || count != room {
		t.Fatalf("a full guild: result %d, the client counts %d of %d", got, count, room)
	}
	fired := ask(func(client *connection.Client) error {
		return game.handleFireGuildMember(client, &protobuf.CS_60014{PlayerId: proto.Uint32(member)})
	})
	if fired != 0 || count != room-1 {
		t.Fatalf("fired: result %d, the client counts %d, want %d", fired, count, room-1)
	}
	apply(second)
	if got := accept(second); got != 0 || count != room || !members[second] {
		t.Fatalf("with a free seat: result %d, the client counts %d of %d", got, count, room)
	}
}
