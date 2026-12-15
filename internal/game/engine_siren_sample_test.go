package game

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Siren_MapSample generates every map of Operation Siren with many
// seeds, as a commander would get them (another commander, another month, the
// story further on), deploys each as the game asks for it (the automatic
// events, one per request) and looks for a badly made map: something a fleet
// has to reach that it can't, something under an island's drawing, a
// deployment that never ends, two enemies on one cell, an enemy on a port, a
// map with nowhere to come in, a story map where nothing of the story can be
// reached, and anything that panics.
//
// It is a long run, so it only runs when asked: BELFAST_SIREN_SAMPLE is how
// many seeds per zone (from BELFAST_SIREN_FROM on), BELFAST_SIREN_SHARD ("i/n") the part of the zones this
// process takes, and BELFAST_SIREN_REPORT a file for what it found, as JSON.
func TestEngine_Siren_MapSample(t *testing.T) {
	samples, _ := strconv.Atoi(os.Getenv("BELFAST_SIREN_SAMPLE"))
	if samples <= 0 {
		t.Skip("BELFAST_SIREN_SAMPLE is not set")
	}
	from, _ := strconv.Atoi(os.Getenv("BELFAST_SIREN_FROM")) // where the seeds start: another batch, other seeds
	shard, shards := 0, 1
	if part := os.Getenv("BELFAST_SIREN_SHARD"); part != "" {
		fmt.Sscanf(part, "%d/%d", &shard, &shards)
	}
	type example struct {
		Zone      uint32 `json:"zone"`
		Kind      string `json:"kind"`
		Template  uint32 `json:"template"`
		Commander uint32 `json:"commander"`
		Month     uint32 `json:"activations"`
		Progress  uint32 `json:"progress"`
		What      string `json:"what"`
	}
	type finding struct {
		Count    int            `json:"count"`
		Zones    []uint32       `json:"zones"`
		Kinds    map[string]int `json:"kinds"`
		Examples []example      `json:"examples"`
	}
	found := map[string]*finding{}
	note := func(problem string, e example) {
		f := found[problem]
		if f == nil {
			f = &finding{Kinds: map[string]int{}}
			found[problem] = f
		}
		f.Count++
		f.Kinds[e.Kind]++
		if !slices.Contains(f.Zones, e.Zone) {
			f.Zones = append(f.Zones, e.Zone)
		}
		// a few of each zone, of each kind
		same := 0
		for _, o := range f.Examples {
			if o.Kind == e.Kind {
				same++
			}
		}
		if same < 12 && !slices.ContainsFunc(f.Examples, func(o example) bool { return o.Zone == e.Zone && o.What == e.What }) {
			f.Examples = append(f.Examples, e)
		}
	}
	kinds := map[worldZone]string{worldZoneExplorable: "explorable", worldZoneSafe: "safe", worldZoneStronghold: "stronghold",
		worldZoneAbyssal: "abyssal", worldZoneObscured: "obscured"}
	progresses := []uint32{0, 20, 50, 100, 150, 200, 9999}
	built, byKind := 0, map[string]int{}
	ids := slices.Sorted(maps.Keys(worldRandomMaps))
	for index, rid := range ids {
		if index%shards != shard {
			continue
		}
		kind := kinds[worldZones[rid]]
		if kind == "" {
			kind = "other"
			if worldEventFamily(rid) != nil {
				kind = "story"
			}
		}
		for k := from; k < from+samples; k++ {
			commander, month := uint32(1+k/12), uint32(1+k%12)
			progress := progresses[k%len(progresses)]
			seed := worldSeed(commander, month, rid)
			e := example{Zone: rid, Kind: kind, Commander: commander, Month: month, Progress: progress}
			func() {
				defer func() {
					if r := recover(); r != nil {
						e.What = fmt.Sprint(r)
						note("panic", e)
					}
				}()
				tid := drawWorldTemplate(rid, progress, seed)
				template := worldTemplates[tid]
				if template == nil {
					return
				}
				e.Template = tid
				m := generateWorldMap(rid, tid, seed)
				placeRecordSpawners(m, worldRand(seed^0x7f4a7c15))
				// what the server does on loading a stored map
				m.dropGuardedExits()
				dropCoveredSigns(m)
				repairWeatherSources(m)
				m.calmWinds()
				repairArrivalEvents(m, progress, nil, worldRand(seed))
				op := &worldOp{state: &worldState{}, m: m, reply: &protobuf.SC_33104{}, rng: worldRand(seed)}
				steps := 0
				for ; steps < 5000; steps++ {
					i := slices.IndexFunc(m.Attachments, func(a *worldAttachment) bool {
						return a.Type == worldAttachEvent && len(a.Effects) > 0 && worldEffects[a.Effects[0]].AutoActivate > 0
					})
					if i < 0 {
						break
					}
					next := m.Attachments[i]
					if err := op.event([2]uint32{next.Row, next.Column}, 0); err != nil {
						next.Effects = nil
					}
				}
				if steps == 5000 {
					e.What = "5000 automatic steps"
					note("endless deployment", e)
				}
				op.unfoldRepair()
				built++
				byKind[kind]++
				// where the fleets come in: the server's own rule for the story,
				// the Strongholds, the facilities and the Abyssal Zones, else the
				// map's start cells
				starts := storyLanding(m, nil, 1)
				if len(starts) == 0 {
					starts = worldStartCells(m, 1)
				}
				if len(starts) == 0 {
					note("nowhere to come in", e)
					return
				}
				if !m.stayPoint(starts[0], nil, nil) {
					e.What = fmt.Sprint(starts[0])
					note("the entry can't be stood on", e)
				}
				arrives := m.getsTo(starts[0])
				islands, enemies := map[[2]uint32]bool{}, map[[2]uint32]int{}
				for _, a := range m.Attachments {
					if a.Type == worldAttachArtifact {
						islands[[2]uint32{a.Row, a.Column}] = true
					}
				}
				for _, a := range m.Attachments {
					c := [2]uint32{a.Row, a.Column}
					// a sign only shows something (a Stronghold's node counter, the
					// low supplies), wherever its table puts it: nothing goes to it
					if a.Type == worldAttachArtifact || !a.alive() || a.Type == worldAttachEvent && slices.Equal(worldEvents[a.ID].Effect, []uint32{410121}) {
						continue
					}
					where := fmt.Sprintf("%d (type %d) at (%d,%d)", a.ID, a.Type, c[0], c[1])
					if !template.hasCell(c[0], c[1]) {
						e.What = where
						note("off the map", e)
						continue
					}
					if a.Type == worldAttachEnemy || a.Type == worldAttachBoss || a.Type == worldAttachEnemyAI {
						if enemies[c]++; enemies[c] == 2 {
							e.What = where
							note("two enemies on one cell", e)
						}
						if template.isPortCell(c[0], c[1]) {
							e.What = where
							note("an enemy on a port", e)
						}
					}
					if a.Type == worldAttachEvent && !a.allows(worldObstacleArrive) {
						continue
					}
					if !template.isWalkable(c[0], c[1]) {
						e.What = where
						note("on land", e)
					}
					// what is walled off on purpose until something opens it: the
					// story's doors, the Strongholds' gates, the Obscured and
					// Abyssal Zones' devices; only the open sea has nothing like it
					if !arrives[c] && (kind == "explorable" || kind == "safe") {
						e.What = where
						note("enclosed", e)
					}
					if islands[c] {
						e.What = where
						note("under an island", e)
					}
				}
				// a story map whose entry cells come from recordings of the official
				// game is entered there; its aims depend on the progress it is
				// played at, which a sample can't stand for
				if kind == "story" && len(worldStoryEntries[rid]) == 0 {
					aims := storyAims(m, template)
					landing := storyLanding(m, nil, 2)
					if len(aims) > 0 && len(landing) == 0 {
						note("a story map where nothing of the story is reached", e)
					} else if len(landing) > 0 {
						seen := m.getsTo(landing[0])
						if !slices.ContainsFunc(aims, func(aim [2]uint32) bool { return seen[aim] }) {
							e.What = fmt.Sprint(landing[0])
							note("a story map where nothing of the story is reached", e)
						}
					}
				}
			}()
		}
	}
	var lines []string
	for _, problem := range slices.Sorted(maps.Keys(found)) {
		f := found[problem]
		lines = append(lines, fmt.Sprintf("%s: %d in %d zones", problem, f.Count, len(f.Zones)))
	}
	t.Logf("shard %d/%d: %d maps %v; %s", shard, shards, built, byKind, strings.Join(lines, "; "))
	if path := os.Getenv("BELFAST_SIREN_REPORT"); path != "" {
		out, _ := json.MarshalIndent(map[string]any{"shard": shard, "shards": shards, "samples": samples, "maps": built, "kinds": byKind, "found": found}, "", " ")
		if err := os.WriteFile(path, out, 0o644); err != nil {
			t.Error(err)
		}
	}
}
