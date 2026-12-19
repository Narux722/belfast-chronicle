package game

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_CgIllustration: a CG illustration (DROP_TYPE_CG, clients from
// 9.4.85 on) is stored when given, never mailed (the client's drop pipeline
// has no case for it), comes back at login in SC_11003.illus, and only an
// owned one (or 0) can be shown on the main screen (CS_11036).
func TestEngine_CgIllustration(t *testing.T) {
	if _, ok := cgIllustrations[1]; !ok {
		t.Fatal("ship_skin_illustration has no row 1")
	}
	if mailStorable(dropTypeCG, 1) {
		t.Error("a CG illustration is mail-storable: the client can't show it in a mail")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	login := func() []*protobuf.SKIN_ILLUS {
		t.Helper()
		info, err := game.playerInfo(ctx, c, nil)
		if err != nil {
			t.Fatal(err)
		}
		return info.GetIllus()
	}
	if illus := login(); len(illus) != 0 {
		t.Fatalf("SC_11003.illus %v before any CG", illus)
	}
	for range 2 { // the second one changes nothing
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeCG), Id: proto.Uint32(1), Number: proto.Uint32(1)}})
		})
	}
	illus := login()
	if len(illus) != 1 || illus[0].GetId() != 0 || !slices.Equal(illus[0].GetIllusList(), []uint32{1}) {
		t.Fatalf("SC_11003.illus %v, expected one entry: shown 0, owned [1]", illus)
	}
	change := func(id uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		if err := game.handleChangeCgPainting(client, &protobuf.CS_11036{Id: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_11037](t, client, 11037).GetResult()
	}
	if r := change(1); r != 0 {
		t.Fatalf("showing the owned CG: result %d", r)
	}
	if got := login()[0].GetId(); got != 1 {
		t.Errorf("SC_11003.illus shows %d after CS_11036, expected 1", got)
	}
	if r := change(2); r == 0 {
		t.Error("a CG not owned was accepted")
	}
	if r := change(0); r != 0 {
		t.Errorf("back to the secretary (0): result %d", r)
	}
	if got := login()[0].GetId(); got != 0 {
		t.Errorf("SC_11003.illus shows %d after choosing 0", got)
	}
}

// TestEngine_ShopNpcCondition: an activity shop goods with limit_args
// ["npc", activity, 1] sells only while the activity's lent ship is in the
// dock, and with 0 only while it is not (ActivityCommodity:ShouldShow).
func TestEngine_ShopNpcCondition(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	const activity = 51228
	check := func(required uint32) bool {
		t.Helper()
		raw, _ := json.Marshal([]any{[]any{"npc", activity, required}})
		var unlocked bool
		inTx(t, game, c.ID, func(tx *Tx) error {
			var err error
			unlocked, err = tx.goodsUnlocked(raw, time.Now())
			return err
		})
		return unlocked
	}
	if check(1) || !check(0) {
		t.Fatalf("without the lent ship: required %v, not required %v; expected false, true", check(1), check(0))
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, c.ID, activity, npcLoanList, 42, 1)
	})
	if !check(1) || check(0) {
		t.Fatalf("with the lent ship: required %v, not required %v; expected true, false", check(1), check(0))
	}
}

// TestEngine_StartIntimacy: the ships of gameset
// favorability_special_character start with their own affinity (Le
// Fantasque, 801101, at 81.00); any other at 50.00.
func TestEngine_StartIntimacy(t *testing.T) {
	if got := NewShip(1, 801101).Intimacy; got != 8100 {
		t.Errorf("Le Fantasque starts at %d, expected 8100", got)
	}
	if got := NewShip(1, 101011).Intimacy; got != newShipIntimacy {
		t.Errorf("a regular ship starts at %d, expected %d", got, newShipIntimacy)
	}
}
