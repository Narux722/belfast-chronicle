package game

// Common helpers of the package's unit tests.
//
//   - TestMain copies data\ to a temporary folder (BELFAST_DATA), so the
//     tests can change server\'s JSON files without touching the real ones,
//     and loads the data only once (EN region, loadGameData).
//   - newBase opens a temporary database with the migrations; never the real one.
//   - newTestCommander creates a commander like CS_10024.
//   - withConfig changes a layer JSON file during a test and reloads it.
//   - inProcessApart runs the test in another process with its own JSON
//     files, for what is read only once (sync.OnceValue).
//   - fakeClient and sentPackets capture what a handler sends.
//   - tableClient and tableEngine read a client table (oracles) and the same
//     table as the engine loaded it.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protocol"
	"github.com/ggmolly/belfast/internal/region"
)

// realData is the repo's data\, relative to internal\game (where go test runs).
const realData = "../../data"

// envChild carries, to the test running in another process, the server\ JSON
// files it must see (inProcessApart): file -> contents, null = absent.
const envChild = "BELFAST_TEST_CHILD"

// envParent carries, to that test, the data\ copy of the process running it:
// its tables are linked instead of copied again (90 MB per process).
const envParent = "BELFAST_TEST_PARENT"

var (
	// dataTest is the data\ copy the tests use (BELFAST_DATA).
	dataTest string
	// isChild says whether this process is a test run by inProcessApart.
	isChild bool
	// loadData is how long loadGameData took, for the smoke test.
	loadData time.Duration
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	// urgent commissions come out at random after a battle: off, so a battle's
	// notices are always the same (the urgent commissions test turns them on)
	urgentCommissionRoll = func(uint32) bool { return false }
	dir, err := os.MkdirTemp("", "belfast-tests-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "TestMain:", err)
		return 1
	}
	defer os.RemoveAll(dir)
	if err := copyData(realData, dir, os.Getenv(envParent)); err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: copying data:", err)
		return 1
	}
	// BELFAST_TEST_ROTATION: another event_rotation.json for the copy (to try a
	// rotation proposal without touching the real one)
	if other := os.Getenv("BELFAST_TEST_ROTATION"); other != "" {
		if err := copyTestFile(other, filepath.Join(dir, "EN", "server", "event_rotation.json")); err != nil {
			fmt.Fprintln(os.Stderr, "TestMain: BELFAST_TEST_ROTATION:", err)
			return 1
		}
	}
	if err := prepareTestData(dir); err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: preparing the data copy:", err)
		return 1
	}
	dataTest = dir
	if raw := os.Getenv(envChild); raw != "" {
		isChild = true
		var files map[string]*string
		if err := json.Unmarshal([]byte(raw), &files); err != nil {
			fmt.Fprintln(os.Stderr, "TestMain:", envChild, err)
			return 1
		}
		for name, contents := range files {
			if err := writeServer(name, contents); err != nil {
				fmt.Fprintln(os.Stderr, "TestMain:", err)
				return 1
			}
		}
	}
	os.Setenv("BELFAST_DATA", dir)
	if err := region.Set("EN"); err != nil {
		fmt.Fprintln(os.Stderr, "TestMain:", err)
		return 1
	}
	gamedata.LeftOutRow = leftOut.add // (engine_leftoutrows_test.go)
	start := time.Now()
	if err := loadGameData(); err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: loadGameData:", err)
		return 1
	}
	loadData = time.Since(start)
	strayPrize = recordStrayPrize
	code := m.Run()
	for _, stray := range strayPrizes.list {
		fmt.Fprintln(os.Stderr, "FAIL: a prize kept as an item that does nothing in the bag:", stray)
		code = 1
	}
	for _, table := range leftOut.unknown() {
		fmt.Fprintln(os.Stderr, "FAIL: rows the server leaves out:", table)
		code = 1
	}
	return code
}

// copyData copies versions.json and the EN region of data\ to dst. The table
// JSON files do not change in the tests, but they are copied anyway: a hard
// link would share the file with the real one. With parent (the copy of
// another test process), the tables are linked to that copy's, which is not
// the real one, and only server\ is copied, because it is what each process
// rewrites.
func copyData(src, dst, parent string) error {
	if err := copyTestFile(filepath.Join(src, "versions.json"), filepath.Join(dst, "versions.json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	base := filepath.Join(src, "EN")
	return filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		if parent != "" && isTable(rel) && os.Link(filepath.Join(parent, rel), destination) == nil {
			return nil
		}
		return copyTestFile(path, destination)
	})
}

// prepareTestData lays out the copy of the data before the tests read it
// (default: as it was copied).
var prepareTestData = func(dir string) error { return nil }

// isTable says whether a data\ file (relative path) is a game table: those
// of ShareCfg and sharecfgdata, which no test writes.
func isTable(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	return len(parts) == 3 && (parts[1] == "ShareCfg" || parts[1] == "sharecfgdata")
}

func copyTestFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// pathServer is a server\ JSON file in the tests' copy.
func pathServer(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return "", fmt.Errorf("withConfig: %q is not a file of server\\", name)
	}
	return filepath.Join(dataTest, "EN", "server", name), nil
}

// writeServer writes a server\ JSON file in the copy (nil: deletes it).
func writeServer(name string, contents *string) error {
	path, err := pathServer(name)
	if err != nil {
		return err
	}
	if contents == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return os.WriteFile(path, []byte(*contents), 0o644)
}

// text is a withConfig content; absent deletes the file.
func text(s string) *string { return &s }

var absent *string

// todayOfTheServer is today's date on the server's clock, as `events use`
// writes it: the system's date can be a day behind the server's zone around
// midnight and a rotation activated "today" stayed closed until its
// midnight (five tests failed at that hour).
func todayOfTheServer() string {
	return time.Now().In(gamedata.Zone()).Format(time.DateOnly)
}

// withConfig changes server\<name> during the test, reads it again with load
// (the function that reads it; nil if not needed) and returns its error. At
// the end it leaves the file as it was and reads it again. What is read only
// once (sync.OnceValue) needs inProcessApart.
func withConfig(t *testing.T, name string, contents *string, load func() error) error {
	t.Helper()
	path, err := pathServer(name)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	existed := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := writeServer(name, contents); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if existed {
			os.WriteFile(path, original, 0o644)
		} else {
			os.Remove(path)
		}
		gamedata.Forget() // what was kept of the tables was read with the changed file
		if load != nil {
			load()
		}
	})
	gamedata.Forget() // a rule of the file can touch a table already read
	if load == nil {
		return nil
	}
	return load()
}

// inProcessApart runs the test in another process whose server\ has these
// files (nil: absent) from startup, so what is read only once sees them. In
// the test's process it returns false (the test ends there); in the other,
// true: the test goes on with its checks. With -short it is skipped.
//
//	if !inProcessApart(t, map[string]*string{"chapter_stars.json": text(`{"enabled":false}`)}) {
//		return
//	}
func inProcessApart(t *testing.T, files map[string]*string) bool {
	t.Helper()
	if isChild {
		return true
	}
	if testing.Short() {
		t.Skip("runs in another process: only in the full suite (without -short)")
	}
	raw, err := json.Marshal(files)
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, part := range strings.Split(t.Name(), "/") {
		parts = append(parts, "^"+regexp.QuoteMeta(part)+"$")
	}
	cmd := exec.Command(os.Args[0], "-test.run="+strings.Join(parts, "/"), "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), envChild+"="+string(raw), envParent+"="+dataTest)
	sortie, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the test in another process failed (%v):\n%s", err, sortie)
	}
	if !strings.Contains(string(sortie), "--- PASS: "+t.Name()) {
		t.Fatalf("the test in another process did not run:\n%s", sortie)
	}
	return false
}

// newBase opens an empty database in a temporary folder, with the migrations.
func newBase(t testing.TB) *db.Store {
	t.Helper()
	return openBase(t, filepath.Join(t.TempDir(), "belfast.db"))
}

// openBase opens the database at path (with the migrations) and closes it at
// the end of the test; path must be in a temporary folder.
func openBase(t testing.TB, path string) *db.Store {
	t.Helper()
	store, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// db.Store has no Close: the connection is closed by reflection, otherwise
	// Windows does not let the temporary folder be deleted
	t.Cleanup(func() {
		conn := reflect.ValueOf(store).Elem().FieldByName("conn")
		(*sql.DB)(conn.UnsafePointer()).Close()
	})
	return store
}

// newGame is a Game on a new database.
func newGame(t testing.TB) *Game {
	t.Helper()
	t.Cleanup(func() { // the island's clocks of the test's clients, which have no connection to tell
		islandWatches.Range(func(client, watch any) bool {
			stopIslandWatch(client.(*connection.Client), watch.(*islandWatch))
			return true
		})
	})
	return &Game{DB: newBase(t)}
}

var accountsTest atomic.Uint32

// newTestCommander creates a commander like CS_10024 (a new account, starter
// ship Laffey, registered at recorded) and returns its row.
func newTestCommander(t testing.TB, store *db.Store, recorded time.Time) db.Commander {
	t.Helper()
	ctx := context.Background()
	var commander db.Commander
	err := store.InTx(ctx, func(queries *db.Queries) error {
		var err error
		commander, err = queries.CreateCommander(ctx, db.CreateCommanderParams{
			AccountID:    1_000_000 + accountsTest.Add(1), // over any a test names
			Name:         "Tester",
			StarterShip:  101171,
			RegisteredAt: recorded.Unix(),
		})
		if err != nil {
			return err
		}
		return StartCommander(ctx, queries, commander)
	})
	if err != nil {
		t.Fatal(err)
	}
	return commander
}

// inTx runs fn as a request without a client (Game.commit): with the
// missions and what is applied afterwards, and returns the Tx and the
// progress pushes.
func inTx(t testing.TB, game *Game, commanderID uint32, fn func(tx *Tx) error) (*Tx, []proto.Message) {
	t.Helper()
	tx, progress, err := game.commit(context.Background(), commanderID, fn)
	if err != nil {
		t.Fatal(err)
	}
	return tx, progress
}

// fakeClient is a client without a connection: what the handler sends stays
// in its buffers (see sentPackets). Enough for the handlers that only answer
// and push; those that use the connection (Run, Disconnect with close) are not.
func fakeClient(commanderID uint32) *connection.Client {
	return &connection.Client{CommanderID: commanderID, AccountID: 1}
}

// sentOne is a message the server sent, already decoded.
type sentOne struct {
	ID  int
	Msg proto.Message
}

// sentPackets decodes what the fake client has to send, in the order it
// would go out (connection.Client.flush: answers with their pushes, the
// pushes left and those after the answer). It reads the unexported buffers
// by reflection: if connection changes them, this fails loudly.
func sentPackets(t *testing.T, client *connection.Client) []sentOne {
	t.Helper()
	v := reflect.ValueOf(client).Elem()
	var raw []byte
	for _, field := range []string{"writeBuffer", "pushBuffer", "trailBuffer"} {
		f := v.FieldByName(field)
		if !f.IsValid() {
			t.Fatalf("connection.Client no longer has %s: update sentPackets", field)
		}
		raw = append(raw, f.Bytes()...)
	}
	var sortie []sentOne
	for len(raw) > 0 {
		long, err := protocol.FrameSize(raw)
		if err != nil || long > len(raw) {
			t.Fatalf("invalid frame: %v", err)
		}
		frame := raw[:long]
		raw = raw[long:]
		id := protocol.ParseHeader(frame).ID
		payload := frame[protocol.HeaderSize:]
		if frame[2] == 0x01 {
			t.Fatalf("compressed SC_%d: not supported in the tests", id)
		}
		proto0 := protocol.ServerMessage(id)
		if proto0 == nil {
			t.Fatalf("SC_%d desconocido", id)
		}
		msg := proto0.ProtoReflect().New().Interface()
		if err := proto.Unmarshal(payload, msg); err != nil {
			t.Fatalf("SC_%d: %v", id, err)
		}
		sortie = append(sortie, sentOne{ID: id, Msg: msg})
	}
	return sortie
}

// firstOne returns the first SC_<id> message the client has to send, or
// fails.
func firstOne[M proto.Message](t *testing.T, client *connection.Client, id int) M {
	t.Helper()
	for _, e := range sentPackets(t, client) {
		if e.ID == id {
			return e.Msg.(M)
		}
	}
	t.Fatalf("SC_%d was not sent (sent %v)", id, idsSent(t, client))
	var zero M
	return zero
}

// idsSent are the SC the client has to send, in order.
func idsSent(t *testing.T, client *connection.Client) []int {
	t.Helper()
	var ids []int
	for _, e := range sentPackets(t, client) {
		ids = append(ids, e.ID)
	}
	return ids
}

// tablesClient is the folder with the client's tables as JSON, for the
// oracles: BELFAST_CLIENT_TABLES or, by default, .client/tables at the repo
// root (outside git).
func tablesClient() string {
	if dir := os.Getenv("BELFAST_CLIENT_TABLES"); dir != "" {
		return dir
	}
	return filepath.Join("..", "..", ".client", "tables")
}

// sourceLuaClient is the folder with the client's Lua, for the tests that
// read one of its functions: BELFAST_CLIENT_LUA or, by default, .client/lua
// at the repo root (outside git).
func sourceLuaClient() string {
	if dir := os.Getenv("BELFAST_CLIENT_LUA"); dir != "" {
		return dir
	}
	return filepath.Join("..", "..", ".client", "lua")
}

// tableClient reads a table of the pinned client for the oracles: datos\
// (sharecfgdata) wins over arm64\ (scripts64, what the game loads). Returns
// id -> normalized row (see normalizeTest). Without the tables, the test is
// skipped.
func tableClient(t *testing.T, name string) map[string]any {
	t.Helper()
	dir := tablesClient()
	if raw, err := os.ReadFile(filepath.Join(dir, "datos", name+".json")); err == nil {
		var parts map[string]any
		if err := json.Unmarshal(raw, &parts); err != nil {
			t.Fatalf("client table %s: %v", name, err)
		}
		rows := map[string]any{}
		for _, part := range parts { // one or more pg.base (weapon_property_1..3)
			switch p := normalizeTest(part).(type) {
			case map[string]any:
				for k, v := range p {
					rows[k] = v
				}
			}
		}
		return rows
	}
	raw, err := os.ReadFile(filepath.Join(dir, "arm64", name+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("no client table %s in %s", name, dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	var rows any
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("client table %s: %v", name, err)
	}
	m, _ := normalizeTest(rows).(map[string]any)
	return m
}

// tableEngine is the table as the engine loads it (with the overlay and the
// layer's rules), normalized like tableClient.
func tableEngine(t *testing.T, name string) map[string]any {
	t.Helper()
	table, err := gamedata.Table[json.RawMessage](name)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]any{}
	for id, raw := range table {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("engine table %s row %d: %v", name, id, err)
		}
		rows[fmt.Sprint(id)] = normalizeTest(v)
	}
	return rows
}

// normalizeTest leaves a client table and an engine one comparable: lists
// are maps with keys "1".."n" (Lua does not tell {} from []), numbers are
// float64 and nils are absent.
func normalizeTest(v any) any {
	switch x := v.(type) {
	case []any:
		m := make(map[string]any, len(x))
		for i, e := range x {
			if e != nil {
				m[fmt.Sprint(i+1)] = normalizeTest(e)
			}
		}
		return m
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			if e != nil {
				m[k] = normalizeTest(e)
			}
		}
		return m
	}
	return v
}

// differencesRows compares two normalized tables and describes up to max
// differences (missing or extra rows and different rows), sorted.
func differencesRows(engine, client map[string]any, max int) []string {
	var out []string
	for k := range client {
		if _, ok := engine[k]; !ok {
			out = append(out, "missing in the engine: "+k)
		}
	}
	for k, v := range engine {
		c, ok := client[k]
		if !ok {
			out = append(out, "extra in the engine: "+k)
		} else if !normalEqual(v, c) {
			out = append(out, "different: "+k)
		}
	}
	sort.Strings(out)
	if len(out) > max {
		out = append(out[:max], fmt.Sprintf("... and %d more", len(out)-max))
	}
	return out
}

// normalEqual compares two normalized values with tolerance on floats (the
// client dumps 0.91200000000000003 where the engine has 0.912).
func normalEqual(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			if w, ok := y[k]; !ok || !normalEqual(v, w) {
				return false
			}
		}
		return true
	case float64:
		y, ok := b.(float64)
		if !ok {
			return false
		}
		d := x - y
		if d < 0 {
			d = -d
		}
		m := x
		if m < 0 {
			m = -m
		}
		return x == y || d <= 1e-9*m
	}
	return reflect.DeepEqual(a, b)
}

// date is a fixed instant in UTC for the tests (the clock is never the real one).
func date(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
}

// resources are the commander's resources.
func resources(t *testing.T, game *Game, commanderID uint32) map[uint32]uint32 {
	t.Helper()
	rows, err := game.DB.ListResources(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	m := map[uint32]uint32{}
	for _, r := range rows {
		m[r.ResourceID] = r.Amount
	}
	return m
}

// dayShop is a fixed day of the tests that buy or open activities.
var dayShop = date(2026, 12, 1, 12, 0)

// withValue changes a configuration read once (a func variable) during the
// test.
func withValue[T any](t *testing.T, v *func() T, value T) {
	t.Helper()
	before := *v
	*v = func() T { return value }
	t.Cleanup(func() { *v = before })
}

// withVariable leaves a package variable at a value while the test lasts (an
// extension point with a test function, for example).
func withVariable[T any](t *testing.T, v *T, value T) {
	t.Helper()
	before := *v
	*v = value
	t.Cleanup(func() { *v = before })
}
