//go:build !core

package gamedata

import (
	"encoding/json"
	"fmt"
)

// GametipRows reads the gametip rows as they are, by key: the help texts
// whose tip is a list of {info} pages, which Gametip leaves out.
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
