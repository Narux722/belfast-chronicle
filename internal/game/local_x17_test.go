//go:build !core

package game

// Tres reglas de la capa que estaban dentro del motor sin interruptor
// El motor hace lo oficial; la capa, lo de antes.

import (
	"sort"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_X17_Marcos: el marco de un PT_OTHER (87) se cobra con los puntos
// alcanzados; con avatar_frames_reached (event_pt.json) se dan por
// alcanzados, como antes.
func TestLocal_X17_Marcos(t *testing.T) {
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
		t.Fatal("ninguna página de marco (87) con datos")
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	apagada := eventPTSettings()
	apagada.framesReached = false
	conValor(t, &eventPTSettings, apagada)
	if got := localFramePoints(0, target); got != 0 {
		t.Errorf("apagada: %d puntos, el motor no los cuenta", got)
	}
	_, _, err := game.commit(t.Context(), c.ID, func(tx *Tx) error {
		_, err := tx.claimAvatarFrame(config, 1)
		return err
	})
	if err != errPtNotReached {
		t.Errorf("apagada: cobrar sin puntos dio %v, se esperaba el rechazo", err)
	}
	prendida := apagada
	prendida.framesReached = true
	conValor(t, &eventPTSettings, prendida)
	if got := localFramePoints(0, target); got != target {
		t.Errorf("prendida: %d puntos, se esperaba el objetivo %d", got, target)
	}
	var drops []*protobuf.DROPINFO
	enTx(t, game, c.ID, func(tx *Tx) (err error) {
		drops, err = tx.claimAvatarFrame(config, 1)
		return err
	})
	if len(drops) != 1 || drops[0].GetType() != dropTypeIconFrame {
		t.Errorf("prendida: el cobro dio %v", drops)
	}
}

// TestLocal_X17_RandomSkin: el motor sortea entre todas las skins del pool y
// una repetida da gemas; con random_skin_lacking_first (free_packs.json),
// primero las que faltan.
func TestLocal_X17_RandomSkin(t *testing.T) {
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
		t.Fatal("ninguna Random Skin con 2 a 12 skins")
	}
	box, pool = ids[0], randomSkinBoxes()[ids[0]]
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
	randomSkinLacking = true
	t.Cleanup(func() { randomSkinLacking = false; _ = loadFreePacks() })
	vistas := map[uint32]bool{}
	for range pool {
		for _, d := range abrir() {
			if d.GetType() != dropTypeSkin {
				t.Fatalf("prendida, con skins por conseguir: salió %v", d)
			}
			vistas[d.GetId()] = true
		}
	}
	if len(vistas) != len(pool) {
		t.Errorf("prendida: %d skins distintas de %d", len(vistas), len(pool))
	}
	randomSkinLacking = false
	for _, d := range abrir() {
		if d.GetType() != dropTypeResource || d.GetId() != ResourceFreeGem || d.GetNumber() == 0 {
			t.Errorf("apagada, con todas: salió %v, se esperaban gemas", d)
		}
	}
}

// TestLocal_X17_PTDelPase: el PT del pack del pase va con la primera compra
// (limit_arg 1); con repeat_pass_pt (free_packs.json), con cada una.
func TestLocal_X17_PTDelPase(t *testing.T) {
	repeatPassPt = false
	t.Cleanup(func() { _ = loadFreePacks() })
	if localRepeatPassPt() {
		t.Error("apagada: suma en cada compra")
	}
	repeatPassPt = true
	if !localRepeatPassPt() {
		t.Error("prendida: no suma en cada compra")
	}
}
