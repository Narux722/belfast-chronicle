package game

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_LockNewShips: with the client's setting "Automatically Lock New
// Characters" (common flag LOCK_NEW_SHIP, 1000011), the first ship of a
// group arrives locked; the following ones of the same group and those of a
// group it already had, do not. Without the setting, none (checked against
// the client's settings_other_template).
func TestEngine_LockNewShips(t *testing.T) {
	official(t)

	ctx := context.Background()
	store := newBase(t)
	c := newTestCommander(t, store, time.Now())
	initial := shipGroup(101171)
	var templates []uint32
	for id, template := range ownableShips {
		if id%10 == 1 && archiveGroups[template.GroupType] && template.GroupType != initial {
			templates = append(templates, id)
		}
	}
	sort.Slice(templates, func(i, j int) bool { return templates[i] < templates[j] })
	if len(templates) < 2 {
		t.Fatal("no test templates")
	}
	give := func(theTemplate uint32) bool {
		t.Helper()
		var locked uint32
		err := store.InTx(ctx, func(q *db.Queries) error {
			tx := newTx(ctx, q, c.ID)
			info, err := tx.AddShip(theTemplate)
			if err != nil {
				return err
			}
			locked = info.GetIsLocked()
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return locked == 1
	}
	if give(templates[0]) {
		t.Error("without the setting, a new ship arrived locked")
	}
	if err := store.Queries.AddCommonFlag(ctx, db.AddCommonFlagParams{CommanderID: c.ID, FlagID: lockNewShipFlag}); err != nil {
		t.Fatal(err)
	}
	if !give(templates[1]) {
		t.Error("with the setting, the first of its group did not arrive locked")
	}
	if give(templates[1]) {
		t.Error("the second of the same group arrived locked")
	}
	if give(templates[0]) || give(101171) {
		t.Error("a ship of a group it already had arrived locked")
	}
}
