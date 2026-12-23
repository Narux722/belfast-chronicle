//go:build !core

package game

// The real-money packs' table: pay_data_display.json, the client's, and the packs the
// shop sold in their day that the client no longer has (deleted_pay_packs.json, from
// the EN data history: the nine of Black Friday 2023). Theirs are the only rows of
// the table the game has to receive whole (shopSchemeState.clientRows).

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// payDataTable is the table's name in the client.
const payDataTable = "pay_data_display"

// payTable is the whole table as JSON, nil without the client's.
func payTable() ([]byte, error) {
	raw, err := gamedata.ServerFile("pay_data_display.json")
	if err != nil || raw == nil {
		return nil, err
	}
	deleted, err := deletedPayPacks()
	if err != nil || len(deleted) == 0 {
		return raw, err
	}
	var rows map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("server/pay_data_display.json: %w", err)
	}
	for id, row := range deleted {
		key := strconv.FormatUint(uint64(id), 10)
		if _, has := rows[key]; has {
			continue // the client has it again: its own row
		}
		if rows[key], err = json.Marshal(row); err != nil {
			return nil, err
		}
	}
	return json.Marshal(rows)
}

// deletedPayPacks are the packs the client no longer has, by id.
func deletedPayPacks() (map[uint32]map[string]json.RawMessage, error) {
	raw, err := gamedata.ServerFile("deleted_pay_packs.json")
	if err != nil || raw == nil {
		return nil, err
	}
	var file struct {
		Enabled bool                                  `json:"enabled"`
		Rows    map[uint32]map[string]json.RawMessage `json:"rows"`
	}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		return nil, fmt.Errorf("server/deleted_pay_packs.json: %w", err)
	}
	if !file.Enabled {
		return nil, nil
	}
	return file.Rows, nil
}
