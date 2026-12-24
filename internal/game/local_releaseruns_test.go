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

// releaseRunMaps are the maps activities of the events of 2018 to 2020 that a rotation
// opens with the rows of their release, by rotation, and what the boss of each stage
// pays in the event's points: nothing in the ones that had none.
var releaseRunMaps = map[string]map[uint32]map[string]uint32{
	"h01": {
		30007: nil,                                                            // Strive, Wish and Strategize
		30020: {"A1": 30, "A2": 40, "A3": 50, "C1": 90, "C2": 100, "C3": 110}, // Fallen Wings
		30021: {"B1": 60, "B2": 70, "B3": 80, "D1": 120, "D2": 150, "D3": 180},
		30050: {"A1": 30, "A2": 40, "A3": 50, "C1": 90, "C2": 100, "C3": 110}, // Crimson Echoes
		30051: {"B1": 60, "B2": 70, "B3": 80, "D1": 120, "D2": 150, "D3": 180},
		30060: nil,                                                          // The Pursuit of Graf Spee
		30072: {"SP1": 30, "SP2": 70, "SP3": 150},                           // The Solomon Ranger
		30081: {"A1": 10, "A2": 15, "A3": 20, "C1": 50, "C2": 60, "C3": 80}, // Winter's Crown
		30082: {"B1": 30, "B2": 40, "B3": 50, "D1": 120, "D2": 150, "D3": 180},
		30090: nil, // Prelude under the Moon
	},
	"h02": {30152: nil}, // Glorious Battle
}

// TestLocal_ReleaseRuns_Stages: the stages of those events, which the client deleted,
// are whole again: each has its map, its enemies and a boss, belongs to the activity
// that opens it and pays the points of its event.
func TestLocal_ReleaseRuns_Stages(t *testing.T) {
	for rotation, activities := range releaseRunMaps {
		t.Run(rotation, func(t *testing.T) {
			if !withRotationActive(t, rotation) {
				return
			}
			now := time.Now()
			for id, points := range activities {
				config, open := openActivity(id, now)
				if !open || config.Type != 12 {
					t.Errorf("the maps of %d are closed", id)
					continue
				}
				seen := map[string]bool{}
				for _, chapter := range checkIDs(config.ConfigData) {
					template := chapterTemplates[chapter]
					if template == nil {
						t.Errorf("%d: no stage %d", id, chapter)
						continue
					}
					name := strings.ReplaceAll(chapterLabels()[chapter].name, ".", "")
					seen[name] = true
					if chapterActIDs()[chapter] != id {
						t.Errorf("%d: stage %d is of %d", id, chapter, chapterActIDs()[chapter])
					}
					if len(template.bosses) == 0 {
						t.Errorf("%d: stage %s has no boss", id, name)
					}
					for _, boss := range template.bosses {
						var pays uint32
						for _, entry := range eventPTTables()[boss] {
							if _, open := openActivity(entry[0], now); open {
								pays += entry[2]
							}
						}
						if pays != points[name] {
							t.Errorf("%d: the boss of %s pays %d points, want %d", id, name, pays, points[name])
						}
					}
				}
				for name := range points {
					if !seen[name] {
						t.Errorf("%d has no stage %s, only %v", id, name, seen)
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
	if !withRotationActive(t, "h01") {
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

// TestLocal_ReleaseRuns_OutfitPages: the outfit pages that open with the page of today's
// permanent run give their own missions, one or two a day, and the outfit with them: none
// of them is a mission of the permanent run, which stays in the gallery.
func TestLocal_ReleaseRuns_OutfitPages(t *testing.T) {
	pages := map[string]map[uint32]uint32{
		"h01": {30002: 6000, 30004: 6001, 30005: 6003, 30026: 6015, 30038: 6016, 30039: 6009},
		"h02": {30139: 6012, 30165: 6011, 30185: 6002},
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

// TestLocal_ReleaseRuns_Shop: the shop of Crimson Echoes sells what it did in 2019, also
// under the three numbers another event's shop took later.
func TestLocal_ReleaseRuns_Shop(t *testing.T) {
	if !withRotationActive(t, "h01") {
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
	for rotation, bosses := range map[string][]uint32{"h02": {30222}, "h03": {30311, 30437}} {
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
	if err := RotationCheck("h01", &out); err != nil {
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
