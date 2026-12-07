package game

import (
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_RandomSkin: una Random Skin da una skin de su pool
// (combination_display) y, con todas las del pool ya conseguidas, gemas.
func TestMotor_RandomSkin(t *testing.T) {
	oficial(t)
	ids := make([]uint32, 0)
	for id, p := range randomSkinBoxes() {
		if len(p) >= 2 && len(p) <= 12 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		t.Fatal("ninguna Random Skin con 2 a 12 skins")
	}
	box, pool := ids[0], randomSkinBoxes()[ids[0]]
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	abrir := func() []*protobuf.DROPINFO {
		var out []*protobuf.DROPINFO
		enTx(t, game, c.ID, func(tx *Tx) (err error) {
			out, err = tx.openRandomSkins([]*protobuf.DROPINFO{dropInfo(dropTypeVItem, box, 1)})
			if err != nil {
				return err
			}
			return tx.grantDrops(out)
		})
		return out
	}
	delPool := map[uint32]bool{}
	for _, o := range pool {
		delPool[o.skin] = true
	}
	primera := abrir()
	if len(primera) != 1 || primera[0].GetType() != dropTypeSkin || !delPool[primera[0].GetId()] {
		t.Fatalf("sin ninguna skin: salió %v, se esperaba una del pool", primera)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		for _, o := range pool {
			if o.skin == primera[0].GetId() {
				continue
			}
			if err := tx.grantDrops([]*protobuf.DROPINFO{dropInfo(dropTypeSkin, o.skin, 1)}); err != nil {
				return err
			}
		}
		return nil
	})
	for _, d := range abrir() {
		if d.GetType() != dropTypeResource || d.GetId() != ResourceFreeGem || d.GetNumber() == 0 {
			t.Errorf("con todas las del pool: salió %v, se esperaban gemas", d)
		}
	}
}
