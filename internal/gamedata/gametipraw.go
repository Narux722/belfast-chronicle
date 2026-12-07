package gamedata

import (
	"encoding/json"
	"fmt"
)

// GametipRows reads the gametip rows as they are, by key (local,
// 2026-11-30): the help texts whose tip is a list of {info} pages, which
// Gametip leaves out (game/clienttexts.go).
func GametipRows() (map[string]json.RawMessage, error) {
	raw, err := file("gametip")
	if err != nil {
		return nil, err
	}
	var rows map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("config table gametip: %w", err)
	}
	return rows, nil
}
