package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOracle_FramesWithExpiry_Data: the server's frames with an expiry are
// the client's rows with time_second (the 30-day ones).
func TestOracle_FramesWithExpiry_Data(t *testing.T) {
	seen := 0
	for kind, table := range map[uint32]string{dropTypeIconFrame: "item_data_frame", dropTypeChatFrame: "item_data_chat"} {
		for id, theRow := range tableClient(t, table) {
			row, _ := theRow.(map[string]any)
			if row == nil {
				continue
			}
			seconds, _ := row["time_second"].(float64)
			number, _ := row["id"].(float64)
			if got := frameLifetimes()[[2]uint32{kind, uint32(number)}]; float64(got) != seconds {
				t.Errorf("%s %s: time_second %v in the client, %d on the server", table, id, seconds, got)
			}
			if seconds > 0 {
				seen++
			}
		}
	}
	if seen == 0 || seen != len(frameLifetimes()) {
		t.Fatalf("%d frames with an expiry in the client, %d on the server", seen, len(frameLifetimes()))
	}
}

// TestEngine_FramesWithExpiry: a 30-day frame is listed with its end;
// receiving it again while it lasts adds another 30 days; expired it stops
// being the commander's, is taken off if worn, and receiving it again
// starts it from today. A common frame does not expire.
func TestEngine_FramesWithExpiry(t *testing.T) {
	official(t)
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	ctx := context.Background()
	var frame, hp uint32
	for key, seconds := range frameLifetimes() {
		if key[0] == dropTypeIconFrame && (frame == 0 || key[1] < frame) {
			frame, hp = key[1], seconds
		}
	}
	if frame == 0 {
		t.Fatal("no avatar frames with an expiry in the data")
	}
	const common = 101
	give := func(id uint32) {
		t.Helper()
		inTx(t, game, cmd, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeIconFrame), Id: proto.Uint32(id), Number: proto.Uint32(1)}})
		})
	}
	end := func(id uint32) (uint32, bool) {
		t.Helper()
		owned, err := attireFrames(ctx, game.DB.Queries, cmd)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(owned.icons, func(f *protobuf.IDTIMEINFO) bool { return f.GetId() == id })
		if i < 0 {
			return 0, false
		}
		return owned.icons[i].GetTime(), true
	}
	near := func(got uint32, want int64) bool { return int64(got) >= want-10 && int64(got) <= want+10 }
	now := serverNow().Unix()

	give(common)
	give(frame)
	if got, ok := end(common); !ok || got != 0 {
		t.Fatalf("common frame: end %d, listed %v", got, ok)
	}
	firstOne, ok := end(frame)
	if !ok || !near(firstOne, now+int64(hp)) {
		t.Fatalf("frame of %d s: end %d, wanted about %d", hp, firstOne, now+int64(hp))
	}
	give(frame)
	if got, _ := end(frame); got != firstOne+hp {
		t.Fatalf("received again: end %d, wanted %d", got, firstOne+hp)
	}

	// it is worn and expires
	if err := game.DB.SetIconFrame(ctx, db.SetIconFrameParams{CommanderID: cmd, IconFrame: frame}); err != nil {
		t.Fatal(err)
	}
	if look, err := appearance(ctx, game.DB.Queries, cmd); err != nil || look.IconFrame != frame {
		t.Fatalf("frame worn: %d (%v)", look.IconFrame, err)
	}
	expired := uint32(now - 60)
	if err := game.DB.SetTaskCounter(ctx, db.SetTaskCounterParams{CommanderID: cmd, SubType: attireSubIconFrameEnd, Target: frame, Value: expired}); err != nil {
		t.Fatal(err)
	}
	if _, ok := end(frame); ok {
		t.Error("an expired frame is still in the list")
	}
	if has, err := ownsAttire(ctx, game.DB.Queries, cmd, dropTypeIconFrame, frame); err != nil || has {
		t.Errorf("an expired frame is still the commander's (%v)", err)
	}
	if look, err := appearance(ctx, game.DB.Queries, cmd); err != nil || look.IconFrame != defaultAppearance {
		t.Errorf("the expired frame is still worn: %d (%v)", look.IconFrame, err)
	}
	give(frame)
	if got, ok := end(frame); !ok || !near(got, now+int64(hp)) {
		t.Errorf("received after expiring: end %d, wanted about %d", got, now+int64(hp))
	}
}

// TestEngine_FramesWithExpiry_WithoutEnd: a frame with an expiry saved
// without an end (what there was before keeping count) is forever, and
// receiving it again does not make it temporary.
func TestEngine_FramesWithExpiry_WithoutEnd(t *testing.T) {
	official(t)
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	ctx := context.Background()
	var bubble uint32
	for key := range frameLifetimes() {
		if key[0] == dropTypeChatFrame && (bubble == 0 || key[1] < bubble) {
			bubble = key[1]
		}
	}
	if bubble == 0 {
		t.Fatal("no chat frames with an expiry in the data")
	}
	if err := game.DB.AddAttireFrame(ctx, db.AddAttireFrameParams{CommanderID: cmd, DropType: dropTypeChatFrame, FrameID: bubble}); err != nil {
		t.Fatal(err)
	}
	inTx(t, game, cmd, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeChatFrame), Id: proto.Uint32(bubble), Number: proto.Uint32(1)}})
	})
	owned, err := attireFrames(ctx, game.DB.Queries, cmd)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(owned.chats, func(f *protobuf.IDTIMEINFO) bool { return f.GetId() == bubble })
	if i < 0 || owned.chats[i].GetTime() != 0 {
		t.Fatalf("frame saved without an end: %v", owned.chats)
	}
}
