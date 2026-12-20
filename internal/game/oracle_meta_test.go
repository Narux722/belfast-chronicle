package game

// Tactical Research META missions.

import (
	"sort"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestOracle_Meta_MissionsTactical: what the client shows of a META skill's
// research (metacharactertacticslayer.lua): each skill_levelup_task mission
// adds its EXP per time up to its limit (0 without a limit), the day gives up
// to meta_skill_exp_max and the first counts double while it fits in
// meta_skill_exp_double; "with X in the fleet" asks for the ship in the fleet
// and target_id's enemy level.
func TestOracle_Meta_MissionsTactical(t *testing.T) {
	if l := metaSkillExpLimits(); l != [2]uint32{30000, 9000} {
		t.Fatalf("gameset meta_skill_exp_max/double %v, the client has 30000 and 9000", l)
	}
	// a META ship whose level 1 skill has a mission 180 with its group
	var template, skill uint32
	var withShip, exercise []uint32 // [task, limit, EXP]
	templates := make([]uint32, 0, len(metaTacticsSkills))
	for id := range metaTacticsSkills {
		templates = append(templates, id)
	}
	sort.Slice(templates, func(i, j int) bool { return templates[i] < templates[j] })
	for _, id := range templates {
		for _, s := range metaTacticsSkills[id] {
			row, ok := metaSkillTasksByLevel[s][1]
			if !ok {
				continue
			}
			var theShip, ej []uint32
			for _, e := range row.LevelupTasks {
				c := metaTaskConfigs()[e[0]]
				if c.SubType == metaSubWinWithShip && metaNumber(c.TargetID) == 0 && metaNumber(c.TargetID2) == shipGroup(id) {
					theShip = e
				}
				if c.SubType == TaskSubExercise && e[1] == 0 {
					ej = e
				}
			}
			if theShip != nil && ej != nil {
				template, skill, withShip, exercise = id, s, theShip, ej
				break
			}
		}
		if template != 0 {
			break
		}
	}
	if template == 0 {
		t.Fatal("no META ship with the test missions")
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	ctx := t.Context()
	var shipID uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(template)
		if err != nil {
			return err
		}
		shipID = ship.GetId()
		if err := tx.AddShipSkill(ctx, db.AddShipSkillParams{ShipID: shipID, SkillID: skill, Level: 1}); err != nil {
			return err
		}
		return tx.SetShipSkillExp(ctx, db.SetShipSkillExpParams{Level: 1, Exp: 0, ShipID: shipID, SkillID: skill})
	})
	now := time.Now()
	if err := game.DB.SetMetaTactics(ctx, db.SetMetaTacticsParams{ShipID: shipID, SkillID: skill, Day: metaDay(now)}); err != nil {
		t.Fatal(err)
	}
	countSQL := func(events ...TaskEvent) uint32 {
		var add uint32
		_, _, err := game.commit(ctx, c.ID, func(tx *Tx) error {
			updates, err := countMetaTasks(ctx, tx.Queries, c.ID, events, now, nil)
			for _, u := range updates {
				add += u.GetAddExp()
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return add
	}
	// an exercise: its EXP, doubled
	if got := countSQL(TaskEvent{SubType: TaskSubExercise, Count: 1}); got != 2*exercise[2] {
		t.Errorf("an exercise: %d EXP, the client %d (x2)", got, 2*exercise[2])
	}
	// a victory without the ship in the fleet does not count for "with X in the fleet"
	other := TaskEvent{SubType: metaSubWinWithShip, Target: 90, Count: 1, Fleet: []uint32{shipID + 1000}}
	theWith := TaskEvent{SubType: metaSubWinWithShip, Target: 90, Count: 1, Fleet: []uint32{shipID}}
	withoutShip := countSQL(other)
	theWith2 := countSQL(theWith)
	if withoutShip != 0 || theWith2 < 2*withShip[2] {
		t.Errorf("victory without the ship: %d; with the ship: %d (at least %d)", withoutShip, theWith2, 2*withShip[2])
	}
	// in the double part, a completion counts as two (EN and CN wikis)
	if limit := withShip[1]; limit == 0 || limit >= 2 {
		counts, _ := game.DB.ActivityKeyList(ctx, c.ID, metaTaskKeyBase+skill, shipID)
		if counts[withShip[0]] != 2 {
			t.Errorf("a victory in the double part counted %d (2)", counts[withShip[0]])
		}
	}
	tactics, err := newTx(ctx, game.DB.Queries, c.ID).loadOneMetaTactics(shipID, metaDay(now))
	if err != nil {
		t.Fatal(err)
	}
	list, err := metaTaskList(ctx, game.DB.Queries, c.ID, tactics)
	if err != nil || len(list) == 0 {
		t.Errorf("SC_63314.tasks empty (%v)", err)
	}
	// the mission's limit: what is left of it, nothing more
	if limit := withShip[1]; limit > 0 {
		counts, _ := game.DB.ActivityKeyList(ctx, c.ID, metaTaskKeyBase+skill, shipID)
		rest := limit - counts[withShip[0]]
		row := metaSkillTasksByLevel[skill][1]
		if rest*2*withShip[2] < row.NeedExp { // without leveling up in between
			countSQL(TaskEvent{SubType: metaSubWinWithShip, Target: 0, Count: limit + 5, Fleet: []uint32{shipID}})
			counts, _ = game.DB.ActivityKeyList(ctx, c.ID, metaTaskKeyBase+skill, shipID)
			if counts[withShip[0]] != limit {
				t.Errorf("mission %d: %d times, the limit is %d", withShip[0], counts[withShip[0]], limit)
			}
		}
	}
	// the day's cap (and the level up, which resets the counts)
	countSQL(TaskEvent{SubType: TaskSubExercise, Count: 100000})
	if tactics, err = newTx(ctx, game.DB.Queries, c.ID).loadOneMetaTactics(shipID, metaDay(now)); err != nil {
		t.Fatal(err)
	}
	if tactics.state.DayExp != 30000 || tactics.state.DoubleExp > 9000 {
		t.Errorf("day: %d EXP (cap 30000), double %d (cap 9000)", tactics.state.DayExp, tactics.state.DoubleExp)
	}
	if level := tactics.skillLevel(skill); level < 2 {
		t.Errorf("with 30000 EXP the skill is still at %d", level)
	} else if counts, _ := game.DB.ActivityKeyList(ctx, c.ID, metaTaskKeyBase+skill, shipID); len(counts) != 0 {
		t.Errorf("it leveled up and the counts remain: %v", counts)
	}
}
