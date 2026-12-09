package gamedata

// The count of changed rows of the startup log.

import (
	"encoding/json"
	"testing"
)

// TestEngine_Overrides_Count: a rule that only adds rows (the overlay) does
// not count as a change of the rows it does not touch; one with Set counts
// its own.
func TestEngine_Overrides_Count(t *testing.T) {
	raw := []byte(`{"1": {"id": 1, "a": 1}, "2": {"id": 2, "a": 2}, "3": {"id": 3, "a": 3}}`)
	overlay := Rule{Comment: "overlay", Add: map[string]json.RawMessage{"4": json.RawMessage(`{"id": 4, "a": 4}`)}, replace: true}
	set := Rule{IDs: []uint32{2}, Set: map[string]json.RawMessage{"a": json.RawMessage(`20`)}}
	_, added, changed, err := applyRules("test", raw, []Rule{overlay})
	if err != nil || added != 1 || changed != 0 {
		t.Errorf("only the overlay: %d added, %d changed (%v); expected 1 and 0", added, changed, err)
	}
	out, added, changed, err := applyRules("test", raw, []Rule{overlay, set})
	if err != nil || added != 1 || changed != 1 {
		t.Errorf("overlay and a set: %d added, %d changed (%v); expected 1 and 1", added, changed, err)
	}
	var rows map[string]map[string]int
	if json.Unmarshal(out, &rows) != nil || rows["2"]["a"] != 20 || rows["4"]["a"] != 4 {
		t.Errorf("rows: %s", out)
	}
}
