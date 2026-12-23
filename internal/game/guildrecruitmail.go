package game

// motor: the reports of a recruit who is fired. A recruit takes part in the
// guild's operations but can't claim their reports (handleSubmitGuildReports),
// and once out of the guild there is nowhere to: their rewards go by mail (CN
// wiki, 大舰队: 若大舰队成员在见习阶段被移出大舰队，可以从邮箱获得其对应的作战报告奖励).

import (
	"context"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// mailRecruitReports mails member, when a recruit, what the reports they could
// not claim give, and tells the mailbox's new counts; nil without any.
func mailRecruitReports(ctx context.Context, queries *db.Queries, member db.GuildMember, now time.Time) (*protobuf.SC_30001, error) {
	if member.Duty != guildDutyRecruit {
		return nil, nil
	}
	reports, err := queries.ListGuildReportsAfter(ctx, db.ListGuildReportsAfterParams{GuildID: member.GuildID, Count: int64(guildReportMax)})
	if err != nil {
		return nil, err
	}
	var drops []*protobuf.DROPINFO
	for _, report := range reports {
		status, err := guildReportStatus(ctx, queries, report.ID, member.CommanderID)
		if err != nil {
			return nil, err
		}
		if status != guildReportUnlocked {
			continue
		}
		rewards, err := guildReportDrops(ctx, queries, report)
		if err != nil {
			return nil, err
		}
		for _, drop := range configDrops(rewards) {
			if mailStorable(drop.GetType(), drop.GetId()) {
				drops = mergeDrop(drops, drop.GetType(), drop.GetId(), drop.GetNumber())
			}
		}
		if err := queries.SetGuildReportClaim(ctx, db.SetGuildReportClaimParams{ReportID: report.ID, CommanderID: member.CommanderID, Status: guildReportSubmitted}); err != nil {
			return nil, err
		}
	}
	if len(drops) == 0 {
		return nil, nil
	}
	if _, err := SendMail(ctx, queries, member.CommanderID, Mail{
		Title:       "Guild operation reports",
		Sender:      "Command",
		Content:     "You are no longer a member of the guild. These are the rewards of the operation reports you took part in as a recruit.",
		Attachments: drops,
	}, now); err != nil {
		return nil, err
	}
	return mailCounts(ctx, queries, member.CommanderID)
}
