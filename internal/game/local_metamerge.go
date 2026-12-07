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
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/ggmolly/belfast/internal/db"
)

var errMetaMergeDryRun = errors.New("dry run")

// MergeMetaDuplicates merges the commander's META duplicates (see above),
// committed only with apply. It returns what it did, line by line.
func MergeMetaDuplicates(ctx context.Context, store *db.Store, commanderID uint32, apply bool) ([]string, error) {
	var report []string
	err := store.InTx(ctx, func(q *db.Queries) error {
		tx := newTx(ctx, q, commanderID)
		ships, err := q.ListShipsByCommander(ctx, commanderID)
		if err != nil {
			return err
		}
		groups := map[uint32][]db.Ship{}
		for _, ship := range ships {
			if _, meta := metaBreakouts[ship.TemplateID]; meta {
				groups[ship.TemplateID/10] = append(groups[ship.TemplateID/10], ship)
			}
		}
		for _, group := range sortedKeys(groups) {
			copies := groups[group]
			if len(copies) < 2 {
				continue
			}
			lines, err := tx.mergeMetaGroup(group, copies)
			if err != nil {
				return err
			}
			report = append(report, lines...)
		}
		if len(report) == 0 {
			report = append(report, "no hay naves META repetidas")
		}
		if !apply {
			return errMetaMergeDryRun
		}
		return nil
	})
	if errors.Is(err, errMetaMergeDryRun) {
		err = nil
	}
	return report, err
}

type metaCopy struct {
	ship    db.Ship
	refs    int
	repairs []uint32
	exp     uint32 // Rigging Fortification exp
}

func (tx *Tx) mergeMetaGroup(group uint32, ships []db.Ship) ([]string, error) {
	ctx, q := tx.ctx, tx.Queries
	config := metaShips[group]
	copies := make([]metaCopy, len(ships))
	for i, ship := range ships {
		refs, err := q.MetaMergeShipRefs(ctx, ship.ID)
		if err != nil {
			return nil, err
		}
		repairs, err := q.ListMetaRepairs(ctx, ship.ID)
		if err != nil {
			return nil, err
		}
		_, exp := metaRepairLevels(config, repairs)
		copies[i] = metaCopy{ship: ship, refs: refs, repairs: repairs, exp: exp}
	}
	// the one kept first
	slices.SortStableFunc(copies, func(a, b metaCopy) int {
		switch {
		case a.ship.TemplateID != b.ship.TemplateID:
			return int(b.ship.TemplateID) - int(a.ship.TemplateID)
		case (a.refs > 0) != (b.refs > 0):
			if a.refs > 0 {
				return -1
			}
			return 1
		case a.ship.Level != b.ship.Level:
			return int(b.ship.Level) - int(a.ship.Level)
		case a.exp != b.exp:
			return int(b.exp) - int(a.exp)
		case a.ship.IsLocked != b.ship.IsLocked:
			if a.ship.IsLocked {
				return -1
			}
			return 1
		}
		return int(a.ship.ID) - int(b.ship.ID)
	})
	keep, rest := copies[0], copies[1:]
	name := shipNames()[keep.ship.TemplateID]
	for _, c := range rest {
		if c.refs > 0 {
			return []string{fmt.Sprintf("%s (grupo %d): la copia %d está en uso (flota, secretaria, comisión...); el grupo queda como está", name, group, c.ship.ID)}, nil
		}
	}

	// growth: the best of every copy
	level, exp, maxLevel := keep.ship.Level, keep.ship.Exp, keep.ship.MaxLevel
	intimacy, proficiency, propose, locked := keep.ship.Intimacy, keep.ship.Proficiency, keep.ship.Propose, keep.ship.IsLocked
	for _, c := range rest {
		s := c.ship
		if s.Level > level || s.Level == level && s.Exp > exp {
			level, exp = s.Level, s.Exp
		}
		maxLevel = max(maxLevel, s.MaxLevel)
		intimacy, proficiency, propose = max(intimacy, s.Intimacy), max(proficiency, s.Proficiency), max(propose, s.Propose)
		locked = locked || s.IsLocked
	}
	if err := q.MetaMergeSetGrowth(ctx, keep.ship.ID, level, exp, max(maxLevel, level), intimacy, proficiency, propose, locked); err != nil {
		return nil, err
	}

	// skills: every skill's best level (the copies share the template; a
	// copy of another template only raises the skills the kept one has)
	best := map[uint32]db.MetaMergeShipSkill{}
	keptSkills, err := q.MetaMergeListSkills(ctx, keep.ship.ID)
	if err != nil {
		return nil, err
	}
	for _, s := range keptSkills {
		best[s.SkillID] = s
	}
	for _, c := range rest {
		skills, err := q.MetaMergeListSkills(ctx, c.ship.ID)
		if err != nil {
			return nil, err
		}
		for _, s := range skills {
			old, have := best[s.SkillID]
			if !have && c.ship.TemplateID != keep.ship.TemplateID {
				continue
			}
			if !have || s.Level > old.Level || s.Level == old.Level && s.Exp > old.Exp {
				best[s.SkillID] = s
			}
		}
	}
	raised := 0
	for _, id := range sortedKeys(best) {
		s := best[id]
		if i := slices.IndexFunc(keptSkills, func(k db.MetaMergeShipSkill) bool { return k.SkillID == id }); i >= 0 && keptSkills[i] == s {
			continue
		}
		if err := q.MetaMergeSetSkill(ctx, keep.ship.ID, s); err != nil {
			return nil, err
		}
		raised++
	}

	// Rigging Fortification: each attribute's furthest step of any copy
	before := len(keep.repairs)
	for _, list := range config.repairs() {
		reach := -1
		for _, c := range copies {
			for j, id := range list {
				if slices.Contains(c.repairs, id) && j > reach {
					reach = j
				}
			}
		}
		for j := 0; j <= reach; j++ {
			if !slices.Contains(keep.repairs, list[j]) {
				if err := q.AddMetaRepair(ctx, db.AddMetaRepairParams{ShipID: keep.ship.ID, RepairID: list[j]}); err != nil {
					return nil, err
				}
				keep.repairs = append(keep.repairs, list[j])
			}
		}
	}
	_, mergedExp := metaRepairLevels(config, keep.repairs)

	// enhancement, Tactical Research, special weapon
	strengths := map[uint32]uint32{}
	for _, c := range copies {
		rows, err := q.ListShipStrengths(ctx, c.ship.ID)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			strengths[row.AttrID] = max(strengths[row.AttrID], row.Exp)
		}
	}
	for _, attr := range sortedKeys(strengths) {
		if err := q.MetaMergeSetStrength(ctx, keep.ship.ID, attr, strengths[attr]); err != nil {
			return nil, err
		}
	}
	hasTactics, err := q.MetaMergeHasTactics(ctx, keep.ship.ID)
	if err != nil {
		return nil, err
	}
	for _, c := range rest {
		if !hasTactics {
			if moved, err := q.MetaMergeHasTactics(ctx, c.ship.ID); err != nil {
				return nil, err
			} else if moved {
				if err := q.MetaMergeMoveTactics(ctx, c.ship.ID, keep.ship.ID); err != nil {
					return nil, err
				}
				hasTactics = true
			}
		}
		if _, err := q.MetaMergeMoveSpWeapon(ctx, c.ship.ID, keep.ship.ID); err != nil {
			return nil, err
		}
		if err := q.MetaMergeDropSpWeapon(ctx, c.ship.ID); err != nil {
			return nil, err
		}
	}

	// the copies removed, each one the group's crystals
	crystals := map[uint32]uint32{}
	for _, c := range rest {
		equips, err := q.ListShipEquipments(ctx, c.ship.ID)
		if err != nil {
			return nil, err
		}
		for _, equip := range equips {
			if equip.EquipID != 0 {
				if err := tx.AddEquipment(equip.EquipID, 1); err != nil {
					return nil, err
				}
			}
		}
		if err := tx.unequipSkins(equips); err != nil {
			return nil, err
		}
		if _, err := raiseShipGroup(ctx, q, c.ship); err != nil {
			return nil, err
		}
		if err := q.DeleteShip(ctx, db.DeleteShipParams{ID: c.ship.ID, CommanderID: tx.commanderID}); err != nil {
			return nil, err
		}
		drop, dup, err := tx.metaDuplicateDrop(c.ship.TemplateID)
		if err != nil {
			return nil, err
		}
		if dup {
			if err := tx.AddItem(drop.GetId(), drop.GetNumber()); err != nil {
				return nil, err
			}
			crystals[drop.GetId()] += drop.GetNumber()
		}
	}
	var removed []uint32
	for _, c := range rest {
		removed = append(removed, c.ship.ID)
	}
	line := fmt.Sprintf("%s (grupo %d): queda la nave %d (nivel %d, Rigging Fortification %d -> %d exp, %d pasos; %d habilidades mejoradas); quitadas %v",
		name, group, keep.ship.ID, level, keep.exp, mergedExp, len(keep.repairs)-before, raised, removed)
	for _, item := range sortedKeys(crystals) {
		line += fmt.Sprintf("; cristales: %d x %d", crystals[item], item)
	}
	return []string{line}, nil
}
