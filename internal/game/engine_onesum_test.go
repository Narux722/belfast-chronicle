package game

import (
	"math"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Ships_ResearchShipWeighsTheSame: what a fleet sees and dodges on a
// map counts a research ship's development, as the formation screen and the
// guild's missions do. The map read it as an enhancement and added nothing.
func TestEngine_Ships_ResearchShipWeighsTheSame(t *testing.T) {
	official(t)
	group, best := uint32(0), 0.0 // the one whose development adds the most aviation
	for id, config := range blueprintConfigs {
		if ownableShips[id*10+1].Star == 0 {
			continue
		}
		if air := blueprintAdditions(config, blueprintProgress{level: config.maxLevel(), fate: -1})["air"]; air > best || air == best && id < group {
			group, best = id, air
		}
	}
	if best < 50 {
		t.Fatalf("no research ship whose development adds aviation (%v)", best)
	}
	game, cid, fleet := sortieOfTest(t, 101, []uint32{group*10 + 1, 101171}, 0)
	inTx(t, game, cid, func(tx *Tx) error {
		ships, err := tx.ListShipsByCommander(tx.ctx, cid)
		for _, ship := range ships {
			if err == nil && shipGroup(ship.TemplateID) == group {
				err = tx.SetShipStrength(tx.ctx, db.SetShipStrengthParams{ShipID: ship.ID, AttrID: blueprintConfigs[group].maxLevel()})
			}
		}
		return err
	})
	weighed, err := weighShips(t.Context(), game.DB.Queries, cid, fleet)
	if err != nil || len(weighed) != 2 {
		t.Fatal(weighed, err)
	}
	air, dodge := 0.0, 0.0
	team := &protobuf.TEAM_INFO{ShipList: fleet}
	for _, id := range fleet {
		air, dodge = air+weighed[id].attrs[4], dodge+weighed[id].attrs[8]
	}
	on := newGroup(team, 1, cellPos(1, 1), 5)
	recon, err := readGroupRecon(t.Context(), game.DB.Queries, cid, on, nil)
	if err != nil {
		t.Fatal(err)
	}
	if recon.aviation != air {
		t.Errorf("the map counts %v of aviation and the formation screen %v (the development adds %v)", recon.aviation, air, best)
	}
	evasion, err := groupEvasion(t.Context(), game.DB.Queries, cid, on)
	if err != nil {
		t.Fatal(err)
	}
	if got := math.Pow(evasion.dodgeSums, 1.5); math.Abs(got-dodge) > 1 { // it isn't rounded ship by ship
		t.Errorf("the map counts %v of evasion and the formation screen %v", got, dodge)
	}
}

// TestEngine_Companion_LentShipOnce: the ship a companion page's mission hands
// over is the one its last reward makes permanent, not a second one. Without
// that mission done, or without the ship any more, the reward gives her.
func TestEngine_Companion_LentShipOnce(t *testing.T) {
	official(t)
	const page, lender, mission, ship = 5314, 5315, 20007, 307141 // Shinano-chan
	if npcTask(lender) != mission {
		t.Skip("the client no longer has this page")
	}
	config := openTestActivity(t, page, activityTypePTBuff)
	row := eventPages().pts[config.ConfigID]
	last := row.Target[len(row.Target)-1]
	for name, test := range map[string]struct {
		done, held bool
		ships      int
	}{"lent": {true, true, 1}, "lent and gone": {true, false, 1}, "one of her own": {false, true, 2}} {
		t.Run(name, func(t *testing.T) {
			fleet := []uint32{101171}
			if test.held {
				fleet = append(fleet, ship)
			}
			game, cid, _ := sortieOfTest(t, 101, fleet, 0)
			inTx(t, game, cid, func(tx *Tx) error {
				if test.done {
					if err := tx.FinishActivityTask(tx.ctx, db.FinishActivityTaskParams{CommanderID: cid, ActID: lender, TaskID: mission, Progress: 1}); err != nil {
						return err
					}
				}
				return tx.creditResourcePT(row.Pt, last)
			})
			if r := operate(t, game, cid, &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1), Arg1: proto.Uint32(last)}); r.GetResult() != 0 {
				t.Fatalf("the last reward answers %d", r.GetResult())
			}
			ships, err := game.DB.ListShipsByCommander(t.Context(), cid)
			if err != nil {
				t.Fatal(err)
			}
			have := 0
			for _, owned := range ships {
				if owned.TemplateID == ship {
					have++
				}
			}
			if have != test.ships {
				t.Errorf("%d of "+strconv.Itoa(ship)+" after the last reward, want %d", have, test.ships)
			}
		})
	}
}
