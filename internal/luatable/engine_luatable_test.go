package luatable

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestEngine_LuaTable_Rows: the shapes the client's dumped tables use come
// out as the server's data has them.
func TestEngine_LuaTable_Rows(t *testing.T) {
	src := "pg = pg or {}\n" +
		"pg.base.sample = {}\n" +
		"pg.base.sample[1] = {\n" +
		"\tid = 1, -- a comment\n" +
		"\tname = \"Belfast\\n\\\"maid\\\"\",\n" +
		"\tlist = {1, 2.5, -3, 0x10},\n" +
		"\tpairs = {[1] = \"a\", [2] = \"b\"},\n" +
		"\tsparse = {[2] = \"b\", [5] = \"e\"},\n" +
		"\tholes = {nil, 2},\n" +
		"\tempty = {},\n" +
		"\tonly_nil = {nil},\n" +
		"\tglobal = ship_unlock,\n" +
		"\tlong = [[\nline 1\nline 2]],\n" +
		"\tlevel = [==[a]]b]==],\n" +
		"\tflags = {true, false},\n" +
		"\tnested = {{1, 2}, {x = 1}},\n" +
		"\tbyte = \"\\65\\066\",\n" +
		"\t\ufeffafter_bom = 1;\n" +
		"}\n" +
		"pg.sample[20] = {id = 20}\n" +
		"pg.other[3] = {id = 3}\n"
	rows, err := Rows(src, "sample")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"1": map[string]any{
			"id":        1.0,
			"name":      "Belfast\n\"maid\"",
			"list":      []any{1.0, 2.5, -3.0, 16.0},
			"pairs":     []any{"a", "b"},
			"sparse":    map[string]any{"2": "b", "5": "e"},
			"holes":     map[string]any{"2": 2.0},
			"empty":     []any{},
			"only_nil":  []any{},
			"long":      "line 1\nline 2",
			"level":     "a]]b",
			"flags":     []any{true, false},
			"nested":    []any{[]any{1.0, 2.0}, map[string]any{"x": 1.0}},
			"byte":      "AB",
			"after_bom": 1.0,
		},
		"20": map[string]any{"id": 20.0},
	}
	if !reflect.DeepEqual(rows, want) {
		got, _ := json.MarshalIndent(rows, "", " ")
		t.Errorf("rows:\n%s", got)
	}
	data, err := JSON(map[string]any{"1": map[string]any{"text": "<color=#fff>x</color> & y"}})
	if err != nil || string(data) != `{"1":{"text":"<color=#fff>x</color> & y"}}` {
		t.Errorf("JSON: %s (%v)", data, err)
	}
}

// TestEngine_LuaTable_Broken: a row that doesn't close is an error, not a
// row cut short.
func TestEngine_LuaTable_Broken(t *testing.T) {
	for _, src := range []string{
		"pg.base.sample[1] = {id = 1,",
		"pg.base.sample[1] = {name = \"open}",
		"pg.base.sample[1] = {text = [[never closed}",
		"pg.base.sample[1] = {[1 = 2}",
	} {
		if _, err := Rows(src, "sample"); err == nil || !strings.Contains(err.Error(), "row 1") {
			t.Errorf("%q: %v", src, err)
		}
	}
}
