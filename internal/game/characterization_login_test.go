//go:build !core

package game

// Login effects (handleLoadPlayerData), split between the engine (catch-up,
// Mystery, dailies, 7311) and the layer (rotation packs, auto-lock). The
// whole handler (the login burst, watchDays and connect) is covered by the
// transcript; here, each function it calls.

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// withExtraPacks changes extra_packs.json's configuration (read once) during
// the test.
func withExtraPacks(t *testing.T, change func(*extraPacksConfig)) {
	t.Helper()
	before := extraPacks
	config, err := before()
	if err != nil {
		t.Fatal(err)
	}
	change(&config)
	extraPacks = func() (extraPacksConfig, error) { return config, nil }
	t.Cleanup(func() { extraPacks = before })
}

// withRotation changes fields of event_rotation.json (only what is read from
// the file on each use: ReadRotation; the loaded tables do not change).
func withRotation(t *testing.T, changes map[string]any) {
	t.Helper()
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Fatalf("event_rotation.json: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for k, v := range changes {
		m[k] = v
	}
	out, _ := json.Marshal(m)
	withConfig(t, "event_rotation.json", text(string(out)), nil)
}

func sendPacksRotation(t *testing.T, game *Game, commanderID uint32) int {
	t.Helper()
	var sent int
	inTx(t, game, commanderID, func(tx *Tx) error {
		var err error
		sent, err = tx.mailRotationPacks()
		return err
	})
	return sent
}

func TestCharacterization_Login_PacksRotation(t *testing.T) {
	t.Run("real_config_off", func(t *testing.T) {
		if c, _ := extraPacks(); c.RotationMail {
			t.Skip("rotation_mail is on in the real configuration")
		}
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		if n := sendPacksRotation(t, game, c.ID); n != 0 {
			t.Fatalf("sent %d", n)
		}
	})
	t.Run("on_once_per_activation", func(t *testing.T) {
		withExtraPacks(t, func(c *extraPacksConfig) { c.Enabled, c.RotationMail = true, true })
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		before := mailbox(t, game, c.ID)
		n := sendPacksRotation(t, game, c.ID)
		if n == 0 {
			t.Fatal("the active rotation sent no packs")
		}
		mails := mailbox(t, game, c.ID) - before
		if mails == 0 || mails > int64(n) {
			t.Fatalf("%d packs, %d mails", n, mails)
		}
		t.Logf("active rotation: %d packs, %d mails", n, mails)
		if again := sendPacksRotation(t, game, c.ID); again != 0 {
			t.Fatalf("the same activation sent %d again", again)
		}
		// another activation of the same rotation: again
		withRotation(t, map[string]any{"activated_at": "2026-12-01"})
		if again := sendPacksRotation(t, game, c.ID); again != n {
			t.Fatalf("the new activation sent %d, the first %d", again, n)
		}
	})
	t.Run("without_active_rotation", func(t *testing.T) {
		withExtraPacks(t, func(c *extraPacksConfig) { c.Enabled, c.RotationMail = true, true })
		withRotation(t, map[string]any{"active": ""})
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		if n := sendPacksRotation(t, game, c.ID); n != 0 {
			t.Fatalf("sent %d", n)
		}
	})
	t.Run("extra_packs_off", func(t *testing.T) {
		withExtraPacks(t, func(c *extraPacksConfig) { c.Enabled, c.RotationMail = false, true })
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		if n := sendPacksRotation(t, game, c.ID); n != 0 {
			t.Fatalf("sent %d", n)
		}
	})
}

// boats are the commander's ships by id.
func boats(t *testing.T, game *Game, commanderID uint32) []db.Ship {
	t.Helper()
	ships, err := game.DB.ListShipsByCommander(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	return ships
}

func TestCharacterization_Login_AutoLock(t *testing.T) {
	const laffey = 101171
	prepare := func(t *testing.T) (*Game, db.Commander) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, dayShop)
		inTx(t, game, c.ID, func(tx *Tx) error {
			_, err := tx.AddShip(laffey)
			return err
		})
		// without locks, to see what the login locks
		for _, s := range boats(t, game, c.ID) {
			if err := game.DB.SetShipLocked(context.Background(), db.SetShipLockedParams{IsLocked: false, ID: s.ID, CommanderID: c.ID}); err != nil {
				t.Fatal(err)
			}
		}
		return game, c
	}
	t.Run("login_on", func(t *testing.T) {
		if !autoLockOn {
			t.Fatal("auto_lock is off in the real configuration")
		}
		game, c := prepare(t)
		ships := boats(t, game, c.ID)
		n, err := lockOnePerGroup(context.Background(), game.DB.Queries, ships)
		if err != nil {
			t.Fatal(err)
		}
		groups := map[uint32]bool{}
		for _, s := range ships {
			groups[s.TemplateID/10] = true
		}
		if n != len(groups) {
			t.Fatalf("locked %d, there are %d groups", n, len(groups))
		}
		// of the two Laffeys (same level and template), the newest
		var laffeys []db.Ship
		for _, s := range boats(t, game, c.ID) {
			if s.TemplateID == laffey {
				laffeys = append(laffeys, s)
			}
		}
		if len(laffeys) != 2 || laffeys[0].IsLocked == laffeys[1].IsLocked {
			t.Fatalf("Laffey: %+v", laffeys)
		}
		fresh := laffeys[0]
		if laffeys[1].ID > fresh.ID {
			fresh = laffeys[1]
		}
		if !fresh.IsLocked {
			t.Fatal("the oldest one was left locked")
		}
		if n, _ := lockOnePerGroup(context.Background(), game.DB.Queries, boats(t, game, c.ID)); n != 0 {
			t.Fatalf("the second login locked %d", n)
		}
	})
	t.Run("login_off", func(t *testing.T) {
		if err := withConfig(t, "auto_lock.json", text(`{"enabled": false}`), loadAutoLock); err != nil {
			t.Fatal(err)
		}
		game, c := prepare(t)
		if n, _ := lockOnePerGroup(context.Background(), game.DB.Queries, boats(t, game, c.ID)); n != 0 {
			t.Fatalf("off, it locked %d", n)
		}
	})
	t.Run("new_ship", func(t *testing.T) {
		for _, on := range []bool{true, false} {
			if !on {
				if err := withConfig(t, "auto_lock.json", text(`{"enabled": false}`), loadAutoLock); err != nil {
					t.Fatal(err)
				}
			}
			game, c := prepare(t)
			var first, second uint32
			inTx(t, game, c.ID, func(tx *Tx) error {
				a, err := tx.AddShip(201211) // Javelin: a new group
				if err != nil {
					return err
				}
				b, err := tx.AddShip(201211)
				first, second = a.GetId(), b.GetId()
				return err
			})
			for _, s := range boats(t, game, c.ID) {
				switch s.ID {
				case first:
					if s.IsLocked != on {
						t.Errorf("on %v: the first of its group locked %v", on, s.IsLocked)
					}
				case second:
					if s.IsLocked {
						t.Errorf("on %v: the second of its group was left locked", on)
					}
				}
			}
		}
	})
}

// taskAccepted is the time the task was accepted (0 if it does not have it).
func taskAccepted(t *testing.T, game *Game, commanderID, id uint32) uint32 {
	t.Helper()
	rows, err := game.DB.ListTasks(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.TaskID == id {
			return r.AcceptTime
		}
	}
	return 0
}

func TestCharacterization_Login_Daily(t *testing.T) {
	yesterday := date(2026, 11, 29, 12, 0)
	today := date(2026, 12, 1, 12, 0)
	prepare := func(t *testing.T) (*Game, db.Commander) {
		t.Helper()
		game := newGame(t)
		c := newTestCommander(t, game.DB, yesterday)
		// the dailies accepted yesterday
		for _, id := range dailyTasks.ids {
			game.DB.DeleteCommanderTask(context.Background(), db.DeleteCommanderTaskParams{CommanderID: c.ID, TaskID: id})
		}
		if _, err := acceptTasks(context.Background(), game.DB.Queries, c.ID, dailyTasks.ids, uint32(yesterday.Unix())); err != nil {
			t.Fatal(err)
		}
		return game, c
	}
	renew := func(t *testing.T, game *Game, commanderID uint32, now time.Time) *dailyRenewal {
		t.Helper()
		r, err := renewDailiesForDay(context.Background(), game.DB.Queries, commanderID, now)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	t.Run("on", func(t *testing.T) {
		if !dailyTasks.on || !dailyTasks.dayReset || len(dailyTasks.ids) == 0 {
			t.Fatal("real daily_tasks.json: the dailies with daily_reset were expected")
		}
		game, c := prepare(t)
		r := renew(t, game, c.ID, today)
		if r == nil || len(r.removed) != len(dailyTasks.ids) {
			t.Fatalf("renewal %+v, expected %d", r, len(dailyTasks.ids))
		}
		for _, id := range dailyTasks.ids {
			if got := taskAccepted(t, game, c.ID, id); got != uint32(today.Unix()) {
				t.Errorf("%d accepted %d, expected today", id, got)
			}
		}
		if r := renew(t, game, c.ID, today.Add(time.Hour)); r != nil {
			t.Fatalf("the same day renewed %v", r.removed)
		}
	})
	t.Run("off", func(t *testing.T) {
		if err := withConfig(t, "daily_tasks.json", withEnabled(t, "daily_tasks.json", false), loadDailyTasks); err != nil {
			t.Fatal(err)
		}
		// The daily reset is the engine's, it is not turned off with the file
		game, c := prepare(t)
		if r := renew(t, game, c.ID, today); r == nil || len(r.removed) != len(dailyTasks.ids) {
			t.Fatalf("off: renewal %+v, expected the %d", r, len(dailyTasks.ids))
		}
	})
	t.Run("without_daily_reset", func(t *testing.T) {
		if err := withConfig(t, "daily_tasks.json", text(`{"enabled": true, "daily_reset": false}`), loadDailyTasks); err != nil {
			t.Fatal(err)
		}
		// daily_reset no longer turns off the daily reset
		game, c := prepare(t)
		if r := renew(t, game, c.ID, today); r == nil || len(r.removed) != len(dailyTasks.ids) {
			t.Fatalf("without daily_reset: renewal %+v, expected the %d", r, len(dailyTasks.ids))
		}
	})
}

// The Private Quarters weekly mission (7311) is given from level 80 on, once.
func TestCharacterization_Login_Weekly7311(t *testing.T) {
	if slices.Contains(weeklyFixedTasksAt(79), 7311) || !slices.Contains(weeklyFixedTasksAt(80), 7311) {
		t.Fatalf("level 79: %v; level 80: %v", weeklyFixedTasksAt(79), weeklyFixedTasksAt(80))
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	now := uint32(dayShop.Unix())
	has := func() bool {
		ids, err := game.DB.ListWeeklyTaskIDs(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(ids, 7311) || taskAccepted(t, game, c.ID, 7311) != 0
	}
	if _, err := acceptTasks(context.Background(), game.DB.Queries, c.ID, weeklyFixedTasksAt(79), now); err != nil {
		t.Fatal(err)
	}
	if has() {
		t.Fatal("level 79 already has 7311")
	}
	added, err := acceptTasks(context.Background(), game.DB.Queries, c.ID, weeklyFixedTasksAt(80), now)
	if err != nil {
		t.Fatal(err)
	}
	if !has() {
		t.Fatalf("level 80 without 7311 (it added %v)", added)
	}
	again, err := acceptTasks(context.Background(), game.DB.Queries, c.ID, weeklyFixedTasksAt(80), now)
	if err != nil {
		t.Fatal(err)
	}
	if again != nil && len(again.GetInfo()) > 0 {
		t.Fatalf("the second time it added %v", again.GetInfo())
	}
}

// The Mystery items in the bag become something from their pool, one by one.
func TestCharacterization_Login_Mystery(t *testing.T) {
	var id uint32
	for _, candidate := range []uint32{54012, 54013, 54014, 54015, 54016, 54017, 54018} {
		if mysteryPlaceholder(candidate) && len(dropPools[candidate]) > 0 {
			id = candidate
			break
		}
	}
	if id == 0 {
		t.Fatal("no Mystery Gear Part with a pool")
	}
	well := map[uint32]bool{}
	for _, ref := range dropPools[id] {
		well[ref.id] = true
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.Queries.AddItem(tx.ctx, db.AddItemParams{CommanderID: tx.commanderID, ItemID: id, Count: 3})
	})
	items := func() map[uint32]uint32 {
		rows, err := game.DB.ListItems(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		m := map[uint32]uint32{}
		for _, r := range rows {
			m[r.ItemID] = r.Count
		}
		return m
	}
	before := items()
	var n uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		var err error
		n, err = tx.convertMysteryItems()
		return err
	})
	after := items()
	if n != 3 || after[id] != 0 {
		t.Fatalf("converted %d, %d left", n, after[id])
	}
	won := uint32(0)
	for item, cnt := range after {
		if cnt > before[item] {
			if !well[item] {
				t.Errorf("got %d, which is not in %d's pool", item, id)
			}
			won += cnt - before[item]
		}
	}
	if won != 3 {
		t.Fatalf("got %d pieces, expected 3", won)
	}
	// again: nothing to convert
	inTx(t, game, c.ID, func(tx *Tx) error {
		var err error
		n, err = tx.convertMysteryItems()
		return err
	})
	if n != 0 {
		t.Fatalf("the second time it converted %d", n)
	}
}

// The research catch-up on login does not fail and is stable: twice in a
// row leave the same tasks.
func TestCharacterization_Login_CatchUp(t *testing.T) {
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	tasks := func() []db.ListTasksRow {
		rows, err := game.DB.ListTasks(context.Background(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	before := len(tasks())
	if err := game.syncTecCatchup(context.Background(), c.ID, dayShop); err != nil {
		t.Fatal(err)
	}
	first := tasks()
	if err := game.syncTecCatchup(context.Background(), c.ID, dayShop); err != nil {
		t.Fatal(err)
	}
	if second := tasks(); len(second) != len(first) {
		t.Fatalf("tasks: %d, %d after the first catch-up, %d after the second", before, len(first), len(second))
	}
	t.Logf("a new commander's tasks: %d before the catch-up, %d after", before, len(first))
}
