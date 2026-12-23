package game

import (
	"context"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
)

// TestEngine_SecretaryStory_OnlyHerCopy: from the third step on, a ship's story
// (Zuikaku's, 5053 to 5057) counts only the copy that is a secretary: another
// one at level 100, with 100 affinity and all her limit breaks does nothing
// until she takes the place, and then what she reached counts at once.
func TestEngine_SecretaryStory_OnlyHerCopy(t *testing.T) {
	official(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	const newOne, broken = 307061, 307064
	var secretary, other uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		first, err := tx.AddShip(newOne)
		if err != nil {
			return err
		}
		second, err := tx.AddShip(broken)
		if err != nil {
			return err
		}
		secretary, other = first.GetId(), second.GetId()
		return tx.UpdateShipBattleState(tx.ctx, db.UpdateShipBattleStateParams{ID: other, CommanderID: c.ID, Level: 100, Intimacy: 10000})
	})
	asSecretary := func(ship uint32) {
		inTx(t, game, c.ID, func(tx *Tx) error {
			if err := tx.DeleteSecretaries(tx.ctx, c.ID); err != nil {
				return err
			}
			return tx.SetSecretary(tx.ctx, db.SetSecretaryParams{CommanderID: c.ID, Position: 1, ShipID: ship})
		})
	}
	reached := func(task uint32) bool {
		value, ok, err := newQuestState(context.Background(), game.DB.Queries, c.ID).progress(taskConfigs[task])
		if err != nil || !ok {
			t.Fatalf("%d: %v %v", task, ok, err)
		}
		return value >= taskConfigs[task].TargetNum
	}
	steps := []uint32{5055, 5056, 5057}
	asSecretary(secretary)
	for _, task := range steps {
		if reached(task) {
			t.Errorf("%d done by a copy that isn't the secretary", task)
		}
	}
	asSecretary(other)
	for _, task := range steps {
		if !reached(task) {
			t.Errorf("%d not done by the secretary", task)
		}
	}
	// the wins: with her in the fleet, in a sortie that spends oil
	const wins = 5053
	win := func(ship, oil uint32) uint32 {
		row, err := game.DB.GetShip(context.Background(), db.GetShipParams{ID: ship, CommanderID: c.ID})
		if err != nil {
			t.Fatal(err)
		}
		inTx(t, game, c.ID, func(tx *Tx) error {
			storied, err := storyShips(tx.ctx, tx.Queries, c.ID, oil)
			if err != nil {
				return err
			}
			tx.event(questShipWins(map[uint32]db.Ship{ship: row}, storied)...)
			return nil
		})
		task, err := game.DB.GetTask(context.Background(), db.GetTaskParams{CommanderID: c.ID, TaskID: wins})
		if err != nil {
			t.Fatal(err)
		}
		return task.Progress
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := acceptTasks(tx.ctx, tx.Queries, c.ID, []uint32{wins}, 1)
		return err
	})
	if got := win(secretary, 10); got != 0 {
		t.Errorf("a win of a copy that isn't the secretary: %d", got)
	}
	if got := win(other, 0); got != 0 {
		t.Errorf("a win that spent no oil: %d", got)
	}
	if got := win(other, 10); got != 1 {
		t.Errorf("a win with the secretary: %d", got)
	}
}
