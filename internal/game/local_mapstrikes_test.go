//go:build !core

package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestLocal_Map_AttackAirWithoutDamage: with map_strikes.json off the
// airstrike takes no HP.
func TestLocal_Map_AttackAirWithoutDamage(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"map_strikes.json": text(`{"enabled": false}`)}) {
		return
	}
	group := &protobuf.GROUPINCHAPTER_P13{ShipList: []*protobuf.SHIPINCHAPTER_P13{{Id: proto.Uint32(1), HpRant: proto.Uint32(fullHP)}}}
	reply := opReply(nil)
	airStrike(group, reply)
	if len(reply.GetShipUpdate()) != 0 || group.ShipList[0].GetHpRant() != fullHP {
		t.Errorf("with the option off: %v", reply.GetShipUpdate())
	}
}

// TestLocal_Map_MissileWithoutDamage: with map_strikes.json off the missile
// explodes without taking HP from anyone, as before.
func TestLocal_Map_MissileWithoutDamage(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"map_strikes.json": text(`{"enabled": false}`)}) {
		return
	}
	game, cid, enemy, _ := sortieWithMissile(t)
	if r := missile(t, game, cid, enemy); r.GetResult() != 0 || len(r.GetAiActList()[0].GetMapUpdate()) != 0 {
		t.Errorf("with the option off: result %d, %v", r.GetResult(), r.GetAiActList())
	}
}

// TestLocal_Map_MissileOfLayer: with map_strikes.json as it comes, the missile
// takes 10 % from the enemy.
func TestLocal_Map_MissileOfLayer(t *testing.T) {
	missileOfShip(t)
}
