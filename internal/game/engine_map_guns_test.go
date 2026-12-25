package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// The coastal guns of Stars of the Shimmering Fjord and the dockyard of Ashen
// Simulacrum (chapterguns.go).

// gunStages are the event's stages and War Archives'.
var gunStages = []uint32{1200001, 1200002, 1200003, 1200004, 2200081, 2200082, 2200083, 2200084}

// TestEngine_Map_CoastalGunsStand: the four guns of each stage are on the map of a first
// clear, on the row's cells, and none in Clearing Mode; every cell one reaches is on the
// map.
func TestEngine_Map_CoastalGunsStand(t *testing.T) {
	official(t)
	for _, id := range gunStages {
		session := stageLaidOut(t, id, false)
		guns := session.landBasesOf(landBaseCoastalGun)
		if len(guns) != 4 || len(session.template.landBases) != 4 {
			t.Errorf("%d: %d guns on the map, the row has %d", id, len(guns), len(session.template.landBases))
		}
		for _, gun := range guns {
			reach := gunReach(gun)
			if len(reach) != 3 {
				t.Errorf("%d: the gun at %v reaches %v", id, gun.GetPos(), reach)
			}
		}
		if chapterLoopTemplates[id] != nil {
			if loop := stageLaidOut(t, id, true).landBasesOf(landBaseCoastalGun); len(loop) != 0 {
				t.Errorf("%d: %d guns in Clearing Mode", id, len(loop))
			}
		}
	}
	// 岸防炮 1, {-3, 0}: the three cells above it
	gun := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(5, 3), ItemType: proto.Uint32(attachLandBase), ItemId: proto.Uint32(1)}
	if got := gunReach(gun); !slices.Equal(got, [][2]uint32{{4, 3}, {3, 3}, {2, 3}}) {
		t.Errorf("a gun at 5, 3 that fires up reaches %v", got)
	}
}

// standAt puts the first fleet of a sortie on a cell, three ships, whole.
func standAt(session *chapterSession, cell [2]uint32) *protobuf.GROUPINCHAPTER_P13 {
	group := session.info.GetMainGroupList()[0]
	group.Pos = cellPos(cell[0], cell[1])
	group.ShipList = []*protobuf.SHIPINCHAPTER_P13{{Id: proto.Uint32(1)}, {Id: proto.Uint32(2)}, {Id: proto.Uint32(3)}}
	for _, ship := range group.ShipList {
		ship.HpRant = proto.Uint32(fullHP)
	}
	return group
}

// TestEngine_Map_CoastalGunFires: a fleet that ends its move in a gun's range loses 3%
// of its HP and a step, and an enemy fleet comes out; the gun is gone once a fleet is next
// to it, after firing on one that is also in its range.
func TestEngine_Map_CoastalGunFires(t *testing.T) {
	official(t)
	for _, id := range gunStages {
		session := stageLaidOut(t, id, false)
		for _, gun := range session.landBasesOf(landBaseCoastalGun) {
			cells := gunReach(gun)
			others := map[[2]uint32]int{}
			for _, other := range session.landBasesOf(landBaseCoastalGun) {
				for _, cell := range gunReach(other) {
					others[cell]++
				}
			}
			far, near := cells[2], cells[0]
			for _, at := range [][2]uint32{far, near} {
				group := standAt(session, at)
				down, fleets := group.GetMoveStepDown(), len(session.freeCells(gridEnemy))
				reply := opReply(nil)
				session.meetLandBases(group, reply)
				shots := uint32(others[at])
				if got := group.GetMoveStepDown() - down; got != shots {
					t.Errorf("%d at %v: %d steps less, %d guns reach it", id, at, got, shots)
				}
				if hp := group.ShipList[0].GetHpRant(); hp != fullHP-shots*coastalGunDamage || reply.GetShipUpdate()[0].GetHpRant() != hp {
					t.Errorf("%d at %v: %d HP, the client told %v", id, at, hp, reply.GetShipUpdate())
				}
				if len(reply.GetAiActList()) != int(shots) || reply.GetAiActList()[0].GetTargetPos().GetRow() != at[0] {
					t.Fatalf("%d at %v: acts %v", id, at, reply.GetAiActList())
				}
				brought := fleets - len(session.freeCells(gridEnemy))
				if want := min(int(shots), fleets); len(session.template.enemies) > 0 && brought < want {
					t.Errorf("%d at %v: %d fleets came, want %d", id, at, brought, want)
				}
				if at != near {
					continue
				}
				if gun.GetItemFlag() != cellFlagDisabled || len(reply.GetFleetActList()) == 0 {
					t.Errorf("%d: the gun at %v stands with a fleet next to it: %v", id, gun.GetPos(), reply.GetFleetActList())
				}
				again := opReply(nil)
				session.meetLandBases(group, again)
				if len(again.GetAiActList()) != int(shots)-1 {
					t.Errorf("%d at %v: a destroyed gun fires: %v", id, at, again.GetAiActList())
				}
			}
			break // one gun a stage: the map changes with each
		}
	}
}

// TestEngine_Map_PathsEndUnderGuns: a path can end in a gun's range and not go through it
// (the client's paths don't, and the fleet would be drawn somewhere else).
func TestEngine_Map_PathsEndUnderGuns(t *testing.T) {
	official(t)
	for _, id := range gunStages {
		session := stageLaidOut(t, id, false)
		shelled := session.underGuns()
		for _, from := range session.template.grids {
			for _, to := range session.template.grids {
				path := session.findPath(from.row, from.column, to.row, to.column)
				for i, step := range path {
					if shelled[step] && i < len(path)-1 {
						t.Fatalf("%d: from %d, %d to %d, %d goes through %v", id, from.row, from.column, to.row, to.column, step)
					}
				}
			}
		}
	}
}

// TestEngine_Map_DockMends: a fleet on the dockyard gets 8% of its HP back, and it needs
// three turns to do it again.
func TestEngine_Map_DockMends(t *testing.T) {
	official(t)
	if chapterTemplates[1250017] == nil {
		t.Skip("the client no longer has the stage")
	}
	session := stageLaidOut(t, 1250017, false)
	docks := session.landBasesOf(landBaseDock)
	if len(docks) != 1 {
		t.Fatalf("%d dockyards on the map", len(docks))
	}
	group := standAt(session, [2]uint32{docks[0].GetPos().GetRow(), docks[0].GetPos().GetColumn()})
	if acts := session.mendInDocks(); len(acts) != 0 {
		t.Errorf("a whole fleet mended: %v", acts)
	}
	for _, ship := range group.ShipList {
		ship.HpRant = proto.Uint32(5000)
	}
	group.ShipList[1].HpRant = proto.Uint32(0)
	mended := []int{}
	for turn := range 7 {
		session.info.Round = proto.Uint32(uint32(2 * turn))
		if len(session.mendInDocks()) > 0 {
			mended = append(mended, turn)
		}
	}
	if !slices.Equal(mended, []int{0, 3, 6}) || group.ShipList[0].GetHpRant() != 5000+3*800 || group.ShipList[1].GetHpRant() != 0 {
		t.Errorf("mended at the turns %v: %v", mended, group.ShipList)
	}
}
