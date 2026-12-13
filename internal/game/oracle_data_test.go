package game

// The engine's data against the client's tables: each table the engine has
// (ShareCfg and sharecfgdata, plus server's overlay, without the layer's
// rules) is equal to the pinned client's, row by row. It is the same
// comparison as the data auditor, in Go, so it runs with the other tests.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// tablesOfEngineWithoutLayer reads the engine's tables as they are in data\:
// ShareCfg's and, on top, sharecfgdata's, with the overlay's rows.
func tablesOfEngineWithoutLayer(t *testing.T) map[string]map[string]any {
	t.Helper()
	base := filepath.Join(dataTest, region.Current())
	sortie := map[string]map[string]any{}
	for _, folder := range []string{"ShareCfg", "sharecfgdata"} {
		files, err := filepath.Glob(filepath.Join(base, folder, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			name := strings.TrimSuffix(filepath.Base(file), ".json")
			var theRows any
			if err := readJSON(file, &theRows); err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			if m, ok := theRows.(map[string]any); ok {
				var overlay any
				if err := readJSON(filepath.Join(base, "server", "overlay", name+".json"), &overlay); err == nil {
					o, _ := overlay.(map[string]any)
					if rows, ok := o["rows"].(map[string]any); ok {
						o = rows
					}
					for k, v := range o {
						if !strings.HasPrefix(k, "_") {
							m[k] = v
						}
					}
				}
			}
			table, _ := normalizeTest(theRows).(map[string]any)
			sortie[name] = table
		}
	}
	return sortie
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// valuesEqual compares two normalized values; numbers with the same
// tolerance as the data auditor (1e-9 relative).
func valuesEqual(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !valuesEqual(v, w) {
				return false
			}
		}
		return true
	case float64:
		y, ok := b.(float64)
		return ok && (x == y || math.Abs(x-y) <= 1e-9*math.Max(math.Abs(x), math.Abs(y)))
	}
	return a == b
}

// TestOracle_Data_EqualOnClient: no engine table has rows more, fewer or
// different from the client's.
func TestOracle_Data_EqualOnClient(t *testing.T) {
	dir := tablesClient()
	var names []string
	for _, sub := range []string{"arm64", "datos"} {
		files, _ := filepath.Glob(filepath.Join(dir, sub, "*.json"))
		for _, a := range files {
			if n := strings.TrimSuffix(filepath.Base(a), ".json"); !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	if len(names) == 0 {
		t.Skipf("no client tables in %s", dir)
	}
	engine := tablesOfEngineWithoutLayer(t)
	compared := 0
	var failures []string
	slices.Sort(names)
	for _, name := range names {
		rows, ok := engine[name]
		if !ok {
			continue // the engine does not load it
		}
		compared++
		client := tableClient(t, name)
		var missing, extra, different []string
		for k, v := range client {
			w, ok := rows[k]
			switch {
			case !ok:
				missing = append(missing, k)
			case !valuesEqual(w, v):
				different = append(different, k)
			}
		}
		for k := range rows {
			if _, ok := client[k]; !ok {
				extra = append(extra, k)
			}
		}
		if len(missing)+len(extra)+len(different) > 0 {
			slices.Sort(missing)
			slices.Sort(extra)
			slices.Sort(different)
			failures = append(failures, fmt.Sprintf("%s: missing %d %v, extra %d %v, different %d %v", name,
				len(missing), missing[:min(5, len(missing))], len(extra), extra[:min(5, len(extra))], len(different), different[:min(5, len(different))]))
		}
	}
	if compared < 300 {
		t.Errorf("only %d tables on both sides (the last comparison gave 360)", compared)
	}
	if len(failures) > 0 {
		t.Errorf("%d of %d tables differ:\n%s", len(failures), compared, firstOnes(failures, 20))
	}
	t.Logf("%d tables compared", compared)
}
