//go:build !core

package game

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// permitsUntilThePageEnds checks, with the rotation of page active, that the
// table the server reads and gives the game says the Handover Permits page gives
// last as long as it does, and that the ones it gives are kept until then.
func permitsUntilThePageEnds(t *testing.T, page, permit uint32) {
	t.Helper()
	items, err := gamedata.Table[struct {
		Until json.RawMessage `json:"drop_arg"`
		Text  string          `json:"display"`
	}]("item_virtual_data_statistics")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(items[permit].Until), fmt.Sprintf(`["act",%d]`, page); got != want {
		t.Errorf("the permits last until %s, want %s", got, want)
	}
	if got := items[permit].Text; got != "Used for Handover for select standard stages. Removed after the event ends." {
		t.Errorf("their text says %q", got)
	}
	now := time.Now()
	config, open := openActivity(page, now)
	if !open || config.Time.End.IsZero() {
		t.Fatalf("the page %d: open %v, until %v", page, open, config.Time.End)
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, now)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, permit, 5)})
	})
	tickets, err := validChapterTickets(t.Context(), game.DB.Queries, c.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(tickets) != 1 || tickets[0].Count != 5 || tickets[0].ExpireAt != config.Time.End.Unix() {
		t.Errorf("kept %+v, want 5 until %d", tickets, config.Time.End.Unix())
	}
}

// TestLocal_Rotation_PermitsOfTheActiveOne: the permits of "To You, My Hero",
// whose text has the day the official run ended.
func TestLocal_Rotation_PermitsOfTheActiveOne(t *testing.T) {
	const page = 51217
	if withRotationActive(t, rotationWith(t, page)) {
		permitsUntilThePageEnds(t, page, 68714)
	}
}

// TestLocal_Rotation_PermitsOfAPastOne: the permits of a points' page of the
// autumn before (51144) expire on 2026-10-07 in the client's row, and one that
// expired isn't kept.
func TestLocal_Rotation_PermitsOfAPastOne(t *testing.T) {
	const page = 51144
	if withRotationActive(t, rotationWith(t, page)) {
		permitsUntilThePageEnds(t, page, 68702)
	}
}
