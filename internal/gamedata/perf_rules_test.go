package gamedata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// rulesOfBefore is applyRules as it was before it stopped decoding and
// rewriting the rows no rule touches: each numeric row went through a map
// and was written again, and the whole table through json.Marshal. It stays
// here as a reference: what the new path gives must be the same JSON.
func rulesOfBefore(name string, raw []byte, rules []Rule) ([]byte, int, int, error) {
	if len(rules) == 0 {
		return raw, 0, 0, nil
	}
	changed := 0
	byKey := slices.ContainsFunc(rules, func(rule Rule) bool { return len(rule.Keys) > 0 })
	apply := func(key string, id uint32, numeric bool, row map[string]json.RawMessage) {
		touched := false
		for _, rule := range rules {
			if len(rule.Set) > 0 && rule.matches(key, id, numeric, row) {
				for field, value := range rule.Set {
					row[field] = value
				}
				touched = true
			}
		}
		if touched {
			changed++
		}
	}
	added := 0
	var out []byte
	var err error
	if raw[0] == '[' {
		var list []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return raw, 0, 0, nil
		}
		have := map[string]int{}
		for i, row := range list {
			var id uint32
			if json.Unmarshal(row["id"], &id) == nil {
				have[strconv.FormatUint(uint64(id), 10)] = i
			}
		}
		for _, rule := range rules {
			for key, value := range rule.Add {
				var row map[string]json.RawMessage
				index, exists := have[key]
				if (exists && !rule.replace) || json.Unmarshal(value, &row) != nil {
					continue
				}
				if _, ok := row["id"]; !ok {
					row["id"] = json.RawMessage(key)
				}
				if exists {
					list[index] = row
				} else {
					list = append(list, row)
					have[key] = len(list) - 1
				}
				added++
			}
		}
		for _, row := range list {
			var id uint32
			if json.Unmarshal(row["id"], &id) == nil {
				apply(strconv.FormatUint(uint64(id), 10), id, true, row)
			}
		}
		out, err = json.Marshal(list)
	} else {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return raw, 0, 0, nil
		}
		for _, rule := range rules {
			for key, value := range rule.Add {
				if _, have := object[key]; have && !rule.replace {
					continue
				}
				object[key] = value
				added++
			}
		}
		for key, value := range object {
			id, err := strconv.ParseUint(key, 10, 32)
			numeric := err == nil
			if !numeric && !byKey {
				continue
			}
			var row map[string]json.RawMessage
			if json.Unmarshal(value, &row) != nil {
				continue
			}
			apply(key, uint32(id), numeric, row)
			if object[key], err = json.Marshal(row); err != nil {
				return nil, 0, 0, err
			}
		}
		out, err = json.Marshal(object)
	}
	if err != nil {
		return nil, 0, 0, fmt.Errorf("config table %s: overrides: %w", name, err)
	}
	return out, added, changed, nil
}

// sameJSON says whether two documents are the same JSON: the same values,
// regardless of key order and whitespace. Numbers are compared as written.
func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	read := func(raw []byte) any {
		var value any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	return reflect.DeepEqual(read(a), read(b))
}

// TestPerf_Tables_RulesMatchTheOldPath: for each table of the data that has
// an overlay or rules, the new path (only the rows a rule touches are
// decoded and rewritten) gives the same JSON as the old one, with the same
// counts of added and changed rows.
func TestPerf_Tables_RulesMatchTheOldPath(t *testing.T) {
	if testing.Short() {
		t.Skip("decodes each table with rules twice")
	}
	if os.Getenv("BELFAST_PERF_CHILD") == "" {
		// in a process of its own: the tables' rules are read once per
		// process, and another test may have read them from a test folder
		child := exec.Command(os.Args[0], "-test.run", "^TestPerf_Tables_RulesMatchTheOldPath$", "-test.v")
		child.Env = append(os.Environ(), "BELFAST_PERF_CHILD=1", "BELFAST_DATA=../../data")
		sortie, err := child.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, sortie)
		}
		for _, line := range strings.Split(string(sortie), "\n") {
			if strings.Contains(line, "equal to the old path") {
				t.Log(strings.TrimSpace(line))
			}
		}
		return
	}
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, sub := range []string{"sharecfgdata", "ShareCfg"} {
		files, _ := filepath.Glob(filepath.Join(RegionDir(), sub, "*.json"))
		for _, file := range files {
			names[strings.TrimSuffix(filepath.Base(file), ".json")] = true
		}
	}
	if len(names) < 100 {
		t.Fatalf("only %d tables in %s", len(names), RegionDir())
	}
	withRules, withChanges := 0, 0
	for name := range names {
		raw, err := rawFile(name)
		if err != nil {
			continue
		}
		rules := tableRulesExt(name)
		if overlay := overlayRule(name); overlay != nil {
			rules = append([]Rule{*overlay}, rules...)
		}
		if len(rules) == 0 {
			continue
		}
		withRules++
		before, addedBefore, changedBefore, errBefore := rulesOfBefore(name, raw, rules)
		now, added, changed, err := applyRules(name, raw, rules)
		if (err == nil) != (errBefore == nil) {
			t.Errorf("%s: error %v, before %v", name, err, errBefore)
			continue
		}
		if err != nil {
			continue
		}
		if added != addedBefore || changed != changedBefore {
			t.Errorf("%s: %d rows added and %d changed, before %d and %d", name, added, changed, addedBefore, changedBefore)
		}
		if changed > 0 {
			withChanges++
		}
		if !sameJSON(t, before, now) {
			t.Errorf("%s: the table with its rules is not the old one", name)
		}
	}
	if withRules == 0 {
		t.Fatal("no table with an overlay or rules: the test looked at nothing")
	}
	t.Logf("%d tables with an overlay or rules (%d with changed rows), equal to the old path", withRules, withChanges)
}

// TestPerf_Tables_RulesSmallCases: the same on hand-built cases, with what
// the new path treats differently: rows no rule picks by their key, picked
// rows the where leaves out, rows that are not objects, keys by name, added
// and replaced rows.
func TestPerf_Tables_RulesSmallCases(t *testing.T) {
	raw := func(text string) json.RawMessage { return json.RawMessage(text) }
	table := []byte(`{
"1":{"b":1,"a":"x","kind":1},
"2":{"kind":2,"a":"y"},
"3":7,
"name":{"key_value":5},
"all":[1,2,3],
"10":{"a":"z","kind":1}
}`)
	cases := map[string][]Rule{
		"only adds":           {{Add: map[string]json.RawMessage{"4": raw(`{"z":1,"a":2}`), "1": raw(`{"other":1}`)}}},
		"adds and replaces":   {{Add: map[string]json.RawMessage{"4": raw(`{"z":1,"a":2}`), "1": raw(`{"other":1}`)}, replace: true}},
		"set by ids":          {{IDs: []uint32{2, 3, 99}, Set: map[string]json.RawMessage{"a": raw(`"changed"`), "fresh": raw(`[1, 2]`)}}},
		"set to all":          {{Set: map[string]json.RawMessage{"kind": raw(`9`)}}},
		"set with where":      {{Where: map[string][]json.RawMessage{"kind": {raw(`1`)}}, Set: map[string]json.RawMessage{"a": raw(`"one"`)}}},
		"where that picks no": {{IDs: []uint32{1}, Where: map[string][]json.RawMessage{"kind": {raw(`5`)}}, Set: map[string]json.RawMessage{"a": raw(`"no"`)}}},
		"by name":             {{Keys: []string{"name"}, Set: map[string]json.RawMessage{"key_value": raw(`6`)}}},
		"several":             {{Add: map[string]json.RawMessage{"5": raw(`{"kind":1,"a":"n"}`)}, replace: true}, {Where: map[string][]json.RawMessage{"kind": {raw(`1`)}}, Set: map[string]json.RawMessage{"a": raw(`"one"`)}}, {Keys: []string{"name", "1"}, Set: map[string]json.RawMessage{"k": raw(`true`)}}},
	}
	for name, rules := range cases {
		before, addedBefore, changedBefore, errBefore := rulesOfBefore("test", table, rules)
		now, added, changed, err := applyRules("test", table, rules)
		if err != nil || errBefore != nil {
			t.Errorf("%s: error %v, before %v", name, err, errBefore)
			continue
		}
		if added != addedBefore || changed != changedBefore {
			t.Errorf("%s: %d added and %d changed, before %d and %d", name, added, changed, addedBefore, changedBefore)
		}
		if !sameJSON(t, before, now) {
			t.Errorf("%s:\n now    %s\n before %s", name, now, before)
		}
	}
}

// TestPerf_Tables_SavedAndItsForget: a table stays saved, with its overlay
// applied, for the data folder it was read from, and so do the gameset
// lists and the error of a missing table. None of that changes with the
// server running; whoever rewrites the data under a process (the tests)
// releases it with Forget, and another data folder is read again. Several
// reads at once of the same table read it only once.
func TestPerf_Tables_SavedAndItsForget(t *testing.T) {
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Forget)
	folder := func(row, list string) string {
		t.Helper()
		dir := t.TempDir()
		tables := filepath.Join(dir, "EN", "ShareCfg")
		if err := os.MkdirAll(tables, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{
			"thing.json":    `{"1":{"id":1,"value":` + row + `}}`,
			"gameset.json": `{"list":{"key_value":0,"description":` + list + `}}`,
		} {
			if err := os.WriteFile(filepath.Join(tables, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	type row struct {
		Value uint32 `json:"value"`
	}
	read := func() (uint32, int, []uint32) {
		t.Helper()
		rows, err := Table[row]("thing")
		if err != nil {
			t.Fatal(err)
		}
		var list []uint32
		if err := GamesetDescription("list", &list); err != nil {
			t.Fatal(err)
		}
		return rows[1].Value, len(rows), list
	}
	dir := folder("1", "[1]")
	t.Setenv("BELFAST_DATA", dir)
	Forget()
	if value, rows, list := read(); value != 1 || rows != 1 || !slices.Equal(list, []uint32{1}) {
		t.Fatalf("first read: value %d, %d rows, list %v", value, rows, list)
	}
	if _, err := Table[row]("missing"); err == nil {
		t.Fatal("a table that is not there was read")
	}

	// the table and gameset are rewritten, an overlay appears and the missing table
	write := func(path, body string) {
		t.Helper()
		path = filepath.Join(dir, "EN", filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ShareCfg/thing.json", `{"1":{"id":1,"value":2}}`)
	write("ShareCfg/gameset.json", `{"list":{"key_value":0,"description":[2,2]}}`)
	write("server/overlay/thing.json", `{"7":{"id":7,"value":7}}`)
	write("ShareCfg/missing.json", `{"1":{"id":1,"value":1}}`)
	if value, rows, list := read(); value != 1 || rows != 1 || !slices.Equal(list, []uint32{1}) {
		t.Errorf("files rewritten without Forget: value %d, %d rows, list %v; what was saved had to stay", value, rows, list)
	}
	if _, err := Table[row]("missing"); err == nil {
		t.Error("the missing table appeared without Forget")
	}
	Forget()
	if value, rows, list := read(); value != 2 || rows != 2 || !slices.Equal(list, []uint32{2, 2}) {
		t.Errorf("after Forget: value %d, %d rows, list %v; expected 2, 2 rows (one from the overlay) and [2 2]", value, rows, list)
	}
	if _, err := Table[row]("missing"); err != nil {
		t.Errorf("the missing table, after Forget: %v", err)
	}

	// another data folder is read from it, and on coming back nothing of the other is left
	t.Setenv("BELFAST_DATA", folder("3", "[3]"))
	if value, rows, list := read(); value != 3 || rows != 1 || !slices.Equal(list, []uint32{3}) {
		t.Errorf("another data folder: value %d, %d rows, list %v", value, rows, list)
	}
	t.Setenv("BELFAST_DATA", dir)
	if value, rows, _ := read(); value != 2 || rows != 2 {
		t.Errorf("back in the first folder: value %d, %d rows", value, rows)
	}

	// many reads at once of an unread table: they all give the same
	Forget()
	var group sync.WaitGroup
	values := make([]uint32, 32)
	for i := range values {
		group.Add(1)
		go func() {
			defer group.Done()
			if rows, err := Table[row]("thing"); err == nil {
				values[i] = rows[1].Value
			}
		}()
	}
	group.Wait()
	for i, value := range values {
		if value != 2 {
			t.Fatalf("read %d at once: %d, expected 2", i, value)
		}
	}
}

// TestPerf_Tables_LargeDrop: at the end of the load (Trim) the tables of a
// megabyte or more are no longer kept, because the load already decoded
// them into what the server uses; the small ones stay. A large one read again
// afterwards is one the server asks for while running, and it stays.
func TestPerf_Tables_LargeDrop(t *testing.T) {
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Forget)
	dir := t.TempDir()
	tables := filepath.Join(dir, "EN", "ShareCfg")
	if err := os.MkdirAll(tables, 0o755); err != nil {
		t.Fatal(err)
	}
	placeholder := strings.Repeat("x", keptLarge)
	write := func(value string) {
		t.Helper()
		for name, body := range map[string]string{
			"small.json":  `{"1":{"id":1,"value":` + value + `}}`,
			"large.json": `{"1":{"id":1,"value":` + value + `,"padding":"` + placeholder + `"}}`,
		} {
			if err := os.WriteFile(filepath.Join(tables, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	type row struct {
		Value uint32 `json:"value"`
	}
	read := func(name string) uint32 {
		t.Helper()
		rows, err := Table[row](name)
		if err != nil {
			t.Fatal(err)
		}
		return rows[1].Value
	}
	t.Setenv("BELFAST_DATA", dir)
	Forget()
	write("1")
	if small, large := read("small"), read("large"); small != 1 || large != 1 {
		t.Fatalf("first read: %d and %d", small, large)
	}
	// during the load both are kept
	write("2")
	if small, large := read("small"), read("large"); small != 1 || large != 1 {
		t.Fatalf("before Trim: %d and %d, both had to stay kept", small, large)
	}
	Trim()
	if small := read("small"); small != 1 {
		t.Errorf("the small one after Trim: %d, it had to stay kept", small)
	}
	if large := read("large"); large != 2 {
		t.Errorf("the large one after Trim: %d, it had to be read again from the file", large)
	}
	// read after the load, the large one stays
	write("3")
	if large := read("large"); large != 2 {
		t.Errorf("the large one read after Trim: %d, it had to stay kept", large)
	}
}

// TestPerf_Tables_RowChangedNoTouchesOthers: a rule that changes one field of
// a row leaves the other fields as they were, byte by byte. If rewriting the
// row escaped the <, > and & of its texts (what json.Marshal does), whoever
// compares the table with and without its rules would take each of those
// fields for a change: the game's tables would get extra fields.
func TestPerf_Tables_RowChangedNoTouchesOthers(t *testing.T) {
	const text = `"<color=#ff5e39>Ultra Rare</color>: 1.2% & more"`
	const nested = `{"tip":["<a>","b&c"],"n":[1,2.50,3]}`
	table := []byte(`{"1":{"id":1,"name":` + text + `,"data":` + nested + `,"value":1},"2":{"id":2,"name":` + text + `}}`)
	rules := []Rule{{IDs: []uint32{1}, Set: map[string]json.RawMessage{"value": json.RawMessage(` 2 `)}}}
	sortie, _, changed, err := applyRules("test", table, rules)
	if err != nil || changed != 1 {
		t.Fatalf("%d rows changed, %v", changed, err)
	}
	var rows map[string]map[string]json.RawMessage
	if err := json.Unmarshal(sortie, &rows); err != nil {
		t.Fatal(err)
	}
	if got := string(rows["1"]["value"]); got != "2" {
		t.Errorf("the changed field: %q", got)
	}
	for row, fields := range map[string]map[string]string{"1": {"name": text, "data": nested, "id": "1"}, "2": {"name": text, "id": "2"}} {
		for field, expected := range fields {
			if got := string(rows[row][field]); got != expected {
				t.Errorf("row %s, field %s: %s, it had to stay %s", row, field, got, expected)
			}
		}
	}
}
