//go:build !core

package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestLocal_Mapa_AtaqueAereoSinDano: con map_strikes.json apagado el ataque
// aéreo no saca vida.
func TestLocal_Mapa_AtaqueAereoSinDano(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"map_strikes.json": texto(`{"enabled": false}`)}) {
		return
	}
	group := &protobuf.GROUPINCHAPTER_P13{ShipList: []*protobuf.SHIPINCHAPTER_P13{{Id: proto.Uint32(1), HpRant: proto.Uint32(fullHP)}}}
	reply := opReply(nil)
	airStrike(group, reply)
	if len(reply.GetShipUpdate()) != 0 || group.ShipList[0].GetHpRant() != fullHP {
		t.Errorf("con la opción apagada: %v", reply.GetShipUpdate())
	}
}

// TestLocal_Mapa_MisilSinDano: con map_strikes.json apagado el misil explota
// sin sacarle vida a nadie, como antes.
func TestLocal_Mapa_MisilSinDano(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"map_strikes.json": texto(`{"enabled": false}`)}) {
		return
	}
	game, cid, enemigo, _ := salidaConMisil(t)
	if r := misil(t, game, cid, enemigo); r.GetResult() != 0 || len(r.GetAiActList()[0].GetMapUpdate()) != 0 {
		t.Errorf("con la opción apagada: result %d, %v", r.GetResult(), r.GetAiActList())
	}
}

// TestLocal_Mapa_MisilDeLaCapa: con map_strikes.json como viene, el misil le
// saca al enemigo el 10 %.
func TestLocal_Mapa_MisilDeLaCapa(t *testing.T) {
	misilDeLaNave(t)
}
