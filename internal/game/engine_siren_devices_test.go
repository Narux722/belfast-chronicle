package game

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// dropsOfEvent are what the drops of event id give, by type and id, its effects
// run one after the other as the client asks for them, on a map of template.
func dropsOfEvent(t *testing.T, id, template uint32, seed uint64) map[[2]uint32]uint32 {
	t.Helper()
	op := &worldOp{state: &worldState{}, m: &worldMap{TemplateID: template}, rng: worldRand(seed), reply: &protobuf.SC_33104{}}
	ev := newWorldEvent(id, 3, 3)
	for _, effect := range worldEvents[id].Effect {
		if err := op.runEffect(ev, op.resolveBranch(effect, ev), 0); err != nil {
			t.Fatalf("event %d, effect %d: %v", id, effect, err)
		}
	}
	counts := map[[2]uint32]uint32{}
	for _, drop := range op.drops {
		counts[[2]uint32{drop.GetType(), drop.GetId()}] += drop.GetNumber()
	}
	return counts
}

// templateOf is a map template of the difficulty.
func templateOf(t *testing.T, difficulty uint32) uint32 {
	t.Helper()
	best := uint32(0)
	for id, template := range worldTemplates {
		if template.Difficulty == difficulty && (best == 0 || id < best) {
			best = id
		}
	}
	if best == 0 {
		t.Fatalf("no template of difficulty %d", difficulty)
	}
	return best
}

// battles tells whether effect id is a battle or may turn into one (35, 36).
func battles(id uint32) bool {
	effect, ok := worldEffects[id]
	if !ok {
		return false
	}
	switch effect.EffectType {
	case worldEffectEnemy, worldEffectBattle:
		return true
	case worldEffectCondition:
		return slices.ContainsFunc(paramUints(effectParams(effect)), battles)
	case worldEffectRandom:
		return slices.ContainsFunc(effectParams(effect), func(raw json.RawMessage) bool {
			option := rawInts(raw)
			return len(option) == 2 && option[0] > 0 && battles(uint32(option[0]))
		})
	}
	return false
}

// TestEngine_Siren_DevicesPay: a Siren Data Logging Tower destroyed and the
// valuable one of the drifting supplies have no battle, and give their own loot;
// they are the only two that are put on a map and end on the branch of the
// promoted "Pawns" without one, and the others give nothing on top of theirs.
func TestEngine_Siren_DevicesPay(t *testing.T) {
	official(t)
	coins, tokens, coordinates := [2]uint32{dropTypeWorldItem, worldItemCoins}, [2]uint32{dropTypeWorldItem, worldItemTokens}, [2]uint32{dropTypeVItem, vitemMetaCoords}
	for _, difficulty := range []uint32{1, 3, 6} {
		template := templateOf(t, difficulty)
		refills := uint32(0)
		for seed := range uint64(200) {
			got := dropsOfEvent(t, 1110, template, seed)
			if got[coins] == 0 || got[tokens] == 0 {
				t.Fatalf("difficulty %d: the tower gives %v", difficulty, got)
			}
			refills += got[[2]uint32{dropTypeWorldItem, 251}] + got[[2]uint32{dropTypeWorldItem, 252}]
			if got[[2]uint32{dropTypeWorldItem, 253}] != 0 {
				t.Fatalf("difficulty %d: the tower gives a large refill", difficulty)
			}
		}
		if refills == 0 || refills > 100 {
			t.Errorf("difficulty %d: %d refills in 200 towers", difficulty, refills)
		}
		if got := dropsOfEvent(t, 5902, template, 1); got[coins] == 0 || got[coordinates] == 0 {
			t.Errorf("difficulty %d: the valuable supplies give %v", difficulty, got)
		}
	}
	fights := 0
	for id := range worldEvents {
		if !slices.Contains(worldEvents[id].Effect, worldBranchPromoted) {
			continue
		}
		op := &worldOp{state: &worldState{}, m: &worldMap{TemplateID: templateOf(t, 3)}, rng: worldRand(1)}
		if err := op.runEffect(newWorldEvent(id, 3, 3), 11303, 0); err != nil {
			t.Fatal(err)
		}
		battle := slices.ContainsFunc(worldEvents[id].Effect, battles)
		if battle {
			fights++
		}
		// 430, a wreck no event puts on a map
		if pays := len(op.drops) > 0; pays == battle && id != 430 {
			t.Errorf("event %d: a battle %v, its own loot %v", id, battle, op.drops)
		}
	}
	if fights < 200 {
		t.Errorf("%d events with a battle on that branch", fights)
	}
}
