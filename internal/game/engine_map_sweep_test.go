package game

// Every stage played to its boss.

import (
	"maps"
	"slices"
	"testing"
)

// stagesNotWon are the stages the engine can't bring to their win, and why.
var stagesNotWon = func() map[uint32]string {
	list := map[uint32]string{}
	for reason, ids := range map[string][]uint32{
		// the fleets standing when the stage opens that no table says (the
		// wiki's Special Aviation Fleet and Guard Spawns)
		"fewer battles than boss_refresh: chapter 15's own fleets":                                          {1501},
		"several bosses, one after another (chapter_model_multistageboss), and an empty boss_expedition_id": {1503, 1504},
		// an SP stage asks for 7 battles; its tables have fewer fleets, or all
		// of them in a wave that comes after battles nobody is there to give
		"fewer battles than boss_refresh: an SP stage's first fleets": {
			1410041, 1450041, 1500041, 1540041, 1680041, 1710041, 1720041, 1750041, 1760041, 1800041,
		},
		"fewer battles than boss_refresh: the Siren fleets of the event's own stage": {2100443, 2100453},
		"elite_refresh and ai_refresh go past enemy_refresh":                         {1410007, 1410027, 2100327, 2100337},
		"the boss's part of the map isn't joined to the fleets'": {
			1410002, 1410003, 1410004, 1410005, 1410022, 1410023, 1410024, 1410025,
			2100322, 2100323, 2100324, 2100325, 2100332, 2100333, 2100334, 2100335,
		},
		"the escort missions' win condition (3, the convoy's), which isn't played as a sortie": {
			20001, 20002, 20003, 20004, 20005, 20006, 20007, 20008, 20009, 20010, 20011, 20012, 20013, 20014, 20015,
		},
	} {
		for _, id := range ids {
			list[id] = reason
		}
	}
	return list
}()

// TestEngine_Map_EveryStageWon: every stage of chapter_template and of
// chapter_template_loop, played from the start as an auto search does,
// brings its boss within a fleet's reach and is won; except the ones listed
// above, which are not.
func TestEngine_Map_EveryStageWon(t *testing.T) {
	official(t)
	checked, notWon := 0, map[uint32]bool{}
	for _, loop := range []bool{false, true} {
		templates := chapterTemplates
		if loop {
			templates = chapterLoopTemplates
		}
		for _, id := range slices.Sorted(maps.Keys(templates)) {
			checked++
			for range 3 {
				session := stageLaidOut(t, id, loop)
				battles, won := playSortie(t, session)
				if won {
					continue
				}
				notWon[id] = true
				if stagesNotWon[id] == "" {
					_, boss := session.bossCell()
					t.Errorf("%d (loop %v) isn't won: stuck after %d battles, the boss on the map: %v, %d fleets left (boss_refresh %d)",
						id, loop, battles, boss, session.enemiesLeft(), session.template.bossRefresh)
				}
				break
			}
		}
	}
	for id, reason := range stagesNotWon {
		if chapterTemplates[id] != nil && !notWon[id] {
			t.Errorf("%d is won and listed as not: %s", id, reason)
		}
	}
	if checked < 2000 {
		t.Errorf("only %d stages checked", checked)
	}
}
