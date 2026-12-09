//go:build !core

package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_TrainingOfIdols: Heart-Linking Harmony's PT page (5308,
// IdolV3PtPage) trains its three buffs with cmd 3. The server refused the
// cmd and the rotation left buff_time on its 2024 date, so the game hid the
// buffs.
func TestEngine_TrainingOfIdols(t *testing.T) {
	const page = 5308
	rot := rotationWith(t, page)
	if rot == "" {
		t.Skip("no rotation opens page 5308")
	}
	if !withRotationActive(t, rot) {
		return
	}
	config := activityConfigs[page]
	row, ok := eventPages().pts[config.ConfigID]
	if !ok {
		t.Fatal("no activity_event_pt row for 5308")
	}
	now := time.Now()
	if !ptInBuffTime(row, now) {
		t.Fatalf("buff_time %s: the rotation does not put it in its window", row.BuffTime)
	}
	groups := ptBuffGroups(row)
	if len(groups) != 3 {
		t.Fatalf("buff_group read: %v", groups)
	}
	ctx := context.Background()
	store := newBase(t)
	c := newTestCommander(t, store, now)
	level := func(n int) db.CommanderActivity {
		state, err := activityState(ctx, store.Queries, c.ID, config)
		if err != nil {
			t.Fatal(err)
		}
		state.Data1List = slices.Clone(row.Target[:n])
		if err := store.Queries.SaveActivity(ctx, db.SaveActivityParams(state)); err != nil {
			t.Fatal(err)
		}
		return state
	}
	tx := newTx(ctx, store.Queries, c.ID)
	info := func() *protobuf.ACTIVITYINFO {
		lists, err := activityKeyValues(ctx, store.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		info := &protobuf.ACTIVITYINFO{}
		ptBuffInfo(row, info, lists[page])
		return info
	}
	if got := info().Data3List; !slices.Equal(got, []uint32{groups[0][0], groups[1][0], groups[2][0]}) {
		t.Fatalf("buffs at the start: %v, each group's level 1 was expected", got)
	}
	state := level(3)
	if _, err := tx.trainPTBuff(config, row, state, 3, groups[0][1], now); err != nil {
		t.Fatalf("training with point 3: %v", err)
	}
	if got := info(); !slices.Equal(got.Data2List, []uint32{3}) || got.Data3List[0] != groups[0][1] {
		t.Fatalf("after training: data2_list %v, data3_list %v", got.Data2List, got.Data3List)
	}
	if _, err := tx.trainPTBuff(config, row, state, 3, groups[1][1], now); err != errPtClaimed {
		t.Errorf("point 3 twice: %v", err)
	}
	if _, err := tx.trainPTBuff(config, row, state, 6, groups[1][1], now); err != errPtNotReached {
		t.Errorf("point 6 with level 3: %v", err)
	}
	state = level(6)
	if _, err := tx.trainPTBuff(config, row, state, 6, groups[1][2], now); err != errPtBuffNext {
		t.Errorf("skipping a level: %v", err)
	}
	drops, err := tx.trainPTBuff(config, row, state, 6, groups[0][2], now)
	if err != nil {
		t.Fatalf("raising to the max: %v", err)
	}
	if len(drops) != 1 || drops[0].GetId() != 30355 {
		t.Fatalf("the max gave %v, item 30355 from drop_display was expected", drops)
	}
	if _, err := tx.trainPTBuff(config, row, state, 6, groups[0][2], now.AddDate(5, 0, 0)); err != errPtBuffTime {
		t.Errorf("after buff_time: %v", err)
	}
}
