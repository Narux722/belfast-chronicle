package gamedata

import (
	"strings"
	"testing"
)

// TestEngine_StrictJSON: DecodeStrict reads a configuration file, lets the
// note keys ("_comment", at any depth) pass and refuses a key the structure
// does not have, naming it.
func TestEngine_StrictJSON(t *testing.T) {
	type opcion struct {
		Enabled bool `json:"enabled"`
		Count   int  `json:"count"`
	}
	type config struct {
		Enabled bool              `json:"enabled"`
		Options map[string]opcion `json:"options"`
		List    []opcion          `json:"list"`
	}
	var ok config
	err := DecodeStrict([]byte(`{"_comment": "a note", "enabled": true,
		"options": {"a": {"_comment": ["another", "note"], "enabled": true, "count": 3}},
		"list": [{"_note": 1, "count": 2}]}`), &ok)
	if err != nil || !ok.Enabled || ok.Options["a"].Count != 3 || len(ok.List) != 1 || ok.List[0].Count != 2 {
		t.Fatalf("a well-written file: %v, %+v", err, ok)
	}
	for name, text := range map[string]string{
		"top":       `{"enabled": true, "enabeld": true}`,
		"in a map":  `{"options": {"a": {"cuont": 3}}}`,
		"in a list": `{"list": [{"count": 1, "extra": 2}]}`,
	} {
		var bad config
		err := DecodeStrict([]byte(text), &bad)
		if err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Errorf("misspelled key %s: %v, the refusal was expected", name, err)
		}
	}
	var broken config
	if err := DecodeStrict([]byte(`{"enabled": tru`), &broken); err == nil {
		t.Error("a broken JSON went through")
	}
}
