//go:build !core

package game

// META duplicates merge (local, 2026-12-01):
// the
// server gave a new META ship at every Sync Point step that lists it, so a
// commander may hold several ships of one META group (five Saratoga META).
// metaduplicates.go stops that; MergeMetaDuplicates cleans up what was given:
// for each group with copies, one ship stays (the most advanced: highest
// template, then one in use, then level, then Rigging Fortification), takes
// the best of every copy (level and exp, max level, affinity, proficiency,
// oath, lock, skills, each Rigging Fortification attribute's furthest step,
// enhancement, Tactical Research, special weapon), and the others are removed
// as a retirement removes a ship (gear back to the depot, gear skins to their
// box, the archive keeping its best values), each giving the group's
// crystals as a duplicate does (metaDuplicateDrop). A copy in use (fleet,
// secretary, commission, dorm, lesson...) other than the one kept leaves its
// group untouched, reported.
//
// `belfast meta-dedupe [--commander N] [--apply]` runs it (without --apply it
// only reports). Stop the server first and back the database up.

import (
	"errors"

	"github.com/ggmolly/belfast/internal/db"
)

var errMetaMergeDryRun = errors.New("dry run")

type metaCopy struct {
	ship    db.Ship
	refs    int
	repairs []uint32
	exp     uint32 // Rigging Fortification exp
}

