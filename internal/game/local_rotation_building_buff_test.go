//go:build !core

package game

// The event's buildings (type 67, 30412 in r02).

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_BuildingBuff_Raise: material 59164 (virtual_type 12) adds to
// the page's list 1; raising a building takes material[level] (10 and 15,
// from activity_event_building) and raises its level in list 2, as the
// client does (activityoperationcommand.lua); at its cap (#buff = 3),
// without material or with a foreign building, it refuses; SC_11200 brings
// both lists the client indexes.
func TestOracle_BuildingBuff_Raise(t *testing.T) {
	// 30412 (Iris of Light and Dark) with its rotation active, if any opens it
	if !withRotationOf(t, 30412, "2026-11-29") {
		return
	}
	cafe := buildingConfigs()[1]
	if len(cafe.Buff) != 3 || len(cafe.Material) != 2 || cafe.Material[0][0][2] != 10 || cafe.Material[1][0][2] != 15 {
		t.Fatalf("building 1: %+v, the client says 3 buffs and material 10 and 15 of 59164", cafe)
	}
	const act = 30412
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeBuildingBuff {
		t.Fatalf("30412: %+v, the client says type 67", old)
	}
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeBuildingBuff, ConfigData: old.ConfigData, Time: gamedata.Window{Always: true}}
	defer func() { activityConfigs[act] = old }()
	config := activityConfigs[act]

	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(59164), Number: proto.Uint32(25)}})
	})
	lists := func() (material, level uint32) {
		reply, err := game.activityList(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range reply.GetActivityList() {
			if info.GetId() != act {
				continue
			}
			keys := map[uint32]bool{}
			for _, list := range info.GetDate1KeyValueList() {
				keys[list.GetKey()] = true
				for _, kv := range list.GetValueList() {
					switch {
					case list.GetKey() == 1 && kv.GetKey() == 59164:
						material = kv.GetValue()
					case list.GetKey() == 2 && kv.GetKey() == 1:
						level = kv.GetValue()
					}
				}
			}
			if !keys[1] || !keys[2] {
				t.Fatalf("30412's SC_11200 without lists 1 and 2: %v", info.GetDate1KeyValueList())
			}
		}
		return material, level
	}
	raise := func(building uint32) error {
		var err error
		inTx(t, game, c.ID, func(tx *Tx) error {
			if err = tx.raiseBuilding(config, building); refused(err) {
				return nil
			}
			return err
		})
		return err
	}
	if m, _ := lists(); m != 25 {
		t.Fatalf("material after the drop: %d, expected 25", m)
	}
	if err := raise(1); err != nil {
		t.Fatal(err)
	}
	if m, n := lists(); m != 15 || n != 2 {
		t.Errorf("after raising to 2: material %d level %d, expected 15 and 2", m, n)
	}
	if err := raise(1); err != nil {
		t.Fatal(err)
	}
	if m, n := lists(); m != 0 || n != 3 {
		t.Errorf("after raising to 3: material %d level %d, expected 0 and 3", m, n)
	}
	if err := raise(1); err != errBuildingTop {
		t.Errorf("level 4: %v, the cap's refusal was expected", err)
	}
	if err := raise(2); err != ErrNotEnough {
		t.Errorf("without material: %v", err)
	}
	if err := raise(9); err != errBuildingNotOfPage {
		t.Errorf("another's building: %v", err)
	}
}
