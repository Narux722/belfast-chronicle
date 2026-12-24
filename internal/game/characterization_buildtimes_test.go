//go:build !core

package game

// Added construction times (build_times.local.json, engine with values
// without a source). Now: the wikis in build_times.wiki.json (engine) and
// the median in build_times.local.json (layer, with "enabled").

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// timesOf reads a times JSON (id -> seconds, without "_comment").
func timesOf(t *testing.T, name string) map[uint32]uint32 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataTest, "EN", "server", name))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	out := map[uint32]uint32{}
	for k, v := range m {
		id, err := strconv.ParseUint(k, 10, 32)
		if err != nil {
			continue
		}
		var s uint32
		if json.Unmarshal(v, &s) == nil {
			out[uint32(id)] = s
		}
	}
	return out
}

// timesWiki reads build_times.wiki.json (id -> seconds).
func timesWiki(t *testing.T) map[uint32]uint32 {
	t.Helper()
	times, _ := timesWikiCorrects(t)
	return times
}

// timesWikiCorrects is timesWiki and the entries marked corrects (they
// replace the official file's time).
func timesWikiCorrects(t *testing.T) (map[uint32]uint32, map[uint32]bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataTest, "EN", "server", "build_times.wiki.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Times map[string]struct {
			Seconds  uint32 `json:"seconds"`
			Corrects bool   `json:"corrects"`
		} `json:"times"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	out, corrects := map[uint32]uint32{}, map[uint32]bool{}
	for k, v := range file.Times {
		if id, err := strconv.ParseUint(k, 10, 32); err == nil {
			out[uint32(id)] = v.Seconds
			if v.Corrects {
				corrects[uint32(id)] = true
			}
		}
	}
	return out, corrects
}

func TestCharacterization_BuildTimes_Local(t *testing.T) {
	official := timesOf(t, "build_times.json")
	wiki := timesWiki(t)
	local := timesOf(t, "build_times.local.json")
	if len(official) == 0 || len(local) == 0 || len(wiki) == 0 {
		t.Fatal("the times are missing")
	}
	// the wiki's ones the official file does not have (engine)
	ofWiki := 0
	for id := range wiki {
		if _, ok := official[id]; !ok {
			ofWiki++
		}
	}
	t.Run("real_config", func(t *testing.T) {
		// TestMain's load: the official ones plus the missing local ones
		_, corrects := timesWikiCorrects(t)
		for id, s := range official {
			if corrects[id] {
				s = wiki[id] // the wiki corrects a namesake's time
			}
			if buildTimes[id] != s {
				t.Errorf("%d: %d, the official file says %d", id, buildTimes[id], s)
			}
		}
		for id, s := range wiki {
			if _, ok := official[id]; !ok && buildTimes[id] != s {
				t.Errorf("%d: %d, the wiki says %d", id, buildTimes[id], s)
			}
		}
		added := 0
		for id, s := range local {
			if _, ok := official[id]; ok || s == 0 {
				continue
			}
			if _, ok := wiki[id]; ok {
				continue
			}
			added++
			if buildTimes[id] != s {
				t.Errorf("%d: %d, the local file says %d", id, buildTimes[id], s)
			}
		}
		if len(buildTimes) != len(official)+ofWiki+added {
			t.Errorf("%d times, expected %d + %d + %d", len(buildTimes), len(official), ofWiki, added)
		}
		t.Logf("%d official, %d from the wikis, %d added by build_times.local.json", len(official), ofWiki, added)
	})
	t.Run("without_local", func(t *testing.T) {
		if err := withConfig(t, "build_times.local.json", absent, loadBuildTimes); err != nil {
			t.Fatal(err)
		}
		if len(buildTimes) != len(official)+ofWiki {
			t.Fatalf("%d times, the official file and the wikis have %d", len(buildTimes), len(official)+ofWiki)
		}
	})
	t.Run("does_not_replace", func(t *testing.T) {
		var id, s uint32
		for _, id = range slices.Sorted(maps.Keys(official)) {
			if _, corrected := wiki[id]; !corrected { // the wikis' do replace the official one
				s = official[id]
				break
			}
		}
		contents := `{"_comment": "test", "enabled": true, "` + strconv.Itoa(int(id)) + `": ` + strconv.Itoa(int(s)+1) + `, "999999": 0, "999998": 60}`
		if err := withConfig(t, "build_times.local.json", text(contents), loadBuildTimes); err != nil {
			t.Fatal(err)
		}
		if buildTimes[id] != s {
			t.Errorf("%d: %d, the local file does not replace the official %d", id, buildTimes[id], s)
		}
		if _, ok := buildTimes[999999]; ok {
			t.Error("a 0 time is not added")
		}
		if buildTimes[999998] != 60 {
			t.Errorf("999998: %d, expected 60", buildTimes[999998])
		}
	})
	t.Run("broken", func(t *testing.T) {
		err := withConfig(t, "build_times.local.json", brokenJson, loadBuildTimes)
		if err == nil || !strings.Contains(err.Error(), "build times (local)") {
			t.Fatalf("error %v", err)
		}
		// the official and the wikis' stayed loaded
		if len(buildTimes) != len(official)+ofWiki {
			t.Fatalf("%d times, the official file and the wikis have %d", len(buildTimes), len(official)+ofWiki)
		}
	})
}

// TestEngine_Construction_Times: the banner ships with a time in the wikis
// (build_times.wiki.json) use it in the engine; the layer off does not add
// the median, and on only completes those without any source.
func TestEngine_Construction_Times(t *testing.T) {
	wiki := timesWiki(t)
	// 27 from the collection, 4 more with client 9.4.85 (Normandie, Georges
	// Leygues, Clemenceau META and Cassard, the EN wiki's ship table), and the 7
	// of the banners of 2018 and 2019 it no longer lists as built (their events),
	// with 12 more of the events of 2018 to 2020
	if len(wiki) != 50 {
		t.Fatalf("%d ships in build_times.wiki.json, expected 50", len(wiki))
	}
	if wiki[805041] != 22340 || buildTimes[805041] != 22340 {
		t.Errorf("Normandie: wiki %d, engine %d; the EN wiki says 06:12:20", wiki[805041], buildTimes[805041])
	}
	// Nagato (305051): 04:20:00 on the JP wiki (イベント31 and 71)
	if wiki[305051] != 15600 || buildTimes[305051] != 15600 {
		t.Errorf("Nagato: wiki %d, engine %d; the JP wiki says 15600", wiki[305051], buildTimes[305051])
	}
	if err := withConfig(t, "build_times.local.json", text(`{"enabled": false, "305061": 7200}`), loadBuildTimes); err != nil {
		t.Fatal(err)
	}
	if _, ok := buildTimes[305061]; ok {
		t.Error("Mutsu (no source) with the layer off: it has no time")
	}
	if err := withConfig(t, "build_times.local.json", text(`{"enabled": true, "305061": 7200, "305051": 1}`), loadBuildTimes); err != nil {
		t.Fatal(err)
	}
	if buildTimes[305061] != 7200 || buildTimes[305051] != 15600 {
		t.Errorf("layer on: Mutsu %d (7200), Nagato %d (the wiki, 15600)", buildTimes[305061], buildTimes[305051])
	}
}

// TestLocal_EventBanners_TheirOwnShips: the banners the client deleted draw the
// ships they were for. Without a construction time a ship is never drawn, and
// Visitors Dyed in Red and Divergent Chessboard were left with none of theirs.
func TestLocal_EventBanners_TheirOwnShips(t *testing.T) {
	drawn := map[uint32]bool{}
	for _, banners := range buildBanners {
		for _, banner := range banners {
			for _, ships := range banner.pool.featured {
				for _, ship := range ships {
					drawn[ship.template] = true
				}
			}
		}
	}
	for id, name := range map[uint32]string{
		307051: "Shoukaku", 307061: "Zuikaku", 301201: "Nowaki", 401461: "Z46", 401251: "Z25", 401351: "Z35", 403011: "Admiral Hipper",
	} {
		if buildTimes[id] == 0 || !drawn[id] {
			t.Errorf("%s (%d): %d seconds to build, featured in a banner: %v", name, id, buildTimes[id], drawn[id])
		}
	}
}
