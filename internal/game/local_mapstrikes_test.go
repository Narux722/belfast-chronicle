//go:build !core

package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestLocal_Map_AttackAirOfEngine: with map_strikes.json off the airstrike takes
// the engine's 5 %. It took nothing.
func TestLocal_Map_AttackAirOfEngine(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"map_strikes.json": text(`{"enabled": false}`)}) {
		return
	}
	group := &protobuf.GROUPINCHAPTER_P13{ShipList: []*protobuf.SHIPINCHAPTER_P13{{Id: proto.Uint32(1), HpRant: proto.Uint32(fullHP)}}}
	airStrike(group, opReply(nil))
	if hp := group.ShipList[0].GetHpRant(); hp != fullHP-5*fullHP/100 {
		t.Errorf("with the option off the ship is left with %d", hp)
	}
}

// TestLocal_Map_MissileOfEngine: with map_strikes.json off the missile takes the
// engine's 10 %.
func TestLocal_Map_MissileOfEngine(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"map_strikes.json": text(`{"enabled": false}`)}) {
		return
	}
	missileOfShip(t)
}

// TestLocal_Map_MissileOfLayer: with map_strikes.json as it comes, the missile
// takes 10 % from the enemy.
func TestLocal_Map_MissileOfLayer(t *testing.T) {
	missileOfShip(t)
}
