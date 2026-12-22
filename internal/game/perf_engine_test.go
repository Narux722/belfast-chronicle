package game

// Benchmarks of the engine: the baseline that later changes are measured
// against. Run alone, without the tests:
//
//	go test ./internal/game/ -run '^$' -bench Rend -benchmem -count 6
//
// Each one uses a temporary database; BenchmarkPerf_Login reads a copy of a
// real one only if PERF_DB names it (and is skipped otherwise).

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// BenchmarkPerf_Tables_LoadComplete: every table the engine loads at start,
// by a process that has read none yet.
func BenchmarkPerf_Tables_LoadComplete(b *testing.B) {
	for b.Loop() {
		gamedata.Forget()
		if err := loadGameData(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_Rewards_GrantDrops: one reward of the usual kinds (gold, an
// item, gems) in its own transaction, as a request grants it.
func BenchmarkPerf_Rewards_GrantDrops(b *testing.B) {
	game := newGame(b)
	commander := newTestCommander(b, game.DB, time.Now())
	drops := []*protobuf.DROPINFO{
		{Type: proto.Uint32(1), Id: proto.Uint32(1), Number: proto.Uint32(100)},
		{Type: proto.Uint32(2), Id: proto.Uint32(perfItem(b)), Number: proto.Uint32(1)},
		{Type: proto.Uint32(1), Id: proto.Uint32(14), Number: proto.Uint32(1)},
	}
	for b.Loop() {
		inTx(b, game, commander.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
	}
}

// rendItem is the lowest id of a plain inventory item (type 1 of
// item_data_statistics), so the benchmark doesn't depend on a fixed id.
func perfItem(b *testing.B) uint32 {
	b.Helper()
	items, err := gamedata.Table[struct {
		Type uint32 `json:"type"`
	}]("item_data_statistics")
	if err != nil {
		b.Fatal(err)
	}
	var ids []uint32
	for id, item := range items {
		if item.Type == 1 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		b.Fatal("no plain items")
	}
	return slices.Min(ids)
}

// BenchmarkPerf_SQL_GetTask: one task read, the query every task change does.
func BenchmarkPerf_SQL_GetTask(b *testing.B) {
	game := newGame(b)
	commander := newTestCommander(b, game.DB, time.Now())
	ctx := context.Background()
	tasks, err := game.DB.ListTasks(ctx, commander.ID)
	if err != nil || len(tasks) == 0 {
		b.Fatalf("a new commander has no tasks (%v)", err)
	}
	params := db.GetTaskParams{CommanderID: commander.ID, TaskID: tasks[0].TaskID}
	for b.Loop() {
		if _, err := game.DB.GetTask(ctx, params); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_SQL_InTransaction: a transaction that reads the same task a
// hundred times, as a request repeats its few queries.
func BenchmarkPerf_SQL_InTransaction(b *testing.B) {
	game := newGame(b)
	commander := newTestCommander(b, game.DB, time.Now())
	ctx := context.Background()
	tasks, err := game.DB.ListTasks(ctx, commander.ID)
	if err != nil || len(tasks) == 0 {
		b.Fatalf("a new commander has no tasks (%v)", err)
	}
	params := db.GetTaskParams{CommanderID: commander.ID, TaskID: tasks[0].TaskID}
	for b.Loop() {
		inTx(b, game, commander.ID, func(tx *Tx) error {
			for range 100 {
				if _, err := tx.GetTask(ctx, params); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

// BenchmarkPerf_SQL_RaiseShipGroup: the archive row a ship change raises.
func BenchmarkPerf_SQL_RaiseShipGroup(b *testing.B) {
	game := newGame(b)
	commander := newTestCommander(b, game.DB, time.Now())
	ctx := context.Background()
	ships, err := game.DB.ListShipsByCommander(ctx, commander.ID)
	if err != nil || len(ships) == 0 {
		b.Fatalf("a new commander has no ships (%v)", err)
	}
	best, ok := shipGroupBest(ships[0])
	if !ok {
		b.Fatal("the starter ship has no group")
	}
	for b.Loop() {
		if _, err := game.DB.RaiseShipGroup(ctx, best); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_Map_Recon: the encounter odds a move reads (the
// moving fleet's recon and the air control), on the first campaign stage with
// ambushes and air control, with the starter fleet.
func BenchmarkPerf_Map_Recon(b *testing.B) {
	game := newGame(b)
	commander := newTestCommander(b, game.DB, time.Now())
	ctx := context.Background()
	ships, err := game.DB.ListShipsByCommander(ctx, commander.ID)
	if err != nil || len(ships) == 0 {
		b.Fatalf("a new commander has no ships (%v)", err)
	}
	var ids []uint32
	for id, template := range chapterTemplates {
		if template.isAmbush && template.airDominance > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		b.Fatal("no stage with ambushes and air control")
	}
	template := chapterTemplates[slices.Min(ids)]
	session := &chapterSession{template: template, info: newChapter(template, sortieFleets{}, 0)}
	group := &protobuf.GROUPINCHAPTER_P13{Id: proto.Uint32(1), Pos: cellPos(1, 1)}
	for _, ship := range ships {
		group.ShipList = append(group.ShipList, &protobuf.SHIPINCHAPTER_P13{Id: proto.Uint32(ship.ID), HpRant: proto.Uint32(10000)})
	}
	session.info.MainGroupList = []*protobuf.GROUPINCHAPTER_P13{group}
	for b.Loop() {
		if _, err := game.readEncounterOdds(ctx, commander.ID, session, 1); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_Login: a commander's login (CS_11001) on a copy of a real
// database: PERF_DB is its path (the -wal and -shm next to it are copied too)
// and PERF_COMMANDER the commander (1 by default). A login before the timed
// ones leaves out what only the first of a process pays.
func BenchmarkPerf_Login(b *testing.B) {
	game, commanderID := perfLogin(b)
	if err := game.handleLoadPlayerData(fakeClient(commanderID), &protobuf.CS_11001{Timestamp: proto.Uint32(0)}); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if err := game.handleLoadPlayerData(fakeClient(commanderID), &protobuf.CS_11001{Timestamp: proto.Uint32(0)}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_Login_First: the first login of a process, with the
// tables that are read when they are first used. It means that only when it
// runs once and before any other login:
//
//	go test ./internal/game/ -run '^$' -bench 'Perf_Login_First$' -benchtime 1x
func BenchmarkPerf_Login_First(b *testing.B) {
	game, commanderID := perfLogin(b)
	for b.Loop() {
		if err := game.handleLoadPlayerData(fakeClient(commanderID), &protobuf.CS_11001{Timestamp: proto.Uint32(0)}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_Commit_EventsTail: what a request with task events pays after
// its own work, on a real database (PERF_DB): the progress worked out from
// the commander's state again. The event's sub type is one no task counts, so
// nothing is written and every iteration finds the same state.
func BenchmarkPerf_Commit_EventsTail(b *testing.B) {
	game, commanderID := perfLogin(b)
	inTx(b, game, commanderID, func(tx *Tx) error { return nil })
	for b.Loop() {
		inTx(b, game, commanderID, func(tx *Tx) error {
			tx.event(TaskEvent{SubType: 4000000, Count: 1})
			return nil
		})
	}
}

// BenchmarkPerf_Commit_NoEvents: the same transaction without events, the
// floor to read the other one against.
func BenchmarkPerf_Commit_NoEvents(b *testing.B) {
	game, commanderID := perfLogin(b)
	for b.Loop() {
		inTx(b, game, commanderID, func(tx *Tx) error { return nil })
	}
}

// BenchmarkPerf_Commit_TenShips: a request that receives ten ships, on a real
// database: what they cost themselves plus, once, the work after a request
// that a new ship asks for (the missions that count the ships owned, the
// Archive's medals).
func BenchmarkPerf_Commit_TenShips(b *testing.B) {
	game, commanderID := perfLogin(b)
	for b.Loop() {
		inTx(b, game, commanderID, func(tx *Tx) error {
			for range 10 {
				if _, err := tx.AddShip(101171); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

// rendEntrada opens a copy of the database of PERF_DB and gives the commander
// to log in.
func perfLogin(b *testing.B) (*Game, uint32) {
	b.Helper()
	origin := os.Getenv("PERF_DB")
	if origin == "" {
		b.Skip("PERF_DB is not set")
	}
	dup := filepath.Join(b.TempDir(), "belfast.db")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := copyFile(origin+suffix, dup+suffix); err != nil && !(suffix != "" && os.IsNotExist(err)) {
			b.Fatal(err)
		}
	}
	game := &Game{DB: openBase(b, dup)}
	commanderID := uint32(1)
	if v := os.Getenv("PERF_COMMANDER"); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			b.Fatal(err)
		}
		commanderID = uint32(n)
	}
	return game, commanderID
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
