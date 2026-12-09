//go:build !core

package game

// Three layer rules that were inside the engine without a switch. The engine
// does the official thing; the layer, the old one.

import (
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_EngineSwitch_Frames: a PT_OTHER (87) frame is claimed with the
// points reached; with avatar_frames_reached (event_pt.json) they count as
// reached, as before.
func TestLocal_EngineSwitch_Frames(t *testing.T) {
	var config activityConfig
	var target uint32
	ids := make([]uint32, 0)
	for id, c := range activityConfigs {
		if c.Type == activityTypePTOther {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if f, ok := eventPages().frames[activityConfigs[id].ConfigID]; ok && f.IconFrame != 0 && f.Target > 0 {
			config, target = activityConfigs[id], f.Target
			break
		}
	}
	if config.ID == 0 {
		t.Fatal("no frame page (87) with data")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	off := eventPTSettings()
	off.framesReached = false
	withValue(t, &eventPTSettings, off)
	if got := localFramePoints(0, target); got != 0 {
		t.Errorf("off: %d points, the engine does not count them", got)
	}
	_, _, err := game.commit(t.Context(), c.ID, func(tx *Tx) error {
		_, err := tx.claimAvatarFrame(config, 1)
		return err
	})
	if err != errPtNotReached {
		t.Errorf("off: claiming without points gave %v, the refusal was expected", err)
	}
	on := off
	on.framesReached = true
	withValue(t, &eventPTSettings, on)
	if got := localFramePoints(0, target); got != target {
		t.Errorf("on: %d points, expected the target %d", got, target)
	}
	var drops []*protobuf.DROPINFO
	inTx(t, game, c.ID, func(tx *Tx) (err error) {
		drops, err = tx.claimAvatarFrame(config, 1)
		return err
	})
	if len(drops) != 1 || drops[0].GetType() != dropTypeIconFrame {
		t.Errorf("on: the claim gave %v", drops)
	}
}

// TestLocal_EngineSwitch_RandomSkin: the engine draws among all the pool's
// skins and a repeated one gives gems; with random_skin_lacking_first
// (free_packs.json), the missing ones first.
func TestLocal_EngineSwitch_RandomSkin(t *testing.T) {
	var box uint32
	var pool []randomSkinOption
	ids := make([]uint32, 0)
	for id, p := range randomSkinBoxes() {
		if len(p) >= 2 && len(p) <= 12 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		t.Fatal("no Random Skin with 2 to 12 skins")
	}
	box, pool = ids[0], randomSkinBoxes()[ids[0]]
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	open := func() []*protobuf.DROPINFO {
		var out []*protobuf.DROPINFO
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			out, err = tx.openRandomSkins([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, box, 1)})
			if err != nil {
				return err
			}
			return tx.grantDrops(out)
		})
		return out
	}
	randomSkinLacking = true
	t.Cleanup(func() { randomSkinLacking = false; _ = loadFreePacks() })
	views := map[uint32]bool{}
	for range pool {
		for _, d := range open() {
			if d.GetType() != dropTypeSkin {
				t.Fatalf("on, with skins to get: %v came out", d)
			}
			views[d.GetId()] = true
		}
	}
	if len(views) != len(pool) {
		t.Errorf("on: %d different skins of %d", len(views), len(pool))
	}
	randomSkinLacking = false
	for _, d := range open() {
		if d.GetType() != dropTypeResource || d.GetId() != ResourceFreeGem || d.GetNumber() == 0 {
			t.Errorf("off, with all of them: %v came out, gems were expected", d)
		}
	}
}

// TestLocal_EngineSwitch_PTOfPass: the pass pack's PT goes with the first
// purchase (limit_arg 1); with repeat_pass_pt (free_packs.json), with each one.
func TestLocal_EngineSwitch_PTOfPass(t *testing.T) {
	repeatPassPt = false
	t.Cleanup(func() { _ = loadFreePacks() })
	if localRepeatPassPt() {
		t.Error("off: it adds on every purchase")
	}
	repeatPassPt = true
	if !localRepeatPassPt() {
		t.Error("on: it does not add on every purchase")
	}
}
