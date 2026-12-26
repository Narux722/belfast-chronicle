//go:build !core

package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestLocal_PagesFinished_DropOfPanel: a page that is nothing but rewards and
// is fully claimed is sent as ended (the game takes it off the Events
// panel); half claimed, with its usual end. 7-day login (5152 of r11, type
// 3) and daily task list (5140, type 18).
func TestLocal_PagesFinished_DropOfPanel(t *testing.T) {
	withConfig(t, "finished_pages.json", text(`{"enabled": true, "types": [3, 18, 86]}`), nil)
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	ctx, now := context.Background(), time.Now()
	const end = uint32(4102444799)

	login, ok := activityConfigs[5152]
	if !ok || login.Type != activityType7DaysLogin {
		t.Fatalf("5152: %+v", login)
	}
	days := uint32(len(sevenDaySignConfigs[login.ConfigID].FrontDrops))
	if days == 0 {
		t.Fatal("5152 without days")
	}
	for _, tc := range []struct {
		claimedDays uint32
		expired     bool
	}{{days - 1, false}, {days, true}} {
		stop, err := localFinishedPage(ctx, game.DB.Queries, com.ID, login, db.CommanderActivity{Data1: tc.claimedDays}, end, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := stop < uint32(now.Unix()); got != tc.expired {
			t.Errorf("login with %d of %d days: ended %v, expected %v", tc.claimedDays, days, got, tc.expired)
		}
	}

	list, ok := activityConfigs[5140]
	if !ok || list.Type != activityTypeTaskList {
		t.Fatalf("5140: %+v", list)
	}
	var tasks []uint32
	for _, day := range taskListDays(list) {
		tasks = append(tasks, day...)
	}
	if _, err := acceptTasks(ctx, game.DB.Queries, com.ID, tasks, uint32(now.Unix())); err != nil {
		t.Fatal(err)
	}
	expired := func() bool {
		stop, err := localFinishedPage(ctx, game.DB.Queries, com.ID, list, db.CommanderActivity{}, end, now)
		if err != nil {
			t.Fatal(err)
		}
		return stop < uint32(now.Unix())
	}
	for _, id := range tasks[:len(tasks)-1] {
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(now.Unix()), CommanderID: com.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if expired() {
		t.Error("a list with an unclaimed task sent as ended")
	}
	if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(now.Unix()), CommanderID: com.ID, TaskID: tasks[len(tasks)-1]}); err != nil {
		t.Fatal(err)
	}
	if !expired() {
		t.Error("a fully claimed list is still in the panel")
	}
}

// TestLocal_PagesFinished_GalleryMiniEventStays: a mini-event replayed from
// the gallery stays in the panel with its tasks all claimed: its page is
// where the player confirms it is over, the only way to start another one.
// Summer offensive (6000) is a daily task list (type 18).
func TestLocal_PagesFinished_GalleryMiniEventStays(t *testing.T) {
	withConfig(t, "finished_pages.json", text(`{"enabled": true, "types": [3, 18, 86]}`), nil)
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	ctx, now := context.Background(), time.Now()
	const end = uint32(4102444799)
	event, ok := activityConfigs[6000]
	if !ok || event.Type != activityTypeTaskList || permanentType(6000) != permanentTypeNormal {
		t.Fatalf("6000: %+v", event)
	}
	var tasks []uint32
	for _, day := range taskListDays(event) {
		tasks = append(tasks, day...)
	}
	if _, err := acceptTasks(ctx, game.DB.Queries, com.ID, tasks, uint32(now.Unix())); err != nil {
		t.Fatal(err)
	}
	for _, id := range tasks {
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(now.Unix()), CommanderID: com.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
	}
	stop, err := localFinishedPage(ctx, game.DB.Queries, com.ID, event, db.CommanderActivity{}, end, now)
	if err != nil {
		t.Fatal(err)
	}
	if stop != end {
		t.Errorf("the finished mini-event of the gallery was sent ended (stop %d)", stop)
	}
	if stop, err := localFinishedPage(ctx, game.DB.Queries, com.ID, event, db.CommanderActivity{}, 0, now); err != nil || stop != 0 {
		t.Errorf("on claiming its last task the page would be sent ended (stop %d, %v)", stop, err)
	}
}

// TestLocal_PagesFinished_WithoutPageStays: what another page reads stays open
// with its tasks all claimed. The dishes of the New Year's Eve dinner (4638, a
// task pool without a page) are over before the missions of its page (4639).
func TestLocal_PagesFinished_WithoutPageStays(t *testing.T) {
	withConfig(t, "finished_pages.json", text(`{"enabled": true, "types": [3, 18, 86]}`), nil)
	game := newGame(t)
	com := newTestCommander(t, game.DB, time.Now())
	ctx, now := context.Background(), time.Now()
	const end = uint32(4102444799)
	pool, ok := activityConfigs[4638]
	if !ok || pool.Type != activityTypeTaskPool {
		t.Fatalf("4638: %+v", pool)
	}
	tasks := gamedata.IDs(pool.ConfigData)
	if _, err := acceptTasks(ctx, game.DB.Queries, com.ID, tasks, uint32(now.Unix())); err != nil {
		t.Fatal(err)
	}
	for _, id := range tasks {
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(now.Unix()), CommanderID: com.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
	}
	stop, err := localFinishedPage(ctx, game.DB.Queries, com.ID, pool, db.CommanderActivity{}, end, now)
	if err != nil {
		t.Fatal(err)
	}
	if stop != end {
		t.Errorf("the dishes were sent ended (stop %d) and their page reads them", stop)
	}
	if !listedPages()[4639] || listedPages()[4638] {
		t.Errorf("listed with a page: 4639 %v, 4638 %v", listedPages()[4639], listedPages()[4638])
	}
}

// TestLocal_PagesFinished_OnClaim: on claiming the last task of an open
// daily list, the game receives the page as ended at once (SC_11201),
// without waiting for the next login; before the last one, nothing.
func TestLocal_PagesFinished_OnClaim(t *testing.T) {
	withConfig(t, "finished_pages.json", text(`{"enabled": true, "types": [3, 18, 86]}`), nil)
	game := newGame(t)
	now := time.Now()
	com := newTestCommander(t, game.DB, now)
	ctx := context.Background()
	var list activityConfig
	for id, config := range activityConfigs {
		if config.Type != activityTypeTaskList || len(taskListDays(config)) == 0 || !listedPages()[id] {
			continue
		}
		if _, open := openActivity(id, now); open && (list.ID == 0 || id < list.ID) {
			list = config
		}
	}
	if list.ID == 0 {
		t.Skip("no daily task list open in the rotation")
	}
	var tasks []uint32
	for _, day := range taskListDays(list) {
		tasks = append(tasks, day...)
	}
	if _, err := acceptTasks(ctx, game.DB.Queries, com.ID, tasks, uint32(now.Unix())); err != nil {
		t.Fatal(err)
	}
	expired := func(pushes []proto.Message) int {
		n := 0
		for _, m := range pushes {
			if p, ok := m.(*protobuf.SC_11201); ok && p.GetActivityInfo().GetId() == list.ID && p.GetActivityInfo().GetStopTime() < uint32(now.Unix()) {
				n++
			}
		}
		return n
	}
	last := tasks[len(tasks)-1]
	for _, id := range tasks[:len(tasks)-1] {
		if _, err := game.DB.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(now.Unix()), CommanderID: com.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if tx, _ := inTx(t, game, com.ID, func(tx *Tx) error { return tx.localPageFinishedNow(tasks[0], now) }); expired(tx.pushesAfterReply) != 0 {
		t.Errorf("%d: with the last unclaimed it was already sent as ended", list.ID)
	}
	tx, _ := inTx(t, game, com.ID, func(tx *Tx) error {
		if _, err := tx.SubmitTask(ctx, db.SubmitTaskParams{SubmitTime: uint32(now.Unix()), CommanderID: com.ID, TaskID: last}); err != nil {
			return err
		}
		return tx.localPageFinishedNow(last, now)
	})
	if expired(tx.pushesAfterReply) != 1 {
		t.Errorf("%d: on claiming the last it was not sent as ended (%d notices)", list.ID, len(tx.pushesAfterReply))
	}
	// and nothing that tells of it later brings it back
	tx, _ = inTx(t, game, com.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, list)
		if err != nil {
			return err
		}
		return tx.tellActivity(list, state, now)
	})
	if expired(tx.pushesAfterReply) != 1 {
		t.Errorf("%d: a later notice brings the finished page back", list.ID)
	}
}

// TestLocal_PagesFinished_EndToldAgain: the end told with the claim that
// finishes a page doesn't last in the client, which writes the page back as it
// had it when the window with the prize closes: it is told again, for a while.
// The awards of the popularity poll (5295 of r11, a task pool) and a 7-day
// login (5152), whose client does the same. With a prize left, neither is.
func TestLocal_PagesFinished_EndToldAgain(t *testing.T) {
	withConfig(t, "finished_pages.json", text(`{"enabled": true, "types": [3, 18, 86]}`), nil)
	game := newGame(t)
	now := time.Now()
	com := newTestCommander(t, game.DB, now)
	ctx := context.Background()
	pool := openTestActivity(t, 5295, activityTypeTaskPool)
	login := openTestActivity(t, 5152, activityType7DaysLogin)

	// how many times the end of a page is told the next time the loop goes by
	again := func(id uint32, at time.Time) int {
		t.Helper()
		n := 0
		for _, page := range pagesOver.due(at) {
			if page != [2]uint32{com.ID, id} {
				continue
			}
			client := fakeClient(com.ID)
			if err := game.tellPageOver(client, id, at); err != nil {
				t.Fatal(err)
			}
			for _, sent := range sentPackets(t, client) {
				if told, ok := sent.Msg.(*protobuf.SC_11201); ok && told.GetActivityInfo().GetId() == id && told.GetActivityInfo().GetStopTime() < uint32(at.Add(-10*time.Second).Unix()) { // the client's clock runs behind
					n++
				}
			}
		}
		return n
	}

	tasks := gamedata.IDs(pool.ConfigData)
	if len(tasks) == 0 {
		t.Fatal("5295 without tasks")
	}
	if _, err := acceptTasks(ctx, game.DB.Queries, com.ID, tasks, uint32(now.Unix())); err != nil {
		t.Fatal(err)
	}
	for i, id := range tasks {
		if again(pool.ID, now.Add(pageEndEvery)) != 0 {
			t.Fatalf("5295 told as over with %d of %d claimed", i, len(tasks))
		}
		if err := game.DB.SetTaskProgress(ctx, db.SetTaskProgressParams{Progress: 99, CommanderID: com.ID, TaskID: id}); err != nil {
			t.Fatal(err)
		}
		client := fakeClient(com.ID)
		if err := game.handleSubmitTask(client, &protobuf.CS_20005{Id: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		for _, sent := range sentPackets(t, client) {
			if reply, ok := sent.Msg.(*protobuf.SC_20006); ok && reply.GetResult() != 0 {
				t.Fatalf("the claim of %d: result %d", id, reply.GetResult())
			}
		}
	}

	days := len(sevenDaySignConfigs[login.ConfigID].FrontDrops)
	for i := range days {
		if again(login.ID, now.Add(pageEndEvery)) != 0 {
			t.Fatalf("5152 told as over with %d of %d days", i, days)
		}
		if reply := operate(t, game, com.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(login.ID), Cmd: proto.Uint32(1)}); reply.GetResult() != 0 {
			t.Fatalf("day %d of the login: result %d", i+1, reply.GetResult())
		}
		if i == days-1 {
			break
		}
		inTx(t, game, com.ID, func(tx *Tx) error { // the next day
			state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, login)
			if err != nil {
				return err
			}
			state.Data2 -= uint32(day / time.Second)
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
		})
	}

	for _, page := range []activityConfig{pool, login} {
		if n := again(page.ID, now.Add(pageEndEvery)); n != 1 {
			t.Errorf("%d: once finished, its end is told %d more times the next time", page.ID, n)
		}
	}
	for _, page := range []activityConfig{pool, login} {
		if n := again(page.ID, time.Now().Add(pageEndFor+time.Minute)); n != 0 {
			t.Errorf("%d: its end is still being told", page.ID)
		}
	}
}
