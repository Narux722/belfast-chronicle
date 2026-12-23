package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// sirenZone is a commander's fleet standing on an enemy of an Operation Siren
// zone, stored as the server does.
type sirenZone struct {
	t      *testing.T
	game   *Game
	client *connection.Client
	enemy  uint32
	zone   uint32
	ships  []uint32
}

// newSirenZone puts a new commander's ship, at level level, on enemy in a
// zone of that template.
func newSirenZone(t *testing.T, template, enemy, level uint32) *sirenZone {
	t.Helper()
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	if err := game.DB.Queries.SetCommanderExp(ctx, db.SetCommanderExpParams{Level: level, Exp: 0, ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	owned, err := game.DB.ListShipsByCommander(ctx, c.ID)
	if err != nil || len(owned) == 0 {
		t.Fatal(owned, err)
	}
	z := &sirenZone{t: t, game: game, client: fakeClient(c.ID), enemy: enemy, zone: 1, ships: []uint32{owned[0].ID}}
	z.save(&worldMap{RandomID: z.zone, TemplateID: template, Attachments: []*worldAttachment{newWorldEnemy(enemy, 3, 4)}})
	return z
}

// save stores the zone's map, with the world's fleet on the enemy.
func (z *sirenZone) save(m *worldMap) {
	z.t.Helper()
	ctx := context.Background()
	err := z.game.tx(ctx, z.client, func(tx *Tx) error {
		if err := tx.saveWorldMap(m); err != nil {
			return err
		}
		return tx.saveWorldState(&worldState{
			ActivateTime: 1, MapID: z.zone, Maps: []worldMapID{{RandomID: z.zone, TemplateID: m.TemplateID}},
			Fleets: []*worldFleet{{ID: 1, Row: 3, Column: 4, Ships: []worldShip{{ID: z.ships[0], HPRant: fullHP}}}},
		})
	})
	if err != nil {
		z.t.Fatal(err)
	}
}

// fight sends the battle's result with the enemy left at hp (1/10000), and
// returns its answer and the zone's cell as told after it. The morale damage
// of a loss is taken away, to fight again.
func (z *sirenZone) fight(score, hp uint32) (*protobuf.SC_40004, *protobuf.WORLDITEMINFO) {
	z.t.Helper()
	z.client = fakeClient(z.client.CommanderID) // what it is told now, alone
	if err := z.game.finishWorld(z.client, &protobuf.CS_40003{
		System: proto.Uint32(systemWorld), Data: proto.Uint32(z.enemy), Score: proto.Uint32(score), BossHp: proto.Uint32(hp),
		Statistics: []*protobuf.STATISTICSINFO{{ShipId: proto.Uint32(z.ships[0]), HpRest: proto.Uint32(fullHP)}},
	}); err != nil {
		z.t.Fatal(err)
	}
	var reply *protobuf.SC_40004
	var item *protobuf.WORLDITEMINFO
	for _, one := range sentPackets(z.t, z.client) {
		switch msg := one.Msg.(type) {
		case *protobuf.SC_40004:
			reply = msg
		case *protobuf.SC_33105:
			for _, info := range msg.GetPosList()[0].GetItemList() {
				if info.GetItemId() == z.enemy {
					item = info
				}
			}
		}
	}
	if reply == nil {
		z.t.Fatal("no answer to the battle")
	}
	ctx := context.Background()
	if err := z.game.tx(ctx, z.client, func(tx *Tx) error {
		state, err := tx.worldState(time.Now())
		if err != nil {
			return err
		}
		state.Fleets[0].Damage = 0
		return tx.saveWorldState(state)
	}); err != nil {
		z.t.Fatal(err)
	}
	return reply, item
}

// zoneOfLevel is the first zone template of an expedition_level.
func zoneOfLevel(t *testing.T, level uint32) uint32 {
	t.Helper()
	found := uint32(0)
	for id, zone := range worldTemplates {
		if zone.ExpeditionLevel == level && (found == 0 || id < found) {
			found = id
		}
	}
	if found == 0 {
		t.Fatalf("no zone of level %d", level)
	}
	return found
}
