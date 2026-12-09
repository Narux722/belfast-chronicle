//go:build !core

package game

import "testing"

// TestLocal_Affinity_ByThree: with affinity.json the gain is multiplied and
// the game sees the multiplied gifts.
func TestLocal_Affinity_ByThree(t *testing.T) {
	if affinityLayer() <= 1 {
		t.Skip("affinity layer off")
	}
	if got := localAffinityGain(100); got != uint32(100*affinityLayer()) {
		t.Errorf("gain of 100: %d", got)
	}
	rows := map[string]map[string]map[string]any{}
	clientSyncRows(func(table, key, field string, value any) {
		if rows[table] == nil {
			rows[table] = map[string]map[string]any{}
		}
		if rows[table][key] == nil {
			rows[table][key] = map[string]any{}
		}
		rows[table][key][field] = value
	})
	arg, ok := rows["item_data_statistics"]["180002"]["usage_arg"].([]uint32)
	if !ok || len(arg) != 2 || arg[1] != localAffinityGain(100) {
		t.Errorf("gift 180002 in the game: %v", rows["item_data_statistics"]["180002"])
	}
}

// TestLocal_Affinity_Secretary: what the main secretary earns in two periods
// (2.00 in the engine) goes through the layer's multiplier.
func TestLocal_Affinity_Secretary(t *testing.T) {
	before, after := secretaryAfterTwoPeriods(t)
	if expected := min(before+localAffinityGain(200), secretaryAffinityCap); after != expected {
		t.Errorf("secretary: %d -> %d, expected %d", before, after, expected)
	}
}
