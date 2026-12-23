package game

import (
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_RandomSkin: a Random Skin gives a skin of its pool
// (combination_display) and, with all the pool's already obtained, gems.
func TestEngine_RandomSkin(t *testing.T) {
	official(t)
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
	box, pool := ids[0], randomSkinBoxes()[ids[0]]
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
	ofPool := map[uint32]bool{}
	for _, o := range pool {
		ofPool[o.skin] = true
	}
	first := open()
	if len(first) != 1 || first[0].GetType() != dropTypeSkin || !ofPool[first[0].GetId()] {
		t.Fatalf("without any skin: %v came out, one of the pool was expected", first)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, o := range pool {
			if o.skin == first[0].GetId() {
				continue
			}
			if err := tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeSkin, o.skin, 1)}); err != nil {
				return err
			}
		}
		return nil
	})
	for _, d := range open() {
		if d.GetType() != dropTypeResource || d.GetId() != ResourceFreeGem || d.GetNumber() == 0 {
			t.Errorf("with all the pool's: %v came out, gems were expected", d)
		}
	}
}

// TestEngine_RandomSkin_ListedInTheText: the boxes without a pool in the tables
// have it in their text: 69903's nine skins with their odds, 86212's 77 that
// draw only among the ones the commander lacks and give 680 gems when none is
// left. A "Mystery" book or tech pack can come by mail too.
func TestEngine_RandomSkin_ListedInTheText(t *testing.T) {
	official(t)
	total := uint32(0)
	for _, option := range randomSkinBoxes()[69903] {
		total += option.weight
	}
	if n := len(randomSkinBoxes()[69903]); n != 9 || total != 100*100 {
		t.Errorf("69903: %d skins that add up to %d (9, 10000)", n, total)
	}
	for _, box := range []uint32{69904, 69905, 69908, 69909, 69911, 69912, 69913, 69915, 69916, 69917, 69954, 69955, 69960, 69961, 69962, 69963, 69964, 69965, 69968, 69969, 69970, 69972, 69973, 69974, 69975, 69978, 69979, 86212, 86215, 86219, 86226, 86407, 86420, 86426, 86427} {
		if !mailStorable(dropTypeVItem, box) || len(randomSkinBoxes()[box]) < 4 {
			t.Errorf("%d: %d skins", box, len(randomSkinBoxes()[box]))
		}
	}
	for _, box := range []uint32{54006, 54035, 54039} {
		if !mailStorable(dropTypeItem, box) {
			t.Errorf("a mail can't carry the mystery box %d", box)
		}
	}
	const box = 86212
	pool := randomSkinBoxes()[box]
	if len(pool) != 77 || randomSkinAllOwned()[box] != 680 || randomSkinAllOwned()[86407] != 1080 || randomSkinAllOwned()[86226] != 680 {
		t.Fatalf("%d skins, %d gems", len(pool), randomSkinAllOwned()[box])
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		won, err := tx.openRandomSkins([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, box, 78)})
		if err != nil {
			return err
		}
		skins := map[uint32]bool{}
		gems := uint32(0)
		for _, drop := range won {
			switch drop.GetType() {
			case dropTypeSkin:
				skins[drop.GetId()] = true
			case dropTypeResource:
				gems += drop.GetNumber()
			}
		}
		if len(skins) != 77 || gems != 680 {
			t.Errorf("78 boxes gave %d skins and %d gems", len(skins), gems)
		}
		return nil
	})
}
