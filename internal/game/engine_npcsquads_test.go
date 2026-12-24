package game

// The stages played with lent ships (npcsquads.go).

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// squadStage is Approaching Storm's P2 on a map of one row: npc_data, oil,
// ammo, progress and fleets are 1250031's own [AzurLaneData, the history of
// EN chapter_template]; one enemy, one ammo node and the flagship.
const squadStage = 1250031

const squadStageRow = `{
	"map": 1250022, "oil": 0, "time": 43200, "ammo_total": 5, "progress_boss": 100, "type": 1, "group_num": 1,
	"grids": [[1, 1, true, 1], [1, 2, true, 0], [1, 3, true, 6], [1, 4, true, 3], [1, 5, true, 8]],
	"expedition_id_weight_list": [[1242002, 20, 0]], "enemy_refresh": [1],
	"boss_expedition_id": [1242016], "boss_refresh": 1, "win_condition": [[1, 1]], "awards": [], "npc_data": [4]
}`

// the squad 4: Enterprise behind, Denver and Columbia ahead
var squadOfStage = []uint32{900184, 900185, 900186}

// withSquadStage puts squadStage among the chapters during the test.
func withSquadStage(t *testing.T) *chapterTemplate {
	t.Helper()
	official(t)
	var row chapterConfig
	if err := json.Unmarshal([]byte(squadStageRow), &row); err != nil {
		t.Fatal(err)
	}
	template, err := newChapterTemplate(squadStage, row)
	if err != nil {
		t.Fatal(err)
	}
	old, existed := chapterTemplates[squadStage]
	loop, looped := chapterLoopTemplates[squadStage]
	chapterTemplates[squadStage] = template
	delete(chapterLoopTemplates, squadStage)
	t.Cleanup(func() {
		delete(chapterTemplates, squadStage)
		if existed {
			chapterTemplates[squadStage] = old
		}
		if looped {
			chapterLoopTemplates[squadStage] = loop
		}
	})
	return template
}

// numberNextShip makes the next ship of the game's database take the number id.
func numberNextShip(t *testing.T, game *Game, id uint32) {
	t.Helper()
	conn := (*sql.DB)(reflect.ValueOf(game.DB).Elem().FieldByName("conn").UnsafePointer())
	if _, err := conn.Exec("UPDATE sqlite_sequence SET seq = ? WHERE name = 'ships'", id-1); err != nil {
		t.Fatal(err)
	}
}

func squadStatistics(ids []uint32) []*protobuf.STATISTICSINFO {
	var stats []*protobuf.STATISTICSINFO
	for i, id := range ids {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(fullHP - uint32(i)*1000), DamageCause: proto.Uint32(uint32(i) * 100)})
	}
	return stats
}

// TestEngine_Map_SquadTables: npc_squad_template is the client's, and the ships
// of the squads that are a whole fleet are ships of the tables that cost no oil.
func TestEngine_Map_SquadTables(t *testing.T) {
	official(t)
	if diff := differencesRows(tableEngine(t, "npc_squad_template"), tableClient(t, "npc_squad_template"), 5); len(diff) > 0 {
		t.Errorf("npc_squad_template isn't the client's: %v", diff)
	}
	fleets := map[string]int{"[4]": 3, "[5]": 3, "[6]": 4, "[7]": 4, "[1]": 0, "[]": 0, `""`: 0, "{}": 0, "[99]": 0}
	for data, size := range fleets {
		ships := stageSquad(json.RawMessage(data))
		if len(ships) != size {
			t.Errorf("npc_data %s: %d ships, not %d", data, len(ships), size)
		}
		for i, ship := range ships {
			if _, known := ownableShips[ship.TemplateID]; !known || ship.Level < 90 {
				t.Errorf("npc_data %s: %+v", data, ship)
			}
			if team := shipTeams[shipTemplateOf(ship.TemplateID).Type]; (team == teamMain) != (i == 0) {
				t.Errorf("npc_data %s: ship %d is of the %s", data, i, team)
			}
		}
		byID := squadShips{}
		for _, ship := range ships {
			byID[ship.ID] = ship
		}
		if oil := battleStartOil(byID) + battleEndOil(byID); oil != 0 {
			t.Errorf("npc_data %s: %d oil a battle", data, oil)
		}
	}
}

// TestEngine_Map_SquadSortie: a stage with npc_data is played from one end to the
// other with the ships it lends, whatever fleet the client sends: none at all, or
// the one of its last sortie. They fight, keep their HP and are the MVP, and
// nothing of the commander's ships changes, not even of one with the number of a
// lent ship, nor does the battle's answer name any for EXP.
func TestEngine_Map_SquadSortie(t *testing.T) {
	for name, sends := range map[string]bool{"no fleet sent": false, "the last sortie's fleet": true} {
		t.Run(name, func(t *testing.T) {
			withSquadStage(t)
			ctx := context.Background()
			game := newGame(t)
			cid := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0)).ID
			var twin uint32
			inTx(t, game, cid, func(tx *Tx) error { return tx.AddResource(ResourceOil, 100) })
			numberNextShip(t, game, squadOfStage[1])
			inTx(t, game, cid, func(tx *Tx) error {
				ship, err := tx.AddShip(102051)
				twin = ship.GetId()
				return err
			})
			if twin != squadOfStage[1] {
				t.Fatalf("the ship of the dock is %d", twin)
			}
			dock := func() []db.Ship {
				t.Helper()
				ships, err := game.DB.ListShipsByCommander(ctx, cid)
				if err != nil {
					t.Fatal(err)
				}
				return ships
			}
			before, oil := dock(), resources(t, game, cid)[ResourceOil]

			fleet := &protobuf.FLEET_INFO{Id: proto.Uint32(0)}
			if sends {
				fleet.MainTeam = []*protobuf.TEAM_INFO{{Id: proto.Uint32(2), ShipList: []uint32{before[0].ID, twin}}}
				fleet.SubmarineTeam = []*protobuf.TEAM_INFO{{Id: proto.Uint32(11), ShipList: []uint32{before[0].ID}}}
			}
			client := fakeClient(cid)
			if err := game.handleTracking13101(client, &protobuf.CS_13101{Id: proto.Uint32(squadStage), Fleet: fleet}); err != nil {
				t.Fatal(err)
			}
			sortie := firstOne[*protobuf.SC_13102](t, client, 13102)
			if sortie.GetResult() != 0 {
				t.Fatalf("the sortie was refused: %d", sortie.GetResult())
			}
			groups := sortie.GetCurrentChapter().GetMainGroupList()
			members := func(group *protobuf.GROUPINCHAPTER_P13) (ids []uint32) {
				for _, ship := range group.GetShipList() {
					ids = append(ids, ship.GetId())
				}
				return ids
			}
			if len(groups) != 1 || !slices.Equal(members(groups[0]), squadOfStage) || groups[0].GetFleetId() != 1 || groups[0].GetBullet() != 5 || len(sortie.GetCurrentChapter().GetSubmarineGroupList()) != 0 || sortie.GetCurrentChapter().GetInitShipCount() != 3 {
				t.Fatalf("the fleets on the map: %v", sortie.GetCurrentChapter())
			}

			battle := func(at uint32) *protobuf.SC_40004 {
				t.Helper()
				if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opMove), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(1), ActArg_2: proto.Uint32(at)}); r.GetResult() != 0 {
					t.Fatalf("the move to %d was refused", at)
				}
				enemy := sortieNow(t, game, cid).enemyAt(1, at)
				if enemy == nil {
					t.Fatalf("no enemy on %d", at)
				}
				client := fakeClient(cid)
				if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: enemy.ItemId, ShipIdList: squadOfStage}); err != nil {
					t.Fatal(err)
				}
				if r := firstOne[*protobuf.SC_40002](t, client, 40002); r.GetResult() != 0 {
					t.Fatalf("the battle on %d was refused: %d", at, r.GetResult())
				}
				client = fakeClient(cid)
				if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: enemy.ItemId, Score: proto.Uint32(scoreS), Statistics: squadStatistics(squadOfStage)}); err != nil {
					t.Fatal(err)
				}
				reply := firstOne[*protobuf.SC_40004](t, client, 40004)
				client = fakeClient(cid)
				if err := game.handleChapterBattleResult(client, &protobuf.CS_13106{}); err != nil {
					t.Fatal(err)
				}
				return reply
			}
			reply := battle(3)
			if reply.GetResult() != 0 || len(reply.GetShipExpList()) != 0 || reply.GetMvp() != squadOfStage[2] {
				t.Errorf("the battle: %v", reply)
			}
			if three := battleExpOfFleet(3); three > 0 && reply.GetPlayerExp() == 0 {
				t.Error("no EXP for the commander")
			}
			// a login in the middle of it: the same fleet, as the battle left it
			current, err := currentChapter(ctx, game.DB.Queries, cid)
			if err != nil {
				t.Fatal(err)
			}
			group := current.GetCurrentChapter().GetMainGroupList()[0]
			for i, ship := range group.GetShipList() {
				if ship.GetId() != squadOfStage[i] || ship.GetHpRant() != fullHP-uint32(i)*1000 {
					t.Errorf("after the battle: %v", ship)
				}
			}
			if group.GetBullet() != 4 {
				t.Errorf("%d ammo after a battle", group.GetBullet())
			}
			// its supplies, up to the fleet's own total
			if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opMove), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(1), ActArg_2: proto.Uint32(4)}); r.GetResult() != 0 {
				t.Fatal("the move to the ammo was refused")
			}
			if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opSupply), GroupId: proto.Uint32(1)}); r.GetResult() != 0 {
				t.Fatal("the ammo was refused")
			}
			if bullet := sortieNow(t, game, cid).info.GetMainGroupList()[0].GetBullet(); bullet != 5 {
				t.Errorf("%d ammo after the supplies", bullet)
			}
			if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRepair), GroupId: proto.Uint32(1), ActArg_1: proto.Uint32(squadOfStage[2])}); r.GetResult() != 0 {
				t.Error("the repair of a lent ship was refused")
			}
			// the ship of the dock with a lent one's number isn't on the map
			if in, err := shipsInChapter(ctx, game.DB.Queries, cid); err != nil || len(in) != 0 {
				t.Errorf("ships of the dock on the map: %v, %v", in, err)
			}
			if busy, err := busyShips(ctx, game.DB.Queries, cid); err != nil || busy[twin] {
				t.Errorf("the ship of the dock is busy: %v, %v", busy, err)
			}

			if reply = battle(5); reply.GetResult() != 0 || len(reply.GetShipExpList()) != 0 {
				t.Errorf("the flagship's battle: %v", reply)
			}
			if r := operation(t, game, cid, &protobuf.CS_13103{Act: proto.Uint32(opRetreat)}); r.GetResult() != 0 {
				t.Fatal("the end of the sortie was refused")
			}
			if progress, err := chapterProgress(ctx, game.DB.Queries, cid, squadStage); err != nil || progress.Progress != 100 {
				t.Errorf("the stage isn't cleared: %+v, %v", progress, err)
			}
			if after := dock(); !slices.Equal(before, after) {
				t.Errorf("the commander's ships changed:\n%+v\n%+v", before, after)
			}
			if left := resources(t, game, cid)[ResourceOil]; left != oil {
				t.Errorf("%d oil spent", oil-left)
			}
		})
	}
}

// TestEngine_Map_SquadDeployed: what the stars ask of the ships deployed is
// answered with the lent ones, and a sortie of the commander's own ships, left
// halfway in a stage that lends them, goes on with those.
func TestEngine_Map_SquadDeployed(t *testing.T) {
	template := withSquadStage(t)
	ctx := context.Background()
	game := newGame(t)
	cid := newTestCommander(t, game.DB, date(2026, 12, 2, 12, 0)).ID
	session := &chapterSession{template: template}
	session.info = newChapter(template, mainFleets(template.squadTeams()), 0)
	types, err := session.deployedShipTypes(ctx, game.DB.Queries, cid)
	if err != nil || !slices.Equal(types, []uint32{7, 2, 2}) { // a carrier and two light cruisers
		t.Errorf("the types of the lent ships: %v, %v", types, err)
	}
	own := &chapterSession{template: template}
	own.info = newChapter(template, mainFleets([]*protobuf.TEAM_INFO{{Id: proto.Uint32(1), ShipList: []uint32{1, 2}}}), 0)
	if squad := own.squadShips(); len(squad) != 0 {
		t.Errorf("lent ships in a sortie of the commander's: %v", squad)
	}
	if ids := own.squadShips().own([]uint32{1, 2}); len(ids) != 2 {
		t.Errorf("the commander's ships: %v", ids)
	}
	if squad := (*chapterSession)(nil).squadShips(); squad != nil {
		t.Errorf("lent ships without a sortie: %v", squad)
	}
}
