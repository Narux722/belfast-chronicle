//go:build !core

package game

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_DailyBonus_NamesItsPT: where the game says a stage's first win of the day is
// worth more ("x3"), the server knows the points to multiply, in every rotation: the ones
// the map's row names or, in the rows that name none, the ones its boss pays.
func TestLocal_DailyBonus_NamesItsPT(t *testing.T) {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		t.Skip("no rotations in this data", err)
	}
	seen := 0
	for _, rotation := range config.Rotations {
		for _, event := range rotation.Events {
			for _, id := range event.Activities {
				if activityConfigs[id].Type != 12 {
					continue
				}
				named := namesPoints(id)
				for mapID, activity := range eventMapActivities() {
					if activity != id {
						continue
					}
					for _, template := range chapterTemplates {
						if template.mapID != mapID {
							continue
						}
						rest, rate := chapterDailyBonus(template, 0)
						if rest == 0 {
							continue
						}
						seen++
						paid := slices.ContainsFunc(template.bosses, func(boss uint32) bool { return len(eventPTTables()[boss]) > 0 })
						if !named && !paid {
							t.Errorf("%s %s (%d): stage %d says x%d and the row names no points", rotation.ID, event.Name, id, template.id, rate)
							named = true // once is enough
						}
					}
				}
			}
		}
	}
	if seen < 100 {
		t.Errorf("only %d stages with a daily bonus", seen)
	}
}

// TestLocal_DailyBonus_MultipliesWhatIsShown: the points the day's first win multiplies are
// the ones the game shows next to "x5", which the map's row names. The boss of Confluence
// of Nothingness pays two, and it multiplied the other.
func TestLocal_DailyBonus_MultipliesWhatIsShown(t *testing.T) {
	if !withRotationActive(t, rotationWith(t, 50003)) {
		return
	}
	now := time.Now()
	rows, checked := ClientDerived(now)["activity_template"], 0
	for _, template := range chapterTemplates {
		activity := eventMapActivities()[template.mapID]
		shown, told := rows[strconv.FormatUint(uint64(activity), 10)]["config_client.PTID"].(uint32)
		if rest, _ := chapterDailyBonus(template, 0); rest == 0 || !told {
			continue
		}
		checked++
		if kind, id := bossPTDrop(template, now); kind != dropTypeResource || id != shown {
			t.Errorf("stage %d: multiplies %d/%d and the game shows %d", template.id, kind, id, shown)
		}
	}
	if checked < 12 {
		t.Errorf("only %d stages checked", checked)
	}
}

// TestLocal_EventMaps_ShowTheirPoints: the map of an event with a points' ranking shows
// the points earned and its shop's button, also in the rows that don't name them.
func TestLocal_EventMaps_ShowTheirPoints(t *testing.T) {
	if !withRotationActive(t, rotationWith(t, 5860)) { // Revelations of Dust
		return
	}
	rows := ClientDerived(time.Now())["activity_template"]
	for id, want := range map[uint32]uint32{5860: 478, 5749: 458} { // and Parallel Superimposition
		if got := rows[strconv.FormatUint(uint64(id), 10)]["config_client.PTID"]; got != want {
			t.Errorf("%d: the points %v, want %d", id, got, want)
		}
	}
}
