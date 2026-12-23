package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Siren_RepairShipHeals: securing a zone with a repair ship in any
// fleet gives 10 % of their HP back to the ships of all of them, the submarines
// aside, up to the full; without one nothing heals. The client asks for the
// events' effects one by one, by itself.
func TestEngine_Siren_RepairShipHeals(t *testing.T) {
	official(t)
	const zone = 22
	template := worldRandomMaps[zone].Templates[0][0]
	var at [2]uint32
	for _, c := range worldTemplates[template].Grids {
		if worldTemplates[template].isWalkable(c.Row, c.Column) {
			at = [2]uint32{c.Row, c.Column}
			break
		}
	}
	var repairShip, other uint32
	for id, ship := range ownableShips {
		if ship.Type == 12 && (repairShip == 0 || id < repairShip) {
			repairShip = id
		}
		if ship.Type == 1 && (other == 0 || id < other) {
			other = id
		}
	}
	if repairShip == 0 || other == 0 {
		t.Fatal("no ships of those types")
	}
	for _, with := range []bool{true, false} {
		game := newGame(t)
		commander := newTestCommander(t, game.DB, time.Now())
		inTx(t, game, commander.ID, func(tx *Tx) error {
			var ids []uint32
			for _, id := range []uint32{other, other, repairShip} {
				ship, err := tx.AddShip(id)
				if err != nil {
					return err
				}
				ids = append(ids, ship.GetId())
			}
			if !with {
				ids[2] = ids[1]
			}
			first := &worldFleet{ID: 1, Row: at[0], Column: at[1], Ships: []worldShip{{ID: ids[0], HPRant: 5000}}}
			second := &worldFleet{ID: 2, Ships: []worldShip{{ID: ids[1], HPRant: 9500}, {ID: ids[2], HPRant: 100}}}
			submarines := &worldFleet{ID: 3, Submarine: true, Ships: []worldShip{{ID: 99, HPRant: 100}}}
			state := &worldState{Count: worldCountInfo{Progress: 200}, Fleets: []*worldFleet{first, second, submarines}}
			m := &worldMap{RandomID: zone, TemplateID: template}
			op := &worldOp{tx: tx, now: time.Now(), state: state, m: m, fleet: first, reply: &protobuf.SC_33104{}, rng: worldRand(1)}
			if err := op.pressing(zone); err != nil {
				return err
			}
			for range 20 {
				ev := m.cellEvent(at)
				if ev == nil || ev.ID != 200 && ev.ID != 201 {
					break
				}
				if worldEffects[ev.Effects[0]].AutoActivate == 0 {
					t.Errorf("the client wouldn't ask for effect %d by itself", ev.Effects[0])
				}
				if err := op.event(at, 0); err != nil {
					return err
				}
			}
			for _, a := range m.Attachments {
				if a.ID == 200 || a.ID == 201 {
					t.Errorf("event %d is left on the map", a.ID)
				}
			}
			want := [3]uint32{5000, 9500, 100}
			if with {
				want = [3]uint32{6000, 10000, 1100}
			}
			if got := [3]uint32{first.Ships[0].HPRant, second.Ships[0].HPRant, second.Ships[1].HPRant}; got != want {
				t.Errorf("with a repair ship %v: HP %v, want %v", with, got, want)
			}
			if submarines.Ships[0].HPRant != 100 {
				t.Errorf("the submarines are at %d", submarines.Ships[0].HPRant)
			}
			return nil
		})
	}
}
