//go:build !core

package game

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLocal_EventsCheck_BarraYAgregados: events check counts the bundles the
// local CDN adds (local_cdn.json "added") as the client's, and sees
// the Events bar entries of the entradas-eventos mod by their image name
// (activitybanner/rot_<kind>_<activity>).
func TestLocal_EventsCheck_BarraYAgregados(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "local_cdn.json")
	if err := os.WriteFile(cfg, []byte(`{"enabled": true, "added": ["ui/ANTTFFScenarioPage", "activitybanner/rot_nucleo_50341", "activitybanner/rot_plaza_5309"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_LOCAL_CDN", cfg)
	added := checkAddedBundles()
	if !added["ui/anttffscenariopage"] {
		t.Fatalf("added %v: the rescued screen (lowercase) is missing", added)
	}
	if !checkBarEntry(added, "nucleo", 50340, 50341) || !checkBarEntry(added, "plaza", 5309) {
		t.Fatal("the bar entries are not seen")
	}
	if checkBarEntry(added, "plaza", 50341) || checkBarEntry(added, "mapas", 5309) {
		t.Fatal("an entry of another kind counts")
	}
	if err := os.WriteFile(cfg, []byte(`{"enabled": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(checkAddedBundles()) != 0 {
		t.Fatal("without added there's nothing added")
	}
}
