package game

// The rotations' missions that stayed at 0 (Uncharted Summer's camp, Reverse
// Pac-Man, a gear's and a board's, a list 18's hidden task) and the Shinobi
// Teachings left in the bag.

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// progressPushed is the progress an SC_20002 or an SC_20202 of what the
// client has to send gives for the mission (false if absent).
func progressPushed(t *testing.T, client *connection.Client, task uint32) (uint32, bool) {
	t.Helper()
	for _, e := range sentPackets(t, client) {
		switch msg := e.Msg.(type) {
		case *protobuf.SC_20002:
			for _, info := range msg.GetInfo() {
				if info.GetId() == task {
					return info.GetProgress(), true
				}
			}
		case *protobuf.SC_20202:
			for _, list := range msg.GetInfo() {
				for _, info := range list.GetTasks() {
					if info.GetId() == task {
						return info.GetProgress(), true
					}
				}
			}
		}
	}
	return 0, false
}

// TestEngine_PacmanMissions: "Recruit N companions" (434) are the hired
// roles and "Clear any N stages" (436), the list's levels passed; passing a
// level pushes them.
func TestEngine_PacmanMissions(t *testing.T) {
	page := openTestActivity(t, 51131, activityTypeReversePacman)
	openTasks(t, 51133)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error {
		for papel, affection := range map[uint32]uint32{1: 5, 2: 1} {
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, page.ID, pacmanFavorabilityList, papel, affection); err != nil {
				return err
			}
		}
		for level, theTime := range map[uint32]uint32{1: 30, 3: 40, 21: 50} {
			if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, page.ID, pacmanStageList, level, theTime); err != nil {
				return err
			}
		}
		return nil
	})
	for task, want := range map[uint32]uint32{27601: 2, 27580: 1, 27581: 1, 27582: 0, 27605: 3} {
		if got := progressOf(t, game, c.ID, task); got != want {
			t.Errorf("mission %d: %d, expected %d", task, got, want)
		}
	}
	client := fakeClient(c.ID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(page.ID), Cmd: proto.Uint32(3), Arg1: proto.Uint32(5), Arg2: proto.Uint32(60)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_11203](t, client, 11203); r.GetResult() != 0 {
		t.Fatalf("passing level 5: result %d", r.GetResult())
	}
	if got, ok := progressPushed(t, client, 27582); !ok || got != 1 {
		t.Errorf("27582 (Stage-5 or 6) after passing 5: pushed %v, progress %d", ok, got)
	}
}

// TestEngine_GearAndLaps: "Upgrade the Goldburn equipment to +10" (1060,
// 18982: templates +10 to +13) is having that piece; "Complete 5 laps in
// Yume's Journey" (109, 18984), the open board's laps.
func TestEngine_GearAndLaps(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddEquipment(89409, 1) }) // +9
	if got := progressOf(t, game, c.ID, 18982); got != 0 {
		t.Errorf("18982 with Goldburn +9: %d", got)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddEquipment(89410, 1) }) // +10
	if got := progressOf(t, game, c.ID, 18982); got != 1 {
		t.Errorf("18982 with Goldburn +10: %d, expected 1", got)
	}
	board := openTestActivity(t, 4933, activityTypeMonopoly)
	if got := progressOf(t, game, c.ID, 18984); got != 0 {
		t.Errorf("18984 with the board just opened: %d", got)
	}
	if err := game.DB.SaveActivity(context.Background(), db.SaveActivityParams{CommanderID: c.ID, ActivityID: board.ID, Data1List: []uint32{0, 12, 6}}); err != nil {
		t.Fatal(err)
	}
	if got := progressOf(t, game, c.ID, 18984); got != 5 {
		t.Errorf("18984 on lap 6 (five complete): %d, expected 5", got)
	}
}

// TestEngine_HiddenTaskOfTheList: hidden task 27033 (sub 90, "those of
// target_id claimed") of the 9th anniversary's list 18 (50610) counts the
// claimed 27032, and the claim pushes it.
func TestEngine_HiddenTaskOfTheList(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{27032, 27033}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	if got := progressOf(t, game, c.ID, 27033); got != 0 {
		t.Errorf("27033 with 27032 unclaimed: %d", got)
	}
	if err := game.DB.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: 1, CommanderID: c.ID, TaskID: 27032}); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(c.ID)
	if err := game.handleSubmitTask(client, &protobuf.CS_20005{Id: proto.Uint32(27032)}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_20006](t, client, 20006); r.GetResult() != 0 {
		t.Fatalf("claiming 27032: result %d", r.GetResult())
	}
	if got, ok := progressPushed(t, client, 27033); !ok || got != 1 {
		t.Errorf("27033 after claiming 27032: pushed %v, progress %d", ok, got)
	}
	if _, ok, err := game.taskClaim(ctx, c.ID, 27033); err != nil || !ok {
		t.Errorf("27033 cannot be claimed (%v)", err)
	}
}

// TestEngine_DojoNinja_TeachingsInBag: the Teachings the missions paid as an
// item before train.go move on login to where the dojo reads them: the
// virtual item with the dojo closed and its data1 with the dojo open; the
// second time nothing is left to move.
func TestEngine_DojoNinja_TeachingsInBag(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	const teachings = 59507
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.Queries.AddItem(tx.ctx, db.AddItemParams{CommanderID: tx.commanderID, ItemID: teachings, Count: 300})
	})
	convert := func() uint32 {
		var moved uint32
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			moved, err = tx.convertTrainItems(time.Now())
			return err
		})
		return moved
	}
	inBag := func() uint32 {
		items, err := game.DB.ListItems(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range items {
			if row.ItemID == teachings {
				return row.Count
			}
		}
		return 0
	}
	virtual := func() uint32 {
		n, _ := game.DB.GetVirtualItem(ctx, db.GetVirtualItemParams{CommanderID: c.ID, ItemID: teachings})
		return n
	}
	if _, open := openActivity(5099, time.Now()); open {
		t.Fatal("dojo 5099 is open in the test data: the first part does not test the closed dojo")
	}
	if n := convert(); n != 300 || inBag() != 0 || virtual() != 300 {
		t.Errorf("dojo closed: moved %d, bag %d, virtual %d; expected 300, 0, 300", n, inBag(), virtual())
	}
	if n := convert(); n != 0 {
		t.Errorf("second round with the dojo closed: %d moved", n)
	}
	dojo := openTestActivity(t, 5099, activityTypeTrain)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.Queries.AddItem(tx.ctx, db.AddItemParams{CommanderID: tx.commanderID, ItemID: teachings, Count: 50})
	})
	if n := convert(); n != 350 || inBag() != 0 || virtual() != 0 {
		t.Errorf("dojo open: moved %d, bag %d, virtual %d; expected 350, 0, 0", n, inBag(), virtual())
	}
	if got := stateOf(t, game, c.ID, dojo).Data1; got != 350 {
		t.Errorf("the dojo's data1: %d, expected 350", got)
	}
	if n := convert(); n != 0 {
		t.Errorf("second round with the dojo open: %d moved", n)
	}
}

// TestEngine_FeverDOA: in the DOA event's maps (model 11 chapters) the
// battle that fills the gauge (doa_fever_count, 4 wins) puts the Fever buff
// (8761) in buff_list with SC_13105, and each win with the buff counts for
// "Win 60 battles while in Fever Mode" (sub_type 13, 25408).
func TestEngine_FeverDOA(t *testing.T) {
	const chapter, fever = 2020001, 8761
	template := chapterTemplates[chapter]
	if template == nil {
		t.Fatalf("no chapter %d", chapter)
	}
	info := newChapter(template, sortieFleets{}, uint32(time.Now().Unix()))
	info.KillCount = proto.Uint32(3)
	session := &chapterSession{template: template, info: info}
	if session.startFever() || len(buffWinEvents(session)) != 0 {
		t.Fatalf("with 3 wins there is already Fever: %v", info.GetBuffList())
	}
	if campaign := (&chapterSession{template: chapterTemplates[101], info: &protobuf.CURRENTCHAPTERINFO{KillCount: proto.Uint32(9)}}); campaign.startFever() {
		t.Error("a campaign chapter went into Fever")
	}

	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	ctx := context.Background()
	info.KillCount = proto.Uint32(4)
	if err := session.save(ctx, game.DB.Queries, c.ID); err != nil {
		t.Fatal(err)
	}
	client := fakeClient(c.ID)
	if err := game.handleChapterBattleResult(client, &protobuf.CS_13106{}); err != nil {
		t.Fatal(err)
	}
	if r := firstOne[*protobuf.SC_13105](t, client, 13105); !slices.Contains(r.GetBuffList(), fever) {
		t.Fatalf("SC_13105 with 4 wins: buff_list %v, expected %d", r.GetBuffList(), fever)
	}
	saved, err := loadChapter(ctx, game.DB.Queries, c.ID)
	if err != nil || saved == nil || !slices.Contains(saved.info.GetBuffList(), fever) {
		t.Fatalf("the saved chapter does not have the buff (%v)", err)
	}
	if saved.startFever() {
		t.Error("the buff was added twice")
	}

	if _, err := acceptTasks(ctx, game.DB.Queries, c.ID, []uint32{25408}, uint32(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		tx.event(buffWinEvents(saved)...)
		return nil
	})
	task, err := game.DB.GetTask(ctx, db.GetTaskParams{CommanderID: c.ID, TaskID: 25408})
	if err != nil {
		t.Fatal(err)
	}
	if task.Progress != 1 {
		t.Errorf("25408 after a win in Fever: %d, expected 1", task.Progress)
	}
}
