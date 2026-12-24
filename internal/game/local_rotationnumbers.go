//go:build !core

package game

// The numbers of the rotations. A rotation's saved state is kept under its number
// (local_rotationswitch.go), so numbering them again would give each one what was done
// in another. A set numbered again has a generation of its own; "renumbers" in
// event_rotation.json names the one before and "was" the number each rotation had in
// it. The first start with the new set, before any rotation is left or entered, moves
// what the base has under the old numbers to the new ones:
//
//   - the rotation the base was last run with, whose state is in the live tables: it is
//     the same rotation under another number, and nothing of it moves; what a base that
//     went back to the old set had done under the new number joins it;
//   - the saved state of every other;
//   - the marks that name a rotation: the packs already mailed for its activation
//     (local_rotationpacks.go) and the event "$ maps" picked (local_mapevents.go).
//
// Nothing is deleted. A rotation that keeps its number says so ("was" is its id: the
// set it is kept under changes all the same); one with no "was" is new: it starts empty,
// but for what was done in its events while another rotation had them (takeMovedRows).

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// rotationNumbersKey holds the generation whose numbers the marks have.
const rotationNumbersKey = "rotation/numbers"

// renumberRotations moves what the base keeps by a rotation's old number to the new one.
func renumberRotations(ctx context.Context, queries *db.Queries, config gamedata.RotationConfig, now time.Time) error {
	if config.Renumbers == "" || config.Renumbers == config.Generation {
		return nil
	}
	number := map[string]string{} // the one each had, the one it has
	for _, rotation := range config.Rotations {
		if rotation.Was != "" {
			number[rotation.Was] = rotation.ID
		}
	}
	var moved []string
	var current rotationCurrent
	known, err := readSlotJSON(ctx, queries, rotationCurrentKey, &current)
	if err != nil {
		return err
	}
	if id, ok := number[current.ID]; ok && known && current.Generation == config.Renumbers {
		if id != current.ID {
			moved = append(moved, current.ID+" is "+id+" now (the one being played)")
		}
		if id != current.ID && id != config.Active {
			logger.WithFields("Rotation").Warn(fmt.Sprintf("THE ROTATIONS HAVE NEW NUMBERS: the one played as %s is %s, and %q is the active one. What was done in it is kept: `events use %s` goes back to it", current.ID, id, config.Active, id))
		}
		current.ID, current.Generation = id, config.Generation
		if err := writeSlotJSON(ctx, queries, rotationCurrentKey, current); err != nil {
			return err
		}
		// what was played with the new set before going back to the old one, which kept it as
		// a rotation left
		key := rotationSlotKey(rotationSlotPrefix, config.Generation, id)
		var before rotationSlot
		if _, err := readSlotJSON(ctx, queries, key, &before); err != nil {
			return err
		}
		if len(before.Tables) > 0 {
			if err := joinSlot(ctx, queries, before); err != nil {
				return err
			}
			if err := writeSlotJSON(ctx, queries, rotationSlotKey(rotationOldSlotPrefix+now.Format("20060102-150405")+"/", config.Generation, id), before); err != nil {
				return err
			}
			if err := queries.SetLocalSetting(ctx, key, []byte("{}")); err != nil {
				return err
			}
			moved = append(moved, "what was done in "+id+" before going back to the old numbers is there again")
		}
	}
	for _, rotation := range config.Rotations {
		if rotation.Was == "" {
			continue
		}
		there, err := moveSlot(ctx, queries, config, rotation, now)
		if err != nil {
			return err
		}
		if there && rotation.Was != rotation.ID {
			moved = append(moved, rotation.Was+" is "+rotation.ID)
		}
	}
	if err := renumberMarks(ctx, queries, config, number); err != nil {
		return err
	}
	if len(moved) > 0 {
		logger.WithFields("Rotation").Info("new numbers, what was done in each goes with it: " + strings.Join(moved, ", "))
	}
	return nil
}

// moveSlot moves the state saved under a rotation's old number, true when there was
// some. The new one is empty but for a base that went back to the old set and came
// again: of the two, the last one saved stays and the other is set apart.
func moveSlot(ctx context.Context, queries *db.Queries, config gamedata.RotationConfig, rotation gamedata.RotationEntry, now time.Time) (bool, error) {
	from := rotationSlotKey(rotationSlotPrefix, config.Renumbers, rotation.Was)
	to := rotationSlotKey(rotationSlotPrefix, config.Generation, rotation.ID)
	var old, saved rotationSlot
	if _, err := readSlotJSON(ctx, queries, from, &old); err != nil {
		return false, err
	}
	if len(old.Tables) == 0 {
		return false, nil
	}
	if _, err := readSlotJSON(ctx, queries, to, &saved); err != nil {
		return false, err
	}
	stays, apart := old, saved
	if savedAfter(saved, old) {
		stays, apart = saved, old
	}
	if len(apart.Tables) > 0 {
		key := rotationSlotKey(rotationOldSlotPrefix+now.Format("20060102-150405")+"/", config.Generation, rotation.ID)
		if err := writeSlotJSON(ctx, queries, key, apart); err != nil {
			return false, err
		}
	}
	if err := writeSlotJSON(ctx, queries, to, stays); err != nil {
		return false, err
	}
	return true, queries.SetLocalSetting(ctx, from, []byte("{}"))
}

// savedAfter is whether slot, with something in it, was saved after other.
func savedAfter(slot, other rotationSlot) bool {
	at, err := time.Parse(time.RFC3339, slot.SavedAt)
	before, otherErr := time.Parse(time.RFC3339, other.SavedAt)
	return len(slot.Tables) > 0 && err == nil && (otherErr != nil || at.After(before))
}

// renumberMarks gives the marks "<rotation>:<something>" the new number, once: they
// don't say of which set the number is.
func renumberMarks(ctx context.Context, queries *db.Queries, config gamedata.RotationConfig, number map[string]string) error {
	done, err := queries.GetLocalSetting(ctx, rotationNumbersKey)
	if err != nil || string(done) == config.Generation {
		return err
	}
	keys, err := queries.LocalSettingKeys(ctx, strings.TrimSuffix(rotationPacksMailed, "%d"))
	if err != nil {
		return err
	}
	for _, key := range append(slices.Clone(keys), mapEventSetting) {
		mark, err := queries.GetLocalSetting(ctx, key)
		if err != nil {
			return err
		}
		id, rest, marked := strings.Cut(string(mark), ":")
		if to, ok := number[id]; ok && marked {
			if err := queries.SetLocalSetting(ctx, key, []byte(to+":"+rest)); err != nil {
				return err
			}
		}
	}
	return queries.SetLocalSetting(ctx, rotationNumbersKey, []byte(config.Generation))
}
