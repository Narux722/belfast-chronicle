//go:build !core

package game

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestLocal_NewCommanderAwards: the base folder leaves the commander's level
// rewards (4) and the stage rewards (30209) open, for a commander that has none;
// a profile whose commander has them closes both with a rule of its own.
func TestLocal_NewCommanderAwards(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(realData, "EN", "server", "table_overrides.json"))
	if err != nil {
		t.Fatal(err)
	}
	var base struct {
		Rules []struct {
			Comment string   `json:"comment"`
			IDs     []uint32 `json:"ids"`
		} `json:"activity_template"`
	}
	if err := json.Unmarshal(raw, &base); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{4, 30209} {
		for _, rule := range base.Rules {
			if slices.Contains(rule.IDs, id) {
				t.Errorf("the base folder's rule %q changes activity %d", rule.Comment, id)
			}
		}
		config, ok := activityConfigs[id]
		if !ok || config.Time.Open(time.Now()) {
			t.Errorf("activity %d with the profile that closes it: known %v, open", id, ok)
		}
	}
}
