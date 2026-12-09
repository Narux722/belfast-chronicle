package game

// Benchmarks of the engine: the baseline that later changes are measured
// against. Run alone, without the tests:
//
//	go test ./internal/game/ -run '^$' -bench Rend -benchmem -count 6
//
// Each one uses a temporary database; BenchmarkRend_Entrada reads a copy of a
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

// BenchmarkRend_Tablas_CargaCompleta: every table the engine loads at start,
// by a process that has read none yet.
func BenchmarkRend_Tablas_CargaCompleta(b *testing.B) {
	for b.Loop() {
		gamedata.Forget()
		if err := loadGameData(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkRend_Premios_GrantDrops: one reward of the usual kinds (gold, an
// item, gems) in its own transaction, as a request grants it.
func BenchmarkRend_Premios_GrantDrops(b *testing.B) {
	game := nuevoJuego(b)
	commander := nuevoComandante(b, game.DB, time.Now())
	drops := []*protobuf.DROPINFO{
		{Type: proto.Uint32(1), Id: proto.Uint32(1), Number: proto.Uint32(100)},
		{Type: proto.Uint32(2), Id: proto.Uint32(rendItem(b)), Number: proto.Uint32(1)},
		{Type: proto.Uint32(1), Id: proto.Uint32(14), Number: proto.Uint32(1)},
	}
	for b.Loop() {
		enTx(b, game, commander.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
	}
}

// rendItem is the lowest id of a plain inventory item (type 1 of
// item_data_statistics), so the benchmark doesn't depend on a fixed id.
func rendItem(b *testing.B) uint32 {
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

// BenchmarkRend_SQL_GetTask: one task read, the query every task change does.
func BenchmarkRend_SQL_GetTask(b *testing.B) {
	game := nuevoJuego(b)
	commander := nuevoComandante(b, game.DB, time.Now())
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

// BenchmarkRend_SQL_EnTransaccion: a transaction that reads the same task a
// hundred times, as a request repeats its few queries.
func BenchmarkRend_SQL_EnTransaccion(b *testing.B) {
	game := nuevoJuego(b)
	commander := nuevoComandante(b, game.DB, time.Now())
	ctx := context.Background()
	tasks, err := game.DB.ListTasks(ctx, commander.ID)
	if err != nil || len(tasks) == 0 {
		b.Fatalf("a new commander has no tasks (%v)", err)
	}
	params := db.GetTaskParams{CommanderID: commander.ID, TaskID: tasks[0].TaskID}
	for b.Loop() {
		enTx(b, game, commander.ID, func(tx *Tx) error {
			for range 100 {
				if _, err := tx.GetTask(ctx, params); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

// BenchmarkRend_SQL_RaiseShipGroup: the archive row a ship change raises.
func BenchmarkRend_SQL_RaiseShipGroup(b *testing.B) {
	game := nuevoJuego(b)
	commander := nuevoComandante(b, game.DB, time.Now())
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

// BenchmarkRend_Mapa_Reconocimiento: the encounter odds a move reads (the
// moving fleet's recon and the air control), on the first campaign stage with
// ambushes and air control, with the starter fleet.
func BenchmarkRend_Mapa_Reconocimiento(b *testing.B) {
	game := nuevoJuego(b)
	commander := nuevoComandante(b, game.DB, time.Now())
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

// BenchmarkRend_Entrada: a commander's login (CS_11001) on a copy of a real
// database: PERF_DB is its path (the -wal and -shm next to it are copied too)
// and PERF_COMMANDER the commander (1 by default). A login before the timed
// ones leaves out what only the first of a process pays.
func BenchmarkRend_Entrada(b *testing.B) {
	game, commanderID := rendEntrada(b)
	if err := game.handleLoadPlayerData(clienteFalso(commanderID), &protobuf.CS_11001{Timestamp: proto.Uint32(0)}); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if err := game.handleLoadPlayerData(clienteFalso(commanderID), &protobuf.CS_11001{Timestamp: proto.Uint32(0)}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkRend_Entrada_Primera: the first login of a process, with the
// tables that are read when they are first used. It means that only when it
// runs once and before any other login:
//
//	go test ./internal/game/ -run '^$' -bench 'Rend_Entrada_Primera$' -benchtime 1x
func BenchmarkRend_Entrada_Primera(b *testing.B) {
	game, commanderID := rendEntrada(b)
	for b.Loop() {
		if err := game.handleLoadPlayerData(clienteFalso(commanderID), &protobuf.CS_11001{Timestamp: proto.Uint32(0)}); err != nil {
			b.Fatal(err)
		}
	}
}

// rendEntrada opens a copy of the database of PERF_DB and gives the commander
// to log in.
func rendEntrada(b *testing.B) (*Game, uint32) {
	b.Helper()
	origen := os.Getenv("PERF_DB")
	if origen == "" {
		b.Skip("PERF_DB is not set")
	}
	copia := filepath.Join(b.TempDir(), "belfast.db")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := copyFile(origen+suffix, copia+suffix); err != nil && !(suffix != "" && os.IsNotExist(err)) {
			b.Fatal(err)
		}
	}
	game := &Game{DB: abrirBase(b, copia)}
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
