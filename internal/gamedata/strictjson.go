package gamedata

import (
	"bytes"
	"encoding/json"
	"strings"
)

// DecodeStrict decodes a config file into v and refuses a key v has no field
// for: a mistyped option would otherwise read as its zero value without a
// word. Keys starting with "_" ("_comment") are notes, dropped at any depth
// before decoding.
func DecodeStrict(raw []byte, v any) error {
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return err
	}
	clean, err := json.Marshal(dropNotes(tree))
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(clean))
	decoder.DisallowUnknownFields()
	return decoder.Decode(v)
}

// dropNotes takes the "_" keys out of every object of a decoded JSON value.
func dropNotes(value any) any {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if strings.HasPrefix(key, "_") {
				delete(v, key)
				continue
			}
			v[key] = dropNotes(child)
		}
	case []any:
		for i, child := range v {
			v[i] = dropNotes(child)
		}
	}
	return value
}
