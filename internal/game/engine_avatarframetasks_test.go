package game

// The tasks of the 87 frames (task_level, task_ship).

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openFrame opens 50321 (r04, Light-Chasing Sea of Stars: frame 35, tasks
// 1-4 of bosses and 5-9 of ships, all "Obtain").
func openFrame(t *testing.T) activityConfig {
	t.Helper()
	const act = 50321
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypePTOther || old.ConfigID != 35 {
		t.Fatalf("50321: %+v, the client says type 87 with frame 35", old)
	}
	open := old
	open.Time = gamedata.Window{Start: time.Now().Add(-day), End: time.Now().Add(20 * day)}
	activityConfigs[act] = open
	t.Cleanup(func() { activityConfigs[act] = old })
	return open
}

// tasksOfFrame is 50321's entry in SC_20201.
func tasksOfFrame(t *testing.T, game *Game, commanderID uint32) *protobuf.ACT_TASK_INIT_LIST {
	t.Helper()
	list, err := game.activityTasksList(context.Background(), game.DB.Queries, commanderID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range list.GetInfo() {
		if info.GetActId() == 50321 {
			return info
		}
	}
	t.Fatalf("SC_20201 without 50321: %v", list.GetInfo())
	return nil
}

func deliverFrame(t *testing.T, game *Game, commanderID uint32, ids ...uint32) (*protobuf.SC_20206, *connection.Client) {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleSubmitActivityTasks(client, &protobuf.CS_20205{ActId: proto.Uint32(50321), TaskIds: ids}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_20206](t, client, 20206), client
}

// progressOfFrame is the progress of a 50321 task in the SC_20202.
func progressOfFrame(msgs []proto.Message, theTask uint32) (uint32, bool) {
	for _, msg := range msgs {
		push, ok := msg.(*protobuf.SC_20202)
		if !ok {
			continue
		}
		for _, info := range push.GetInfo() {
			for _, task := range info.GetTasks() {
				if info.GetActId() == 50321 && task.GetId() == theTask {
					return task.GetProgress(), true
				}
			}
		}
	}
	return 0, false
}

// TestOracle_Frames_Tasks: the frame's tasks arrive in SC_20201 with their
// task_level/task_ship id (getTypeData); "Obtain" is met with the ship in
// the Archive and notifies with SC_20202; delivering it adds its points to
// data1 (the client adds them itself) and removes it (SC_20204), and it is
// not delivered again; an unmet one is not delivered.
func TestOracle_Frames_Tasks(t *testing.T) {
	config := openFrame(t)
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)

	info := tasksOfFrame(t, game, c.ID)
	var ids []uint32
	for _, task := range info.GetTasks() {
		ids = append(ids, task.GetId())
		if task.GetProgress() != 0 {
			t.Errorf("task %d with progress %d on a new commander", task.GetId(), task.GetProgress())
		}
	}
	if !slices.Equal(ids, []uint32{1, 2, 3, 4, 5, 6, 7, 8, 9}) || len(info.GetFinishIds()) != 0 {
		t.Fatalf("SC_20201 of 50321: tasks %v, finished %v (1-9, none)", ids, info.GetFinishIds())
	}

	// [5, 11802, 1, 800]: "Obtain" the ship of group 11802
	_, pushes := inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(118021)
		return err
	})
	if p, ok := progressOfFrame(pushes, 5); !ok || p != 1 {
		t.Errorf("SC_20202 of task 5 on getting the ship: %d, %v (1)", p, ok)
	}
	if _, ok := progressOfFrame(pushes, 6); ok {
		t.Error("SC_20202 of task 6 without its ship")
	}

	if r, _ := deliverFrame(t, game, c.ID, 6); r.GetResult() == 0 {
		t.Error("task 6 was delivered without its ship")
	}
	if r, _ := deliverFrame(t, game, c.ID, 99); r.GetResult() == 0 {
		t.Error("a task the frame does not have was delivered")
	}
	if r, _ := deliverFrame(t, game, c.ID, 5, 5); r.GetResult() == 0 {
		t.Error("5 was delivered twice in one request")
	}
	r, client := deliverFrame(t, game, c.ID, 5)
	if r.GetResult() != 0 {
		t.Fatalf("delivering 5: result %d", r.GetResult())
	}
	removed := firstOne[*protobuf.SC_20204](t, client, 20204)
	if len(removed.GetInfo()) != 1 || len(removed.GetInfo()[0].GetTasks()) != 1 || removed.GetInfo()[0].GetTasks()[0].GetId() != 5 {
		t.Errorf("SC_20204: %v (5)", removed.GetInfo())
	}
	state, err := activityState(context.Background(), game.DB.Queries, c.ID, config)
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != 800 {
		t.Errorf("data1 %d (task 5's 800)", state.Data1)
	}
	if r, _ := deliverFrame(t, game, c.ID, 5); r.GetResult() == 0 {
		t.Error("5 was delivered twice")
	}
	info = tasksOfFrame(t, game, c.ID)
	if !slices.Equal(info.GetFinishIds(), []uint32{5}) || slices.ContainsFunc(info.GetTasks(), func(task *protobuf.ACT_TASK) bool { return task.GetId() == 5 }) {
		t.Errorf("SC_20201 afterwards: tasks %v, finished %v (5 finished)", info.GetTasks(), info.GetFinishIds())
	}

	// with the frame closed, its tasks neither arrive nor are delivered
	closed := config
	closed.Time = gamedata.Window{Start: time.Now().Add(-20 * day), End: time.Now().Add(-day)}
	activityConfigs[config.ID] = closed
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(104011) // [6, 10401, 1, 600]
		return err
	})
	list, err := game.activityTasksList(context.Background(), game.DB.Queries, c.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(list.GetInfo(), func(info *protobuf.ACT_TASK_INIT_LIST) bool { return info.GetActId() == 50321 }) {
		t.Error("SC_20201 with the frame closed")
	}
	if r, _ := deliverFrame(t, game, c.ID, 6); r.GetResult() == 0 {
		t.Error("a task of the closed frame was delivered")
	}
}

// TestOracle_Frames_LimitComplete: "Fully Limit Break" (task_ship 2) is met
// with a ship of the group at its maximum star (Ship:isMaxStar), in the
// Archive; with fewer, it is not.
func TestOracle_Frames_LimitComplete(t *testing.T) {
	task := frameTask{id: 7, group: 10117, kind: frameTaskShipLimitBroken, target: 1}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	progress := func() uint32 {
		t.Helper()
		state, err := loadFrameProgress(context.Background(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := state.of(1, task)
		return p
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(101173) // star 4 of 5
		return err
	})
	if p := progress(); p != 0 {
		t.Errorf("with the ship at 4 stars of 5: %d (0)", p)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(101174) // 5 de 5
		return err
	})
	if p := progress(); p != 1 {
		t.Errorf("with the ship at its maximum star: %d (1)", p)
	}
	get := frameTask{id: 8, group: 10117, kind: frameTaskShipObtain, target: 1}
	state, _ := loadFrameProgress(context.Background(), game.DB.Queries, c.ID)
	if p, _ := state.of(1, get); p != 1 {
		t.Errorf("Obtain with the ship in the Archive: %d (1)", p)
	}
}

// TestOracle_Frames_Limit: the limit task_level asks for ("Limit Break 1",
// "Limit Break 2", "max Limit Break"; 0 none), in stars over the group's
// first template.
func TestOracle_Frames_Limit(t *testing.T) {
	// 101171-101174: stars 2 to 5 of 5
	cases := []struct {
		template, limit uint32
		cumple            bool
	}{
		{101171, 0, true}, {101171, 1, false}, {101172, 1, true}, {101172, 2, false},
		{101173, 2, true}, {101173, 3, false}, {101174, 3, true}, {101174, 1, true},
	}
	for _, tc := range cases {
		if got := frameLimitBroken(tc.template, tc.limit); got != tc.cumple {
			t.Errorf("%d with limit %d: %v (%v)", tc.template, tc.limit, got, tc.cumple)
		}
	}
}

// bossOfFrame beats 1-2's boss with the fleet (each ship's HP) and gives the
// battle's messages. Frame 35's task 1 is changed to ask for the stages' boss
// with a ship of group 10117 at its maximum limit, 3 times.
func bossOfFrame(t *testing.T, stages, templates, hp []uint32) []proto.Message {
	t.Helper()
	openFrame(t)
	frames := eventPages().frames
	old := frames[35]
	fresh := old
	fresh.TaskLevel = slices.Clone(old.TaskLevel)
	fresh.TaskLevel[0] = frameLevelTask{ID: 1, Group: 10117, LimitBreak: frameMaxLimitBreak, Chapters: stages, Target: 3, Points: 200}
	frames[35] = fresh
	t.Cleanup(func() { frames[35] = old })

	ctx := context.Background()
	game, cid, fleet := sortieOfTest(t, 102, templates, 0)
	session, _ := loadChapter(ctx, game.DB.Queries, cid)
	var target *protobuf.CHAPTERCELLINFO_P13
	for _, cell := range session.info.CellList {
		if isEnemyCell(cell) {
			target = cell
			break
		}
	}
	if target == nil {
		t.Fatal("1-2 without enemies")
	}
	setCell(target, attachBoss, session.template.bosses[0], cellFlagActive)
	session.info.MainGroupList[0].Pos = cellPos(target.GetPos().GetRow(), target.GetPos().GetColumn())
	if err := session.save(ctx, game.DB.Queries, cid); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(cid)
	if err := game.handleBeginStage(client, &protobuf.CS_40001{System: proto.Uint32(systemScenario), Data: target.ItemId, ShipIdList: fleet}); err != nil {
		t.Fatal(err)
	}
	var stats []*protobuf.STATISTICSINFO
	for i, id := range fleet {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(hp[i])})
	}
	client = fakeClient(cid)
	if err := game.handleFinishStage(client, &protobuf.CS_40003{System: proto.Uint32(systemScenario), Data: target.ItemId, Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	var msgs []proto.Message
	for _, e := range sentPackets(t, client) {
		msgs = append(msgs, e.Msg)
	}
	if r := firstOne[*protobuf.SC_40004](t, client, 40004); r.GetResult() != 0 {
		t.Fatalf("CS_40003: %d", r.GetResult())
	}
	return msgs
}

// TestOracle_Frames_Boss: "Defeat the Boss Fleet of <stages> N times with
// <limit> <ship> in your fleet. <ship> must remain afloat.": counts its
// stages' boss with a ship of the group at the limit asked for and with HP;
// without the limit, sunk or on another stage, it does not.
func TestOracle_Frames_Boss(t *testing.T) {
	if p, ok := progressOfFrame(bossOfFrame(t, []uint32{102}, []uint32{101174, 101171}, []uint32{fullHP, fullHP}), 1); !ok || p != 1 {
		t.Errorf("boss with the ship at its maximum limit afloat: %d, %v (1)", p, ok)
	}
	if p, ok := progressOfFrame(bossOfFrame(t, []uint32{102}, []uint32{101173, 101171}, []uint32{fullHP, fullHP}), 1); ok {
		t.Errorf("boss with the ship without its maximum limit: SC_20202 %d (nothing)", p)
	}
	if p, ok := progressOfFrame(bossOfFrame(t, []uint32{102}, []uint32{101174, 101171}, []uint32{0, fullHP}), 1); ok {
		t.Errorf("boss with the ship sunk: SC_20202 %d (nothing)", p)
	}
	if p, ok := progressOfFrame(bossOfFrame(t, []uint32{103}, []uint32{101174, 101171}, []uint32{fullHP, fullHP}), 1); ok {
		t.Errorf("a boss of another stage: SC_20202 %d (nothing)", p)
	}
}

// TestEngine_Frames_ClaimWithPoints: the frame is claimed when the points of
// the delivered tasks reach its target (frame 35's goes down to 800 in the test).
func TestEngine_Frames_ClaimWithPoints(t *testing.T) {
	config := openFrame(t)
	frames := eventPages().frames
	old := frames[35]
	fresh := old
	fresh.Target = 800
	frames[35] = fresh
	t.Cleanup(func() { frames[35] = old })
	official(t)

	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	claim := func() error {
		_, _, err := game.commit(t.Context(), c.ID, func(tx *Tx) error {
			_, err := tx.claimAvatarFrame(config, 1)
			return err
		})
		return err
	}
	if err := claim(); err != errPtNotReached {
		t.Errorf("without points: %v (the refusal)", err)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		_, err := tx.AddShip(118021) // [5, 11802, 1, 800]
		return err
	})
	if r, _ := deliverFrame(t, game, c.ID, 5); r.GetResult() != 0 {
		t.Fatalf("delivering 5: result %d", r.GetResult())
	}
	if err := claim(); err != nil {
		t.Errorf("with task 5's 800: %v (it is claimed)", err)
	}
}
