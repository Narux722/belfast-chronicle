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
