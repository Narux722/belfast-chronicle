//go:build !core

package game

// Smoke tests of the infrastructure.

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// The data load is done once and takes little (it accepts: less than a minute).
func TestCharacterization_Infra_LoadData(t *testing.T) {
	t.Logf("loadGameData: %v", loadData)
	if loadData > time.Minute {
		t.Fatalf("loadGameData took %v", loadData)
	}
}

// A new commander receives a resource through grantDrops and it is read from the database.
func TestCharacterization_Infra_CommanderAndResource(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, date(2026, 12, 1, 12, 0))
	read := func() map[uint32]uint32 {
		rows, err := game.DB.ListResources(context.Background(), commander.ID)
		if err != nil {
			t.Fatal(err)
		}
		m := map[uint32]uint32{}
		for _, r := range rows {
			m[r.ResourceID] = r.Amount
		}
		return m
	}
	before := read()
	// the new commander brings what new_commander.json has (oil 500)
	if before[ResourceOil] != 500 {
		t.Errorf("initial oil %d, expected 500 (new_commander.json)", before[ResourceOil])
	}
	inTx(t, game, commander.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeResource), Id: proto.Uint32(ResourceOil), Number: proto.Uint32(123)}})
	})
	if d := read()[ResourceOil] - before[ResourceOil]; d != 123 {
		t.Fatalf("grantDrops added %d oil, expected 123", d)
	}
}

// The fake client captures a handler's answer (CS_11501 -> SC_11502).
func TestCharacterization_Infra_FakeClient(t *testing.T) {
	game := newGame(t)
	commander := newTestCommander(t, game.DB, date(2026, 12, 1, 12, 0))
	client := fakeClient(commander.ID)
	if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_11502](t, client, 11502)
	if reply.GetResult() != 5002 {
		t.Fatalf("SC_11502 result %d", reply.GetResult())
	}
}

// A client table is read directly and matches the engine's (ship_level,
// known to be equal).
func TestCharacterization_Infra_TableClient(t *testing.T) {
	client := tableClient(t, "ship_level")
	engine := tableEngine(t, "ship_level")
	if len(client) == 0 || len(client) != len(engine) {
		t.Fatalf("rows: client %d, engine %d", len(client), len(engine))
	}
	if d := differencesRows(engine, client, 10); len(d) > 0 {
		t.Fatalf("ship_level different from the client:\n%v", d)
	}
}

// withConfig changes a server\ JSON in the copy and gives it back at the end.
func TestCharacterization_Infra_WithConfig(t *testing.T) {
	before := len(fastTimers.rules)
	if before == 0 {
		t.Fatal("real fast_timers.json without rules: the test is useless")
	}
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "fast_timers.json", text(`{"enabled": false}`), loadFastTimers); err != nil {
			t.Fatal(err)
		}
		if len(fastTimers.rules) != 0 {
			t.Fatalf("fast_timers off still has %d rules", len(fastTimers.rules))
		}
	})
	if len(fastTimers.rules) != before {
		t.Fatalf("fast_timers did not come back: %d rules, before %d", len(fastTimers.rules), before)
	}
}

// inProcessApart runs the test in another process with its JSON files from
// startup: what is read only once (sync.OnceValue) sees them.
func TestCharacterization_Infra_ProcessApart(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"chapter_stars.json": text(`{"enabled": true, "all_stars_on_win": false}`)}) {
		return
	}
	if allStarsOnWin() {
		t.Fatal("all_stars_on_win is still on in the other process")
	}
}
