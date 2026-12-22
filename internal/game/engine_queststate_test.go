package game

// What the tasks and the medals count from the commander's ships moves with
// the request that changes them, whether it records a task event or not: the
// game reads their progress only from the server, so what the server leaves
// for later shows at the next login.

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// taskPushed is the progress of task id in the SC_20002 of pushes, -1 when
// none names it.
func taskPushed(pushes []proto.Message, id uint32) int {
	for _, push := range pushes {
		if msg, ok := push.(*protobuf.SC_20002); ok {
			for _, info := range msg.GetInfo() {
				if info.GetId() == id {
					return int(info.GetProgress())
				}
			}
		}
	}
	return -1
}

// startTask gives the commander task id at progress 0.
func startTask(t *testing.T, game *Game, commanderID, id uint32) {
	t.Helper()
	if _, err := game.DB.CreateTask(context.Background(), db.CreateTaskParams{CommanderID: commanderID, TaskID: id, AcceptTime: uint32(time.Now().Unix())}); err != nil {
		t.Fatal(err)
	}
}

// TestEngine_QuestState_LessonRaisesSkill: the end of a lesson that raises a
// skill moves the missions on skill levels (13866, "skill to Lv.3" of
// Laffey and two more). Ending a lesson records no task event, so they
// stayed as they were until the next request that did, or the next login.
func TestEngine_QuestState_LessonRaisesSkill(t *testing.T) {
	const task = 13866
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	ships, err := game.DB.ListShipsByCommander(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	var laffey db.Ship
	for _, ship := range ships {
		if shipGroup(ship.TemplateID) == 10117 {
			laffey = ship
		}
	}
	skill := ownableShips[laffey.TemplateID].Skills[0]
	if err := game.DB.SetShipSkillExp(ctx, db.SetShipSkillExpParams{Level: 2, Exp: 0, ShipID: laffey.ID, SkillID: skill}); err != nil {
		t.Fatal(err)
	}
	startTask(t, game, commander.ID, task)
	now := time.Now().Unix()
	if err := game.DB.AddSkillClass(ctx, db.AddSkillClassParams{
		CommanderID: commander.ID, RoomID: 1, ShipID: laffey.ID, SkillID: skill, StartTime: now - 10, FinishTime: now - 5, Exp: skillNeedExp[2],
	}); err != nil {
		t.Fatal(err)
	}
	_, pushes := inTx(t, game, commander.ID, func(tx *Tx) error {
		_, err := tx.endLesson(1, time.Now())
		return err
	})
	if got := taskPushed(pushes, task); got != 3 {
		t.Errorf("the lesson left the skill at Lv.3 and the mission's progress sent is %d", got)
	}
}

// TestEngine_QuestState_MedalsWithoutBattle: a ship that reaches 100
// affinity in the backyard counts at once for the affinity medal (Rose Vows
// Award). Only a battle, or the login, counted the medals of the archives.
func TestEngine_QuestState_MedalsWithoutBattle(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now())
	ships, err := game.DB.ListShipsByCommander(context.Background(), commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	ship := ships[0]
	ship.Intimacy = maxIntimacy
	_, pushes := inTx(t, game, commander.ID, func(tx *Tx) error { return tx.saveDormShip(ship) })
	told := false
	for _, push := range pushes {
		if msg, ok := push.(*protobuf.SC_17002); ok {
			for _, info := range msg.GetProgressList() {
				told = told || info.GetId() == medalAffinity && info.GetProgress() == 1
			}
		}
	}
	if !told {
		t.Error("a ship at 100 affinity in the backyard and the medal isn't told")
	}
	if got := progressMedal(t, game, commander.ID, medalAffinity); got != 1 {
		t.Errorf("the medal is at %d, 1 was expected", got)
	}
}
