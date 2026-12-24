//go:build !core

package game

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// stagePoints are what the boss of each stage pays in its event's points.
type stagePoints map[string]uint32

// campaignPoints are the ones of the twelve stages most events have, and campaignPointsSP
// with their SP stage's.
var (
	campaignPoints   = stagePoints{"A1": 30, "A2": 40, "A3": 50, "B1": 60, "B2": 70, "B3": 80, "C1": 90, "C2": 100, "C3": 110, "D1": 120, "D2": 150, "D3": 180}
	campaignPointsSP = stagePoints{"A1": 30, "A2": 40, "A3": 50, "B1": 60, "B2": 70, "B3": 80, "C1": 90, "C2": 100, "C3": 110, "D1": 120, "D2": 150, "D3": 180, "SP": 800}
)

// releaseRunMaps are the events with maps of 2018 to 2021 that a rotation opens with the
// rows of their release: their maps activities, and what each boss pays, nothing in the
// events that had no points.
var releaseRunMaps = map[string][]struct {
	event      string
	activities []uint32
	points     stagePoints
}{
	"r01": {
		{"Strive, Wish and Strategize", []uint32{30007}, nil},
		{"Visitors Dyed in Red", []uint32{30012}, stagePoints{"A1": 10, "A2": 20, "A3": 30, "B1": 40, "B2": 60, "B3": 80, "C1": 50, "C2": 60, "C3": 80, "D1": 120, "D2": 150, "D3": 180}},
		{"Fallen Wings", []uint32{30020, 30021}, campaignPoints},
		{"Visitors from Another Dimension", []uint32{30037}, nil},
		{"Crimson Echoes", []uint32{30050, 30051}, campaignPoints},
		{"The Pursuit of Graf Spee", []uint32{30060}, nil},
		{"The Solomon Ranger", []uint32{30072}, stagePoints{"SP1": 30, "SP2": 70, "SP3": 150}},
		{"Winter's Crown", []uint32{30081, 30082}, stagePoints{"A1": 10, "A2": 15, "A3": 20, "B1": 30, "B2": 40, "B3": 50, "C1": 50, "C2": 60, "C3": 80, "D1": 120, "D2": 150, "D3": 180}},
		{"Prelude under the Moon", []uint32{30090}, nil},
		{"Operation Divergent Chessboard", []uint32{30040}, stagePoints{"A1": 30, "A2": 40, "A3": 50, "A4": 60, "B1": 70, "B2": 80, "B3": 90, "B4": 100, "C1": 110, "C2": 120, "C3": 130, "C4": 150, "D1": 180, "D2": 210, "D3": 250, "D4": 300}},
	},
	"r02": {
		{"Virtual Connection Synchronicity", []uint32{30118}, stagePoints{"SP1": 20, "SP2": 40, "SP3": 80, "SP4": 120, "Black": 600}},
		{"Scherzo of Iron and Blood", []uint32{30136, 30137}, stagePoints{"A1": 30, "A2": 40, "A3": 50, "B1": 60, "B2": 70, "B3": 80, "C1": 90, "C2": 100, "C3": 110, "D1": 120, "D2": 150, "D3": 180, "D0": 800}},
		{"Glorious Battle", []uint32{30152}, nil},
		{"Ashen Simulacrum", []uint32{30172, 30173}, stagePoints{"A1": 30, "A2": 40, "A3": 50, "B1": 60, "B2": 70, "B3": 80, "C1": 90, "C2": 100, "C3": 110, "D1": 120, "D2": 150, "D3": 180, "SP": 800, "AS1": 60, "AS2": 80, "BS1": 120, "BS2": 140, "CS1": 180, "CS2": 200, "DS1": 240, "DS2": 300}},
		{"Empyreal Tragicomedy", []uint32{30203, 30204}, stagePoints{"A1": 30, "A2": 40, "A3": 50, "B1": 60, "B2": 70, "B3": 80, "C1": 90, "C2": 100, "C3": 110, "D1": 120, "D2": 150, "D3": 180, "SP": 800, "AS1": 60, "AS2": 80, "CS1": 180, "CS2": 200}},
		{"The Enigma and the Shark", []uint32{30246}, nil},
		{"Looking Glass of Fact and Fiction", []uint32{30284}, stagePoints{"T1": 30, "T2": 40, "T3": 60, "T4": 90, "T5": 110, "T6": 150, "HOLO-SP": 800}},
		{"Ink-Stained Steel Sakura", []uint32{30109, 30110}, stagePoints{"A1": 30, "A2": 40, "A3": 50, "A4": 60, "C1": 90, "C2": 100, "C3": 110, "C4": 120, "B1": 70, "B2": 80, "D1": 150, "D2": 180}},
		{"Iris of Light and Dark", []uint32{30156, 30157}, campaignPoints},
	},
	"r03": {
		{"Swirling Cherry Blossoms", []uint32{30292, 30293}, campaignPointsSP},
		{"Crescendo of Polaris", []uint32{30323}, stagePoints{"SP1": 30, "SP2": 50, "SP3": 80, "SP4": 110, "SP5": 150, "SP": 800}},
		{"Northern Overture", []uint32{30340, 30341}, campaignPointsSP},
		{"Microlayer Medley", []uint32{30370, 30371}, campaignPointsSP},
		{"The Way Home in the Night", []uint32{30395}, nil},
		{"Skybound Oratorio", []uint32{30427, 30428}, campaignPointsSP},
		{"Aurora Noctis", []uint32{30459, 30460}, campaignPointsSP},
		{"Counterattack Within the Fjord", []uint32{30733}, stagePoints{"SP1": 30, "SP2": 70, "SP3": 150}},
		{"Universe in Unison", []uint32{30744}, stagePoints{"SP1": 30, "SP2": 50, "SP3": 80, "SP4": 110, "SP5": 150, "μSP": 800}},
		{"Sundered Blue", []uint32{30757}, stagePoints{"SP1": 40, "SP2": 100, "SP3": 220}},
		{"Dreamwaker's Butterfly", []uint32{30714, 30715}, stagePoints{"T1": 30, "T2": 40, "T3": 50, "HT1": 90, "HT2": 100, "HT3": 110, "TS1": 60, "HTS1": 180, "T4": 60, "T5": 70, "T6": 80, "HT4": 120, "HT5": 150, "HT6": 180, "SP": 800}},
	},
	"r04": {
		{"Vacation Lane", []uint32{30768}, stagePoints{"SP1": 30, "SP2": 80, "SP3": 120, "SP4": 180, "VSP": 800}},
		{"Inverted Orthant", []uint32{824, 825}, campaignPointsSP},
		{"Khorovod of Dawn's Rime", []uint32{904, 905}, campaignPointsSP},
	},
	"r05": {
		{"Daedalian Hymn", []uint32{929, 930}, campaignPointsSP},
	},
}

// TestLocal_ReleaseRuns_Stages: the stages of those events, which the client deleted,
// are whole again: each has its map, its enemies and a boss, belongs to the activity
// that opens it and pays the points of its event.
func TestLocal_ReleaseRuns_Stages(t *testing.T) {
	for rotation, runs := range releaseRunMaps {
		t.Run(rotation, func(t *testing.T) {
			if !withRotationActive(t, rotation) {
				return
			}
			now := time.Now()
			for _, run := range runs {
				seen := map[string]bool{}
				for _, id := range run.activities {
					config, open := openActivity(id, now)
					if !open || config.Type != activityTypeEventMaps {
						t.Errorf("%s: the maps of %d are closed", run.event, id)
						continue
					}
					for _, chapter := range checkIDs(config.ConfigData) {
						template := chapterTemplates[chapter]
						if chapter == 1040007 || chapter == 1040008 {
							continue // two of Visitors Dyed in Red that no client had
						}
						if template == nil {
							t.Errorf("%s: %d has no stage %d", run.event, id, chapter)
							continue
						}
						name := strings.ReplaceAll(chapterLabels()[chapter].name, ".", "")
						seen[name] = true
						if chapterActIDs()[chapter] != id {
							t.Errorf("%s: stage %d of %d is of %d", run.event, chapter, id, chapterActIDs()[chapter])
						}
						toACell := slices.ContainsFunc(template.winConditions, func(win chapterWinCondition) bool { return win.kind == 6 }) // TS2 and HTS2: a labyrinth to cross
						if len(template.bosses) == 0 && !toACell {
							t.Errorf("%s: stage %s has no boss", run.event, name)
						}
						for _, boss := range template.bosses {
							var pays uint32
							for _, entry := range eventPTTables()[boss] {
								if _, open := openActivity(entry[0], now); open && entry[0] != 30804 { // the Manjuu Pizzeria's ingredients, on top of Inverted Orthant's points
									pays += entry[2]
								}
							}
							if pays != run.points[name] {
								t.Errorf("%s: the boss of %s pays %d points, want %d", run.event, name, pays, run.points[name])
							}
						}
					}
				}
				for name := range run.points {
					if !seen[name] {
						t.Errorf("%s has no stage %s, only %v", run.event, name, seen)
					}
				}
			}
		})
	}
}

// TestLocal_ReleaseRuns_PointsPage: the points page of 2018 and 2019 (XiaobeiFaPage) is a
// list of missions, each of a number of points. It reads the total from the ranking
// activity, shows the first mission that isn't claimed, and claims it; at the next login
// it has to find the claimed ones too.
func TestLocal_ReleaseRuns_PointsPage(t *testing.T) {
	if !withRotationActive(t, "r01") {
		return
	}
	game := newGame(t)
	for page, points := range map[uint32]uint32{30055: 118, 30074: 117} {
		c := newTestCommander(t, game.DB, time.Now())
		config, open := openActivity(page, time.Now())
		if !open {
			t.Fatalf("%d is closed", page)
		}
		missions := checkIDs(config.ConfigData)
		first, second := missions[0], missions[1]
		if r := claimTask(t, game, c.ID, page, first); r == 0 {
			t.Errorf("%d: claimed with no points", page)
		}
		need := taskConfigs[second].TargetNum
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(1), Id: proto.Uint32(points), Number: proto.Uint32(need)}})
		})
		for _, task := range []uint32{first, second} {
			if r := claimTask(t, game, c.ID, page, task); r != 0 {
				t.Errorf("%d: claim of %d: result %d", page, task, r)
			}
			if r := claimTask(t, game, c.ID, page, task); r == 0 {
				t.Errorf("%d: %d claimed twice", page, task)
			}
		}
		if r := claimTask(t, game, c.ID, page, missions[2]); r == 0 {
			t.Errorf("%d: %d claimed without its points", page, missions[2])
		}
		listed, err := game.activityTasksList(context.Background(), game.DB.Queries, c.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range listed.GetInfo() {
			if info.GetActId() == page && (!slices.Contains(info.GetFinishIds(), first) || !slices.Contains(info.GetFinishIds(), second) || len(info.GetTasks()) != len(missions)-2) {
				t.Errorf("%d at the next login: claimed %v, %d to go", page, info.GetFinishIds(), len(info.GetTasks()))
			}
		}
	}
}

// TestLocal_ReleaseRuns_OutfitPages: the outfit pages that have a permanent run today give
// their own missions, one or two a day, and the outfit with them: none of them is a
// mission of the permanent run, which stays in the gallery.
func TestLocal_ReleaseRuns_OutfitPages(t *testing.T) {
	pages := map[string]map[uint32]uint32{
		"r01": {30002: 6000, 30004: 6001, 30005: 6003, 30026: 6015, 30038: 6016, 30039: 6009},
		"r02": {30139: 6012, 30185: 6002},
	}
	for rotation, pages := range pages {
		t.Run(rotation, func(t *testing.T) {
			if !withRotationActive(t, rotation) {
				return
			}
			for page, permanent := range pages {
				config, open := openActivity(page, time.Now())
				if !open {
					t.Errorf("%d is closed", page)
					continue
				}
				days, theirs := taskListDays(config), taskListDays(activityConfigs[permanent])
				if len(days) != len(theirs) {
					t.Errorf("%d: %d days, and %d in %d", page, len(days), len(theirs), permanent)
				}
				outfit := func(days [][]uint32) (out []uint32) {
					for _, day := range days {
						for _, task := range day {
							for _, award := range taskConfigs[task].awards {
								if award[0] == 7 {
									out = append(out, award[1])
								}
							}
						}
					}
					return out
				}
				if got, want := outfit(days), outfit(theirs); len(got) != 1 || !slices.Equal(got, want) {
					t.Errorf("%d gives the outfits %v, and %d %v", page, got, permanent, want)
				}
				for i, day := range days {
					if i < len(theirs) && slices.ContainsFunc(day, func(task uint32) bool { return slices.Contains(slices.Concat(theirs...), task) }) {
						t.Errorf("%d shares missions with %d", page, permanent)
					}
				}
			}
		})
	}
}

// TestLocal_ReleaseRuns_Jigsaw: the missions of Monthly Manga Javelin give the nine pages
// of the comic, and the comic whole, the outfit, once.
func TestLocal_ReleaseRuns_Jigsaw(t *testing.T) {
	if !withRotationActive(t, "r02") {
		return
	}
	const page, comic, outfit = 30165, 30166, 201214
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	complete := func() *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(comic), Cmd: proto.Uint32(puzzleComplete)})
	}
	pieces := checkIDs(activityConfigs[comic].ConfigData)
	given := map[uint32]bool{}
	for _, task := range checkIDs(activityConfigs[page].ConfigData) {
		for _, award := range taskConfigs[task].awards {
			if award[0] == dropTypeVItem {
				given[award[1]] = true
				inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{award})) })
			}
		}
		if len(given) < len(pieces) && complete().GetResult() == 0 {
			t.Fatalf("the comic is whole with %d pages", len(given))
		}
	}
	if len(pieces) != 9 || len(given) != 9 {
		t.Fatalf("%d pages, and the missions give %d", len(pieces), len(given))
	}
	if got := dropsOf(complete().GetAwardList()); got[[2]uint32{dropTypeSkin, outfit}] != 1 {
		t.Errorf("the comic whole gives %v", got)
	}
	if complete().GetResult() == 0 {
		t.Error("the outfit twice")
	}
}

// TestLocal_ReleaseRuns_Shop: the shop of Crimson Echoes sells what it did in 2019, also
// under the three numbers another event's shop took later.
func TestLocal_ReleaseRuns_Shop(t *testing.T) {
	if !withRotationActive(t, "r01") {
		return
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	pay := func(kind, id, n uint32) {
		t.Helper()
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{kind, id, n}})) })
	}
	const oil, points = 2, 118
	pay(1, points, 450)
	before := resources(t, game, c.ID)[oil]
	if r := buyShopGoods(t, game, c.ID, 30056, 680, 1).GetResult(); r != 0 {
		t.Fatalf("buying the oil: result %d", r)
	}
	now := resources(t, game, c.ID)
	if now[oil] != before+1000 || now[points] != 0 {
		t.Errorf("450 points bought %d oil, %d points left", now[oil]-before, now[points])
	}
}

// TestLocal_ReleaseRuns_RaidBosses: the raid bosses of 2019 and 2020 (Suruga, Dido, Essex)
// can be fought in their rotation, each at its three difficulties and the EX, and a win
// lowers its bar.
func TestLocal_ReleaseRuns_RaidBosses(t *testing.T) {
	for rotation, bosses := range map[string][]uint32{"r02": {30222}, "r03": {30311, 30437}} {
		t.Run(rotation, func(t *testing.T) {
			if !withRotationActive(t, rotation) {
				return
			}
			for _, id := range bosses {
				config, open := openActivity(id, time.Now())
				if !open {
					t.Errorf("%d is closed", id)
					continue
				}
				boss, ok := actBossConfigs()[config.ConfigID]
				if !ok {
					t.Errorf("%d: no boss %d", id, config.ConfigID)
					continue
				}
				if len(boss.NormalStages) != 3 || boss.ExExpedition == 0 {
					t.Errorf("%d: stages %v and %d", id, boss.NormalStages, boss.ExExpedition)
				}
				for i, stage := range append(slices.Clone(boss.NormalStages), boss.ExExpedition) {
					if got := activityBossDropRows()[stage].Contribution; got < []uint32{30, 70, 120, 300}[i] {
						t.Errorf("%d: stage %d gives %d points", id, stage, got)
					}
				}
			}
		})
	}
}

// TestLocal_ReleaseRuns_Pages: `events check` sees the page each of those activities has
// now, of the ones the client keeps no page for.
func TestLocal_ReleaseRuns_Pages(t *testing.T) {
	var out strings.Builder
	if err := RotationCheck("r01", &out); err != nil {
		t.Fatal(err)
	}
	for id, tab := range map[string]string{"30050": "HongranPreviewPage", "30055": "XiaobeiFaPage", "30103": "SaratogaSkinPage", "30081": "LindongMainPage"} {
		found := false
		for line := range strings.Lines(out.String()) {
			fields := strings.Fields(line)
			if len(fields) > 0 && fields[0] == id {
				found = true
				if !strings.Contains(line, "tab "+tab) {
					t.Errorf("%s", strings.TrimSpace(line))
				}
			}
		}
		if !found {
			t.Errorf("no line of %s", id)
		}
	}
}
