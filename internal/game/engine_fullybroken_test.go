package game

// The secretaries' stories (task_data_template type 5) ask for their ship
// fully limit broken in their sixth step, sub_type 35.

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// Zuikaku's story: 5056 "Fully Limit Break Zuikaku" leads to 5057.
const (
	zuikakuStoryBreak = 5056
	zuikakuStoryNext  = 5057
	zuikakuGroup      = 30706
)

// limitBreakShip limit breaks a ship the way the dock asks for it, with the
// level, the materials and the coins its breakout wants.
func limitBreakShip(t *testing.T, game *Game, commanderID uint32, ship db.Ship) []sentOne {
	t.Helper()
	breakout := breakouts[ship.TemplateID]
	var materials []uint32
	inTx(t, game, commanderID, func(tx *Tx) error {
		if err := tx.UpdateShipGrowth(tx.ctx, db.UpdateShipGrowthParams{
			TemplateID: ship.TemplateID, Level: breakout.Level, MaxLevel: max(ship.MaxLevel, breakout.Level), ID: ship.ID, CommanderID: commanderID,
		}); err != nil {
			return err
		}
		for range breakout.UseCharNum {
			material, err := tx.AddShip(shipGroup(ship.TemplateID)*10 + 1)
			if err != nil {
				return err
			}
			materials = append(materials, material.GetId())
		}
		for _, item := range breakout.UseItem {
			if err := tx.AddItem(item[0], item[1]); err != nil {
				return err
			}
		}
		return tx.AddResource(ResourceGold, breakout.UseGold)
	})
	client := fakeClient(commanderID)
	if err := game.handleUpgradeStar(client, &protobuf.CS_12027{ShipId: proto.Uint32(ship.ID), MaterialIdList: materials}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_12028](t, client, 12028); got.GetResult() != 0 {
		t.Fatalf("limit breaking %d: result %d", ship.TemplateID, got.GetResult())
	}
	return sentPackets(t, client)
}

// loginProgress is a task's progress in the login's list, -1 when it isn't
// there.
func loginProgress(t *testing.T, game *Game, commanderID, id uint32) int {
	t.Helper()
	list, err := taskList(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range list.GetInfo() {
		if task.GetId() == id {
			return int(task.GetProgress())
		}
	}
	return -1
}

// asSecretary leaves a ship as the commander's only secretary.
func asSecretary(tx *Tx, ship uint32) error {
	if err := tx.DeleteSecretaries(tx.ctx, tx.commanderID); err != nil {
		return err
	}
	return tx.SetSecretary(tx.ctx, db.SetSecretaryParams{CommanderID: tx.commanderID, Position: 1, ShipID: ship})
}

// TestEngine_FullyBroken_MovesWithTheLimitBreak: the last limit break of the
// secretary moves her story with the game open, and not the one before it. The
// story then goes on to its next step.
func TestEngine_FullyBroken_MovesWithTheLimitBreak(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	startTask(t, game, c.ID, zuikakuStoryBreak)
	var ship db.Ship
	inTx(t, game, c.ID, func(tx *Tx) error {
		added, err := tx.AddShip(zuikakuGroup*10 + 2)
		if err != nil {
			return err
		}
		if ship, err = tx.GetShip(tx.ctx, db.GetShipParams{ID: added.GetId(), CommanderID: c.ID}); err != nil {
			return err
		}
		return asSecretary(tx, ship.ID)
	})
	for _, step := range []struct {
		template uint32
		want     int // the progress pushed, -1 for none
	}{{zuikakuGroup*10 + 3, -1}, {zuikakuGroup*10 + 4, 1}} {
		var pushes []proto.Message
		for _, sent := range limitBreakShip(t, game, c.ID, ship) {
			pushes = append(pushes, sent.Msg)
		}
		var err error
		if ship, err = game.DB.GetShip(context.Background(), db.GetShipParams{ID: ship.ID, CommanderID: c.ID}); err != nil {
			t.Fatal(err)
		}
		if ship.TemplateID != step.template {
			t.Fatalf("the ship is %d, %d was expected", ship.TemplateID, step.template)
		}
		if got := taskPushed(pushes, zuikakuStoryBreak); got != step.want {
			t.Errorf("limit broken to %d, the story's progress sent is %d, %d was expected", step.template, got, step.want)
		}
	}
	client := fakeClient(c.ID)
	if err := game.handleSubmitTask(client, &protobuf.CS_20005{Id: proto.Uint32(zuikakuStoryBreak)}); err != nil {
		t.Fatal(err)
	}
	if got := firstOne[*protobuf.SC_20006](t, client, 20006); got.GetResult() != 0 {
		t.Fatalf("claiming the step: result %d", got.GetResult())
	}
	if got := loginProgress(t, game, c.ID, zuikakuStoryNext); got < 0 {
		t.Errorf("the story's next step, %d, wasn't given", zuikakuStoryNext)
	}
}

// TestEngine_FullyBroken_AlreadyThere: a commander whose story stopped with
// the secretary already at her last limit break finds the step done at the
// login; so does one that gets to it with her so. Another ship at hers doesn't
// count, nor does one the archives keep but isn't the secretary.
func TestEngine_FullyBroken_AlreadyThere(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	startTask(t, game, c.ID, zuikakuStoryBreak)
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(307014) // Akagi at her last
		return err
	})
	if got := loginProgress(t, game, c.ID, zuikakuStoryBreak); got != 0 {
		t.Errorf("another ship fully limit broken: the login says %d, 0 was expected", got)
	}
	// kept from before, with no request that moves the missions: the archives'
	// entry first, then the ship
	if _, err := game.DB.AddShipGroup(ctx, db.AddShipGroupParams{CommanderID: c.ID, GroupID: zuikakuGroup, Star: ownableShips[zuikakuGroup*10+4].Star}); err != nil {
		t.Fatal(err)
	}
	if got := loginProgress(t, game, c.ID, zuikakuStoryBreak); got != 0 {
		t.Errorf("only in the archives: the login says %d, 0 was expected", got)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		added, err := tx.AddShip(zuikakuGroup*10 + 4)
		if err != nil {
			return err
		}
		return asSecretary(tx, added.GetId())
	})
	if got := loginProgress(t, game, c.ID, zuikakuStoryBreak); got != 1 {
		t.Errorf("the ship already at her last limit break: the login says %d, 1 was expected", got)
	}
	// 5096, Akagi's
	inTx(t, game, c.ID, func(tx *Tx) error {
		added, err := tx.AddShip(307014)
		if err != nil {
			return err
		}
		return asSecretary(tx, added.GetId())
	})
	added, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{5096}, uint32(time.Now().Unix()))
	if err != nil {
		t.Fatal(err)
	}
	if got := added.GetInfo()[0].GetProgress(); got != 1 {
		t.Errorf("Akagi's step given with her fully limit broken starts at %d, 1 was expected", got)
	}
}

// TestEngine_FullyBroken_EveryMission: each mission of the sub type names the
// last limit break of a ship, and is done with her there and with nothing
// less.
func TestEngine_FullyBroken_EveryMission(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	stories := 0
	for _, id := range taskIDsBySubType[taskSubFullyBroken] {
		config := taskConfigs[id]
		if config.Type == taskTypeHidden {
			stories++
		}
		for _, template := range config.target.ids {
			last := ownableShips[template]
			if last.Star < 2 || last.Star != last.StarMax {
				t.Errorf("%d names %d, which isn't a last limit break", id, template)
			}
		}
		if len(config.target.ids) == 0 || config.TargetNum != 1 {
			t.Errorf("%d: targets %v, target_num %d", id, config.target.ids, config.TargetNum)
			continue
		}
		if config.Type == taskTypeHidden {
			continue // by the secretary: TestEngine_SecretaryStory_OnlyHerCopy
		}
		group := shipGroup(config.target.ids[0])
		star := ownableShips[config.target.ids[0]].Star
		for _, step := range []struct{ star, want uint32 }{{star - 1, 0}, {star, 1}} {
			state := newQuestState(context.Background(), game.DB.Queries, c.ID)
			state.ships, state.read["ships"] = nil, true
			state.shipGroups, state.read["shipGroups"] = []db.CommanderShipGroup{{CommanderID: c.ID, GroupID: group, Star: step.star}}, true
			if got, ok, err := state.progress(config); err != nil || !ok || got != step.want {
				t.Errorf("%d with group %d at %d stars: %d (counted %v, %v), %d was expected", id, group, step.star, got, ok, err, step.want)
			}
		}
	}
	if stories < 68 {
		t.Errorf("%d secretaries' stories with the step, 68 at least were expected", stories)
	}
}
