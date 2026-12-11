package game

// What a seized collab sector gives: the gametip dal_chapter_tip, "Once the
// enemy control bar reaches 0%, a full Sector suppression reward will be
// sent to the mailbox of all players who have participated"; the reward is
// extraenemy_template's (reward, a server drop the client shows as
// reward_display: an augment module and Wisdom Cubes). Its mail_title and
// mail_content (world_boss_title_13, world_boss_content_1) are server
// texts no client table has: the mail's words here are plain ones.

import (
	"fmt"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// collabSectorMail mails a collab sector's reward when its boss died at
// now (reached: the boss's marks and when each was reached).
func (tx *Tx) collabSectorMail(config activityConfig, sector, bossID uint32, reached map[uint32]int64, now time.Time) error {
	if at, ok := reached[0]; !ok || at != now.Unix() {
		return nil
	}
	var attachments []*protobuf.DROPINFO
	for _, entry := range extraEnemyConfigs[bossID].RewardDisplay {
		if len(entry) >= 3 && mailStorable(entry[0], entry[1]) {
			attachments = mergeDrop(attachments, entry[0], entry[1], entry[2])
		}
	}
	if len(attachments) == 0 {
		return nil
	}
	number := slices.Index(gamedata.IDs(config.ConfigData), sector) + 1
	return tx.SendMail(Mail{
		Title:       fmt.Sprintf("Sector %d suppressed", number),
		Sender:      "Command",
		Content:     fmt.Sprintf("The enemy's control over Anomalous Area - Sector %d has fallen to 0%%. Here is the full Sector suppression reward for taking part.", number),
		Attachments: attachments,
	})
}
