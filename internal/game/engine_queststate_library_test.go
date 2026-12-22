package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
)

// TestEngine_QuestState_ShipRegistered: a ship given moves the research
// ships' "Register N ships in your Library" tasks (60011, Royal Navy
// vanguard), which only the login counted.
func TestEngine_QuestState_ShipRegistered(t *testing.T) {
	const task, javelin = 60011, 201211
	if taskConfigs[task].SubType != TaskSubShipGroups {
		t.Fatalf("task %d is of sub type %d", task, taskConfigs[task].SubType)
	}
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	startTask(t, game, commander.ID, task)
	give := func() []proto.Message {
		_, pushes := inTx(t, game, commander.ID, func(tx *Tx) error {
			return tx.grantDrops(configDrops([][]uint32{{dropTypeShip, javelin, 1}}))
		})
		return pushes
	}
	if got := taskPushed(give(), task); got != 1 {
		t.Errorf("the first one: progress sent %d, 1 was expected", got)
	}
	// a second copy registers nothing
	if got := taskPushed(give(), task); got != -1 {
		t.Errorf("a second copy: progress sent %d, none was expected", got)
	}
}
