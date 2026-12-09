//go:build !core

package game

// What the layer sends the game in its tables (ClientDerived, what
// `client-tables` gives) must have the client table's type: the game's Lua
// does not convert it (the META books' usage_arg sent as a list;
// MetaQuickTacticsLayer does tonumber and crashes with nil).

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// typeJSON is a value's class as the game's Lua sees it.
func typeJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil || len(raw) == 0 {
		return "?"
	}
	switch raw[0] {
	case '"':
		return "string"
	case '[', '{':
		return "table"
	case 't', 'f':
		return "bool"
	case 'n':
		return "nil"
	}
	return "number"
}

// blankText is the empty text, as the client writes "nothing" in a field.
func blankText(v any) bool {
	s, ok := v.(string)
	return ok && s == ""
}

func TestLocal_ClientSync_TypesOfTheClient(t *testing.T) {
	derived := ClientDerived(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	if len(derived) == 0 {
		t.Fatal("ClientDerived returned nothing")
	}
	if got := derived["item_data_statistics"]["16031"]["usage_arg"]; got != nil {
		if s, ok := got.(string); !ok || s == "" {
			t.Errorf("META book 16031: usage_arg %#v, the client has it as text ('100')", got)
		}
	}
	for table, rows := range derived {
		t.Run(table, func(t *testing.T) {
			client := tableClient(t, table)
			for key, fields := range rows {
				row, ok := client[key].(map[string]any)
				if !ok {
					continue // a row the client does not have: there is no type to compare with
				}
				for field, value := range fields {
					if strings.Contains(field, ".") {
						continue // a field inside another (config_client.x)
					}
					official, ok := row[field]
					if !ok {
						continue
					}
					if field == "time" {
						continue // pg.TimeMgr:inTime takes 'always', 'stop' or the dates
					}
					if blankText(official) || blankText(value) {
						continue // "" is "nothing" (other rows use it): the client looks at the type before using it (pt_drop_display, limit_period)
					}
					if a, b := typeJSON(official), typeJSON(value); a != b {
						t.Errorf("%s %s.%s: the client has %s (%v), the server sends %s (%v)", table, key, field, a, official, b, value)
					}
				}
			}
		})
	}
}

// TestLocal_Events_PTWithoutClientInGame: with page 5185 open, the game sees
// before the battle the Festive Shooting Stars 3-1's boss pays, with the
// layer's multiplier.
func TestLocal_Events_PTWithoutClientInGame(t *testing.T) {
	now := time.Now()
	if _, open := openActivity(5185, now); !open {
		t.Skip("page 5185 is closed in the test data")
	}
	row := ClientDerived(now)["expedition_activity_template"]["301000"]["pt_drop_display"]
	want := fmt.Sprint([]uint32{5185, dropTypeResource, 391, uint32(70*clientTableScale() + 0.5)})
	if !strings.Contains(fmt.Sprint(row), want) {
		t.Errorf("3-1 in the game: pt_drop_display %v, %s is missing", row, want)
	}
}
