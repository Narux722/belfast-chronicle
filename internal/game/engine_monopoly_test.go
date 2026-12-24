package game

// The Monopoly board (type 51).

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// openBoard opens activity act during the test with its window from the
// start of the day two days ago (a new commander's data1).
func openBoard(t *testing.T, act uint32) activityConfig {
	t.Helper()
	old, existed := activityConfigs[act]
	if !existed || old.Type != activityTypeMonopoly {
		t.Fatalf("%d: %+v, the client says type 51", act, old)
	}
	start := startOfDay(time.Now()).Add(-48 * time.Hour)
	open := old
	open.Time = gamedata.Window{Start: start, End: start.Add(30 * 24 * time.Hour)}
	activityConfigs[act] = open
	t.Cleanup(func() { activityConfigs[act] = old })
	return open
}

// boardOf is a commander's board state.
func boardOf(t *testing.T, game *Game, commanderID uint32, config activityConfig) monopolyState {
	t.Helper()
	row, err := activityState(context.Background(), game.DB.Queries, commanderID, config)
	if err != nil {
		t.Fatal(err)
	}
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	return monopolyStateOf(row, config, lists[config.ID])
}

// operateBoard sends a CS_11202 to the board and returns the answer.
func operateBoard(t *testing.T, game *Game, commanderID, act, cmd, arg1 uint32) *protobuf.SC_11203 {
	t.Helper()
	client := fakeClient(commanderID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1)}); err != nil {
		t.Fatal(err)
	}
	return firstOne[*protobuf.SC_11203](t, client, 11203)
}

// TestOracle_Monopoly_Rolls: the rolls left are the page's
// (monopolyworldgame.lua activityDataUpdata, rapidseasidemonopolypage
// UpdateTurnAwards): ceil((now - data1) / 86400) * daily_time +
// data1_list[1] - data1_list[2].
func TestOracle_Monopoly_Rolls(t *testing.T) {
	client := func(now, data1, daily, extra, used int64) int64 {
		return int64(math.Ceil(float64(now-data1)/86400))*daily + extra - used
	}
	row := monopolyConfig{DailyTime: 3}
	const data1 = 1_780_000_000
	for _, tc := range []struct{ dt, extra, used int64 }{
		{0, 0, 0}, {1, 0, 0}, {86399, 0, 0}, {86400, 0, 0}, {86401, 0, 0},
		{5*86400 + 7, 2, 4}, {3 * 86400, 0, 9}, {-1, 0, 0}, {-86401, 0, 0},
	} {
		s := monopolyState{CommanderActivity: db.CommanderActivity{Data1: data1, Data1List: db.IDList{uint32(tc.extra), uint32(tc.used), 1, 0, 0, 0}}}
		now := time.Unix(data1+tc.dt, 0)
		if got, want := s.rollsLeft(row, now), client(data1+tc.dt, data1, 3, tc.extra, tc.used); got != want {
			t.Errorf("dt %d extra %d used %d: %d, the client counts %d", tc.dt, tc.extra, tc.used, got, want)
		}
	}
}

// TestOracle_Monopoly_Laps: walking over cell 1 adds a lap and asks to pick a
// ship again, like MonopolyOPCommand (table.contains(path, 1): data1_list[3]
// + 1, data1_list[4] = 0); the path goes around the board in id order.
func TestOracle_Monopoly_Laps(t *testing.T) {
	tables, err := monopolyTables()
	if err != nil {
		t.Fatal(err)
	}
	board := tables.configs[9].board()
	if len(board) != 11 || board[0] != 7001 || tables.cells[board[0]].Type != 1 {
		t.Fatalf("board 9: %v, the client says 7001-7011 with the start first", board)
	}
	s := monopolyState{CommanderActivity: db.CommanderActivity{Data2: 9, Data1List: db.IDList{0, 4, 2, 10720, 0, 0}}}
	path, lap := s.walk(board, 5)
	if !slices.Equal(path, []uint32{10, 11, 1, 2, 3}) || !lap || s.Data2 != 3 {
		t.Errorf("from 9, 5 steps: path %v lap %v cell %d (10 11 1 2 3, lap, 3)", path, lap, s.Data2)
	}
	if s.Data1List[monopolyLaps] != 3 || s.Data1List[monopolyShip] != 0 {
		t.Errorf("after the lap: data1_list %v (laps 3, ship 0)", s.Data1List)
	}
	path, lap = s.walk(board, 2)
	if !slices.Equal(path, []uint32{4, 5}) || lap || s.Data1List[monopolyLaps] != 3 {
		t.Errorf("from 3, 2 steps: path %v lap %v data1_list %v", path, lap, s.Data1List)
	}
}

// TestEngine_Monopoly_DialogAndAuto: a ship_dialog dialog stays read
// (data4_list) and a number that is not a dialog is refused; auto mode opens
// after 10 rolls (EnableAuto).
func TestEngine_Monopoly_DialogAndAuto(t *testing.T) {
	const act = 51111
	config := openBoard(t, act)
	config.Time.Start = config.Time.Start.AddDate(0, 0, -5) // days enough for the ten rolls
	activityConfigs[act] = config
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	if r := operateBoard(t, game, c.ID, act, 8, 134); r.GetResult() != 0 {
		t.Fatalf("dialog 134: result %d", r.GetResult())
	}
	if r := operateBoard(t, game, c.ID, act, 8, 3); r.GetResult() == 0 {
		t.Error("accepted 3 (a dialog type, not a dialog)")
	}
	if s := boardOf(t, game, c.ID, config); !slices.Equal(s.dialogues, []uint32{134}) {
		t.Errorf("data4_list %v", s.dialogues)
	}
	if r := operateBoard(t, game, c.ID, act, 7, 1); r.GetResult() == 0 {
		t.Error("auto with 0 rolls")
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		s := boardOf(t, game, c.ID, config)
		s.Data1List[monopolyUsedRolls] = 10
		return tx.saveMonopoly(config, s)
	})
	if r := operateBoard(t, game, c.ID, act, 7, 1); r.GetResult() != 0 {
		t.Errorf("auto with 10 rolls: result %d", r.GetResult())
	}
	if s := boardOf(t, game, c.ID, config); s.Data1List[monopolyAuto] != 1 {
		t.Errorf("data1_list %v", s.Data1List)
	}
}
