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

// TestEngine_Guild_FiredRecruitGetsTheReports: a recruit fired gets by mail the
// rewards of the reports they took part in and could not claim; the ones of
// others or claimed already don't come, nor anything for a member who could have
// claimed them.
func TestEngine_Guild_FiredRecruitGetsTheReports(t *testing.T) {
	official(t)
	event := uint32(0)
	for id, config := range guildBaseEvents {
		if len(config.AwardListReport) > 0 && len(configDrops(config.AwardListReport)) > 0 && (event == 0 || id < event) {
			event = id
		}
	}
	reward := configDrops(guildBaseEvents[event].AwardListReport)[0]
	for _, duty := range []uint32{guildDutyRecruit, guildDutyOrdinary} {
		game := newGame(t)
		ctx := context.Background()
		now := time.Now()
		chief, member := newTestCommander(t, game.DB, now), newTestCommander(t, game.DB, now)
		err := game.DB.InTx(ctx, func(q *db.Queries) error {
			id, err := q.CreateGuild(ctx, db.CreateGuildParams{Name: "Tester", Policy: 1, Faction: 1, CreatedAt: uint32(now.Unix())})
			if err != nil {
				return err
			}
			for commander, duty := range map[uint32]uint32{chief.ID: guildDutyCommander, member.ID: duty} {
				if err := q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: commander, GuildID: id, Duty: duty, JoinTime: uint32(now.Unix())}); err != nil {
					return err
				}
			}
			if err := createGuildOperation(ctx, q, id, 1, now); err != nil {
				return err
			}
			state, open, err := openGuildOperation(ctx, q, id, now)
			if err != nil || !open {
				t.Fatalf("no operation: %v", err)
			}
			// theirs, another of theirs claimed already, and one of the chief alone
			for _, claims := range []map[uint32]uint32{{member.ID: guildReportUnlocked, chief.ID: guildReportUnlocked}, {member.ID: guildReportSubmitted}, {chief.ID: guildReportUnlocked}} {
				report, err := q.AddGuildReport(ctx, db.AddGuildReportParams{GuildID: id, OperationID: state.op.ID, EventID: event, EventType: guildReportMission, Score: guildScoreS, Time: uint32(now.Unix())})
				if err != nil {
					return err
				}
				for commander, status := range claims {
					if err := q.SetGuildReportClaim(ctx, db.SetGuildReportClaimParams{ReportID: report, CommanderID: commander, Status: status}); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		client := fakeClient(chief.ID)
		game.online.clients = map[uint32]*connection.Client{chief.ID: client}
		if err := game.handleFireGuildMember(client, &protobuf.CS_60014{PlayerId: proto.Uint32(member.ID)}); err != nil {
			t.Fatal(err)
		}
		mails, err := game.DB.ListInboxMails(ctx, member.ID)
		if err != nil {
			t.Fatal(err)
		}
		if duty != guildDutyRecruit {
			if len(mails) != 0 {
				t.Errorf("a member who could claim them gets %d mails", len(mails))
			}
			continue
		}
		if len(mails) != 1 || len(mails[0].Attachments) != 1 {
			t.Fatalf("%d mails: %+v", len(mails), mails)
		}
		if got := mails[0].Attachments[0]; got != [3]uint32{reward.GetType(), reward.GetId(), reward.GetNumber()} {
			t.Errorf("the mail brings %v, one report gives %v", got, reward)
		}
		if own, err := game.DB.ListInboxMails(ctx, chief.ID); err != nil || len(own) != 0 {
			t.Errorf("the one who fired gets %d mails (%v)", len(own), err)
		}
	}
}
