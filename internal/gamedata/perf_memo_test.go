package gamedata

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// gamesetIn writes a single-key gameset in a new data folder and returns it.
func gamesetIn(t *testing.T, value string) string {
	t.Helper()
	dir := t.TempDir()
	table := filepath.Join(dir, "EN", "ShareCfg")
	if err := os.MkdirAll(table, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(table, "gameset.json"), []byte(`{"test":{"key_value":`+value+`}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestPerf_Gameset_SavedAndItsForget: the gameset stays saved for the data
// folder it was read from. The tables do not change with the server running
// (changing data, rules or rotation needs a restart), so a rewritten file is
// not seen until someone asks for it with Forget, which is what the tests
// that rewrite data do; another data folder is always read again.
func TestPerf_Gameset_SavedAndItsForget(t *testing.T) {
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Forget)
	read := func() uint32 {
		t.Helper()
		values, err := Gameset()
		if err != nil {
			t.Fatal(err)
		}
		return values["test"]
	}
	dir := gamesetIn(t, "1")
	t.Setenv("BELFAST_DATA", dir)
	Forget()
	if got := read(); got != 1 {
		t.Fatalf("first read: %d, expected 1", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "EN", "ShareCfg", "gameset.json"), []byte(`{"test":{"key_value":2}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != 1 {
		t.Errorf("file rewritten without Forget: %d, what was saved had to stay at 1", got)
	}
	Forget()
	if got := read(); got != 2 {
		t.Errorf("after Forget: %d, expected the new value, 2", got)
	}
	// another data folder: it is read from it, without Forget
	t.Setenv("BELFAST_DATA", gamesetIn(t, "3"))
	if got := read(); got != 3 {
		t.Errorf("another data folder: %d, expected 3", got)
	}
	// and on coming back to the first nothing of the other is left
	t.Setenv("BELFAST_DATA", dir)
	if got := read(); got != 2 {
		t.Errorf("back in the first folder: %d, expected 2", got)
	}
}
