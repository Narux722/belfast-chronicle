package game

// The reward of a rank reached in the Exercises for the first time in a season
// (arena_data_rank award_list): it comes by mail (JP wiki, 演習: "この戦果はメー
// ルで送付される"; CN wiki, 演习 § 军衔规则: "在每个赛季第一次达到对应军衔时，会通过邮件的方
// 式获得奖励功勋"), one for each rank. No client table has the mail's words: the
// ones here are plain ones.

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// exerciseRankMail mails a rank's reward.
func (tx *Tx) exerciseRankMail(rank arenaRank) error {
	var attachments []*protobuf.DROPINFO
	for _, award := range rank.AwardList {
		attachments = mergeDrop(attachments, award[0], award[1], award[2])
	}
	if len(attachments) == 0 {
		return nil
	}
	return tx.SendMail(Mail{
		Title:       fmt.Sprintf("Exercises: %s", rank.Name),
		Sender:      "Command",
		Content:     fmt.Sprintf("You have reached the rank of %s in this season's Exercises. Here is its reward.", rank.Name),
		Attachments: attachments,
	})
}
