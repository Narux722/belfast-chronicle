package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_LimitOfGear: of the J-class Crown (group 3660, maximum 2) 2 are
// kept and each extra copy gives 800 Core Data (59900); when none fits, the
// drop the client sees is the Core Data.
func TestEngine_LimitOfGear(t *testing.T) {
	limits, groups := equipLimits()
	if groups[3660] != 3660 || limits[3660].max != 2 || limits[3660].restoreItem != 59900 || limits[3660].restoreCount != 800 {
		t.Fatalf("equip_data_limit 3660: %+v (group %d)", limits[3660], groups[3660])
	}
	store := newBase(t)
	commander := newTestCommander(t, store, time.Now())
	ctx := context.Background()
	tx := newTx(ctx, store.Queries, commander.ID)
	crowns := &protobuf.DROPINFO{Type: proto.Uint32(dropTypeEquip), Id: proto.Uint32(3660), Number: proto.Uint32(3)}
	if err := tx.grantDrops([]*protobuf.DROPINFO{crowns}); err != nil {
		t.Fatal(err)
	}
	if crowns.GetNumber() != 2 {
		t.Errorf("%d crowns are shown", crowns.GetNumber())
	}
	other := &protobuf.DROPINFO{Type: proto.Uint32(dropTypeEquip), Id: proto.Uint32(3660), Number: proto.Uint32(1)}
	if err := tx.grantDrops([]*protobuf.DROPINFO{other}); err != nil {
		t.Fatal(err)
	}
	if other.GetType() != dropTypeItem || other.GetId() != 59900 || other.GetNumber() != 800 {
		t.Errorf("the extra crown is shown as %d/%d x%d", other.GetType(), other.GetId(), other.GetNumber())
	}
	gear, err := store.Queries.ListEquipments(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range gear {
		if row.EquipID == 3660 && row.Count != 2 {
			t.Errorf("crowns kept: %d", row.Count)
		}
	}
	items, err := store.Queries.ListItems(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ItemID == 59900 && item.Count != 1600 {
			t.Errorf("Core Data: %d, expected 1600", item.Count)
		}
	}
}
