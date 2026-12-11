package game

import (
	"encoding/json"
	"testing"
	"time"
)

// TestEngine_CollabSectorMail: the clear that seizes a DATE A LANE sector
// mails its reward (an augment module and a Wisdom Cube for sector 1); a
// boss that died before mails nothing again.
func TestEngine_CollabSectorMail(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	now := time.Now()
	config := activityConfig{ConfigData: json.RawMessage("[7001, 7002]")}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.collabSectorMail(config, 7001, 13, map[uint32]int64{0: now.Unix()}, now)
	})
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.collabSectorMail(config, 7002, 14, map[uint32]int64{0: now.Unix() - 60}, now)
	})
	mails, err := game.DB.ListInboxMails(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(mails) != 1 {
		t.Fatalf("%d mails, expected 1", len(mails))
	}
	if mails[0].Title != "Sector 1 suppressed" {
		t.Errorf("title %q", mails[0].Title)
	}
	got := map[[2]uint32]uint32{}
	for _, drop := range mails[0].Attachments {
		got[[2]uint32{drop[0], drop[1]}] += drop[2]
	}
	if got[[2]uint32{dropTypeSpWeapon, 14780}] != 1 || got[[2]uint32{dropTypeItem, 20001}] != 1 {
		t.Errorf("attachments %v, expected augment 14780 and a Wisdom Cube", got)
	}
}
