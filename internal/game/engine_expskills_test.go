package game

// The skills that give a fleet more EXP (expskills.go).

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// expShip gives the commander a ship at a morale over 120, with one of its
// skills at a level, 0 to leave them.
func expShip(t *testing.T, game *Game, commanderID, template, skill, level uint32) db.Ship {
	t.Helper()
	var ship db.Ship
	inTx(t, game, commanderID, func(tx *Tx) error {
		added, err := tx.AddShip(template)
		if err != nil {
			return err
		}
		if ship, err = tx.GetShip(tx.ctx, db.GetShipParams{ID: added.GetId(), CommanderID: commanderID}); err != nil {
			return err
		}
		ship.Energy = 150
		if err := tx.UpdateShipBattleState(tx.ctx, db.UpdateShipBattleStateParams{Level: ship.Level, Intimacy: ship.Intimacy, Energy: ship.Energy, ID: ship.ID, CommanderID: commanderID}); err != nil {
			return err
		}
		if level == 0 {
			return nil
		}
		return tx.SetShipSkillExp(tx.ctx, db.SetShipSkillExpParams{Level: level, ShipID: ship.ID, SkillID: skill})
	})
	return ship
}

const (
	langley  = 107011
	houshou  = 306031
	argus    = 206021
	nurnberg = 402051
	amazon   = 201011
	carrier  = 107021 // Lexington
	cruiser  = 102011 // Omaha
	destroys = 101031 // Mahan's class
	submerge = 108011 // Gato's class
)

// TestOracle_ExpSkills_Levels: the percents are the ones each skill's text
// shows by level (skill_data_template desc_add), in the last value it lists.
func TestOracle_ExpSkills_Levels(t *testing.T) {
	rows := tableClient(t, "skill_data_template")
	for id, skill := range expSkills {
		row, ok := rows[strconv.FormatUint(uint64(id), 10)].(map[string]any)
		if !ok {
			t.Fatalf("the client has no skill %d", id)
		}
		raw, err := json.Marshal(luaLists(row["desc_add"]))
		if err != nil {
			t.Fatal(err)
		}
		var values [][][]string
		if err := json.Unmarshal(raw, &values); err != nil || len(values) == 0 {
			t.Fatalf("skill %d: desc_add %s (%v)", id, raw, err)
		}
		levels := values[len(values)-1]
		if len(levels) != len(skill.percent) {
			t.Fatalf("skill %d has %d levels in the client", id, len(levels))
		}
		for i, shown := range levels {
			if got := strconv.FormatFloat(skill.percent[i], 'f', 1, 64) + "%"; got != strings.TrimSpace(shown[0]) {
				t.Errorf("skill %d at level %d: %s, the client says %s", id, i+1, got, shown[0])
			}
		}
	}
}

// TestEngine_ExpSkills_AddUp: who each skill reaches, and how several add up:
// Langley, Houshou and Argus give the carriers 40 % (JP wiki), and a third
// First-Generation Carrier nothing more ("up to 2 times with same skill").
func TestEngine_ExpSkills_AddUp(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ships := map[string]db.Ship{
		"Langley": expShip(t, game, c.ID, langley, 10170, 10), "Langley too": expShip(t, game, c.ID, langley, 10170, 4),
		"Houshou": expShip(t, game, c.ID, houshou, 10170, 10), "Argus": expShip(t, game, c.ID, argus, 16520, 10),
		"Nürnberg": expShip(t, game, c.ID, nurnberg, 13970, 10), "Amazon": expShip(t, game, c.ID, amazon, 10230, 2),
		"carrier": expShip(t, game, c.ID, carrier, 0, 0), "cruiser": expShip(t, game, c.ID, cruiser, 0, 0),
		"destroyer": expShip(t, game, c.ID, destroys, 0, 0), "submarine": expShip(t, game, c.ID, submerge, 0, 0),
	}
	for _, tc := range []struct {
		who   string
		fleet []string
		want  float64
	}{
		{"carrier", nil, 0},
		{"carrier", []string{"Langley too"}, 8.3},
		{"carrier", []string{"Langley", "Houshou", "Argus"}, 40},
		{"carrier", []string{"Langley", "Langley too", "Houshou"}, 30},
		{"Langley", []string{"Langley"}, 15},
		{"cruiser", []string{"Langley", "Amazon", "Nürnberg"}, 0},
		{"destroyer", []string{"Amazon", "Argus"}, 7.3},
		{"submarine", []string{"Nürnberg", "Amazon"}, 10},
	} {
		fleet := map[uint32]db.Ship{ships[tc.who].ID: ships[tc.who]}
		for _, name := range tc.fleet {
			fleet[ships[name].ID] = ships[name]
		}
		percent, err := battleExpSkills(context.Background(), game.DB.Queries, c.ID, fleet)
		if err != nil {
			t.Fatal(err)
		}
		if got := percent(ships[tc.who]); got < tc.want-1e-9 || got > tc.want+1e-9 {
			t.Errorf("a %s with %v: %.1f %% more, %.1f was expected", tc.who, tc.fleet, got, tc.want)
		}
	}
}

// TestOracle_ExpSkills_Recording: the Escort Mission of level 70 won with an S
// in a recording of the official game, with Langley the flagship and her skill
// at its first level: 1258 for her and 839 for the other carrier, both over
// 120 of morale, and 1332 for the MVP, a cruiser that isn't.
func TestOracle_ExpSkills_Recording(t *testing.T) {
	closeRookieEvents(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	const stage = 2008 // Escort Cargo (Firepower), the one of level 70
	if got := expeditionTemplates[stage].Exp; got != 555 || dailyStages[stage] == nil {
		t.Fatalf("stage %d gives %d in the client's table, 555 was expected", stage, got)
	}
	flagship := expShip(t, game, c.ID, langley, 10170, 1)
	other := expShip(t, game, c.ID, carrier, 0, 0)
	mvp := expShip(t, game, c.ID, cruiser, 0, 0)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.UpdateShipBattleState(tx.ctx, db.UpdateShipBattleStateParams{Level: mvp.Level, Intimacy: mvp.Intimacy, Energy: 100, ID: mvp.ID, CommanderID: c.ID})
	})
	req := &protobuf.CS_40003{System: proto.Uint32(systemRoutine), Data: proto.Uint32(stage), Score: proto.Uint32(scoreS)}
	for i, ship := range []db.Ship{flagship, other, mvp} {
		req.Statistics = append(req.Statistics, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(ship.ID), HpRest: proto.Uint32(fullHP), DamageCause: proto.Uint32(uint32(i) * 100)})
	}
	client := fakeClient(c.ID)
	if err := game.finishDaily(client, req); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_40004](t, client, 40004)
	want := map[uint32]uint32{flagship.ID: 1258, other.ID: 839, mvp.ID: 1332}
	if len(reply.GetShipExpList()) != len(want) {
		t.Fatalf("result %d with %d ships", reply.GetResult(), len(reply.GetShipExpList()))
	}
	for _, exp := range reply.GetShipExpList() {
		if exp.GetExp() != want[exp.GetShipId()] {
			t.Errorf("ship %d: %d EXP, the official game gives %d", exp.GetShipId(), exp.GetExp(), want[exp.GetShipId()])
		}
	}
}

// luaLists turns the tables with keys 1, 2, 3... of a table read from the client
// into lists.
func luaLists(value any) any {
	switch value := value.(type) {
	case []any:
		for i := range value {
			value[i] = luaLists(value[i])
		}
		return value
	case map[string]any:
		list := make([]any, len(value))
		for i := range list {
			entry, ok := value[strconv.Itoa(i+1)]
			if !ok {
				return value
			}
			list[i] = luaLists(entry)
		}
		return list
	}
	return value
}
