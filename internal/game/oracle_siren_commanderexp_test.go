package game

import (
	"strconv"
	"testing"
)

// the zones and enemies of these tests, all of the client's tables
const (
	sirenCommon    = 211011 // Medium Reconnaissance Fleet
	sirenHumanoid  = 294001 // an elite of a dangerous zone
	sirenReinforce = 291500 // Medium Air formation, a reinforcement
)

// TestOracle_Siren_EnemyLevel: an enemy of difficulty 4 is fought at the
// zone's level plus 0, 2, 4 or 8 by its type, the others at their row's. The
// wikis list the Abyssal ones at 112, 120 and 128.
func TestOracle_Siren_EnemyLevel(t *testing.T) {
	for _, c := range []struct{ zone, kind, difficulty, want uint32 }{
		{60, 1, 4, 60}, {60, 5, 4, 62}, {60, 9, 4, 64}, {60, 98, 4, 64},
		{104, 99, 4, 112}, {112, 99, 4, 120}, {120, 99, 4, 128},
		{60, 1, 2, 115},
	} {
		zone := &worldTemplate{ExpeditionLevel: c.zone}
		if got := worldEnemyLevel(zone, expeditionTemplate{Level: 115, Type: c.kind, Difficulty: c.difficulty}); got != c.want {
			t.Errorf("type %d of difficulty %d in a zone of level %d: level %d, want %d", c.kind, c.difficulty, c.zone, got, c.want)
		}
	}
	rows, own := tableClient(t, "expedition_data_template"), 0
	for id := range worldExpeditions {
		if row, ok := rows[strconv.FormatUint(uint64(id), 10)].(map[string]any); ok {
			if uint32(row["difficulty"].(float64)) != expeditionTemplates[id].Difficulty {
				t.Errorf("enemy %d: difficulty %d, the client %v", id, expeditionTemplates[id].Difficulty, row["difficulty"])
			}
			if expeditionTemplates[id].Difficulty == expeditionDifficultyWorld {
				own++
			}
		}
	}
	if own < 400 {
		t.Fatalf("only %d enemies are fought at the zone's level", own)
	}
}

// TestOracle_Siren_CommanderExp: the EXP of a battle won with 6 ships and an
// S, 59 in the campaign: 0.8 of it from a common fleet, all of it from a
// humanoid one, none from a reinforcement; half of it over 30 levels and a
// tenth over 60 (CN wiki, 升级经验; EN wiki, Experience). The 48 and the 24 of
// a common fleet, and the boss's 59, are those of a recording of the official
// game: 47.52, 23.76 and 59.4 to the nearest whole number.
func TestOracle_Siren_CommanderExp(t *testing.T) {
	official(t)
	for _, c := range []struct{ enemy, over, want uint32 }{
		{sirenCommon, 0, 48}, {sirenCommon, 30, 48}, {sirenCommon, 31, 24}, {sirenCommon, 60, 24}, {sirenCommon, 61, 5},
		{sirenHumanoid, 0, 59}, {sirenHumanoid, 30, 59}, {sirenHumanoid, 31, 30}, {sirenHumanoid, 60, 30}, {sirenHumanoid, 61, 6},
		{sirenReinforce, 0, 0}, {sirenReinforce, 61, 0},
	} {
		if got := worldCommanderExp(c.enemy, 80, scoreS, 6, 80+c.over); got != c.want {
			t.Errorf("enemy %d, %d levels under the commander: %d, want %d", c.enemy, c.over, got, c.want)
		}
	}
	parts := map[uint32]int{}
	for _, enemy := range worldExpeditions {
		parts[enemy.ExpPlayer]++
	}
	if len(parts) != 3 || parts[8000] == 0 || parts[10000] == 0 || parts[0] == 0 {
		t.Fatalf("exp_player holds something else than 0.8, 1 and 0: %v", parts)
	}
}

// TestEngine_Siren_CommanderExpOfABattle: the whole request, with the zone's
// level: a commander of level 95 is 33 levels over a medium fleet (62) of a
// zone of level 60, and 13 over one of level 80.
func TestEngine_Siren_CommanderExpOfABattle(t *testing.T) {
	official(t)
	near, far := uint32(0), uint32(0)
	for zone, got := range map[uint32]*uint32{60: &far, 80: &near} {
		z := newSirenZone(t, zoneOfLevel(t, zone), sirenCommon, 95)
		reply, _ := z.fight(scoreS, 0)
		if reply.GetResult() != 0 {
			t.Fatalf("zone of level %d: refused %d", zone, reply.GetResult())
		}
		*got = reply.GetPlayerExp()
	}
	if want := worldCommanderExp(sirenCommon, 82, scoreS, 1, 95); near != want || near == 0 {
		t.Errorf("13 levels over the enemy: %d, want %d", near, want)
	}
	if want := worldCommanderExp(sirenCommon, 62, scoreS, 1, 95); far != want || far*2 > near+1 {
		t.Errorf("33 levels over the enemy: %d, want %d, half of %d", far, want, near)
	}
}

// TestEngine_Siren_DefeatGivesNoExp: a battle lost in Operation Siren gives the
// ships no experience; one won does.
func TestEngine_Siren_DefeatGivesNoExp(t *testing.T) {
	official(t)
	for _, tt := range []struct {
		score uint32
		gives bool
	}{{scoreS, true}, {scoreC, false}, {0, false}} {
		z := newSirenZone(t, zoneOfLevel(t, 60), sirenCommon, 95)
		reply, _ := z.fight(tt.score, 0)
		total := uint32(0)
		for _, ship := range reply.GetShipExpList() {
			total += ship.GetExp()
		}
		if reply.GetResult() != 0 || (total > 0) != tt.gives {
			t.Errorf("rank %d: result %d, %d of experience", tt.score, reply.GetResult(), total)
		}
	}
}
