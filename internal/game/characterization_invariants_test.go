//go:build !core

package game

// Critical invariants: what no change may break.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// idsOfPayment are the paid packs (the copy's pay_data_display.json) plus
// ids that do not exist.
func idsOfPayment(t *testing.T) []uint32 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataTest, "EN", "server", "pay_data_display.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	ids := []uint32{0, 1, 999999}
	for k := range rows {
		if id, err := strconv.ParseUint(k, 10, 32); err == nil {
			ids = append(ids, uint32(id))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// claimAll asks for each paid pack (CS_11501) and its refund (CS_11513) and
// checks the answer is never 0: with 0 the game would call the store's SDK
// and charge for real. Today it is 5002, unless the shop by rotation refuses
// a gems-for-oil exchange (6 limit, 1 without oil). Returns how many answers
// there were of each result.
func claimAll(t *testing.T) map[uint32]int {
	t.Helper()
	game := newGame(t)
	commander := newTestCommander(t, game.DB, date(2026, 12, 1, 12, 0))
	results := map[uint32]int{}
	for _, id := range idsOfPayment(t) {
		client := fakeClient(commander.ID)
		if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatalf("CS_11501 %d: %v", id, err)
		}
		r := firstOne[*protobuf.SC_11502](t, client, 11502).GetResult()
		results[r]++
		switch r {
		case 5002, chargeLimitReached, chargeNoOil:
		default:
			t.Errorf("CS_11501 %d: SC_11502 result %d", id, r)
		}
		client = fakeClient(commander.ID)
		if err := game.handleRefundCharge(client, &protobuf.CS_11513{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_11514](t, client, 11514).GetResult(); r != 5002 {
			t.Errorf("CS_11513 %d: SC_11514 result %d", id, r)
		}
	}
	if results[0] > 0 {
		t.Fatalf("CS_11501 answered 0 %d times", results[0])
	}
	t.Logf("results of SC_11502: %v", results)
	return results
}

func TestCharacterization_Payment_11501Always5002(t *testing.T) {
	t.Run("real_config", func(t *testing.T) {
		if shopScheme() == nil || !freePacksOn {
			t.Fatal("the real configuration has the shop by rotation and the free packs on")
		}
		claimAll(t)
	})
	t.Run("without_free_packs", func(t *testing.T) {
		if err := withConfig(t, "free_packs.json", text(`{"enabled": false}`), loadFreePacks); err != nil {
			t.Fatal(err)
		}
		claimAll(t)
	})
	t.Run("without_shop_by_rotation", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"shop_scheme.json": text(`{"enabled": false}`)}) {
			return
		}
		if shopScheme() != nil {
			t.Fatal("shop_scheme is still on")
		}
		// without the shop by rotation nothing goes through it: always 5002
		if r := claimAll(t); len(r) != 1 || r[5002] == 0 {
			t.Fatalf("results %v, expected only 5002", r)
		}
	})
	t.Run("nothing", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"shop_scheme.json": absent, "free_packs.json": absent}) {
			return
		}
		if shopScheme() != nil || freePacksOn {
			t.Fatal("the layer is still on")
		}
		if r := claimAll(t); len(r) != 1 || r[5002] == 0 {
			t.Fatalf("results %v, expected only 5002", r)
		}
	})
}

// contentsFixed says whether the paid pack brings something that is not
// drawn (gems or fixed items): its random boxes may give nothing that goes
// by mail.
func contentsFixed(id uint32) bool {
	pack := payPacks[id]
	return pack.Gems > 0 || len(pack.Drops) > 0
}

// mailbox counts the commander's mails.
func mailbox(t *testing.T, game *Game, commanderID uint32) int64 {
	t.Helper()
	n, err := game.DB.CountInboxMails(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// A free pack is delivered (mail and SC_11503 with the shop by rotation;
// only mail without it) and the answer is still 5002: the SDK is never called.
func TestCharacterization_Payment_FreePackWithoutSDK(t *testing.T) {
	// a pack the shop by rotation gives for free and that has contents
	pick := func(t *testing.T) uint32 {
		state := shopScheme()
		for _, id := range state.pay {
			if _, ok := openFreePack(id); ok && contentsFixed(id) {
				return id
			}
		}
		t.Fatal("no free pack of the shop by rotation has contents")
		return 0
	}
	t.Run("shop_by_rotation", func(t *testing.T) {
		id := pick(t)
		game := newGame(t)
		commander := newTestCommander(t, game.DB, date(2026, 12, 1, 12, 0))
		before := mailbox(t, game, commander.ID)
		client := fakeClient(commander.ID)
		if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_11502](t, client, 11502).GetResult(); r != 5002 {
			t.Fatalf("SC_11502 result %d", r)
		}
		if notice := firstOne[*protobuf.SC_11503](t, client, 11503); notice.GetShopId() != id {
			t.Fatalf("SC_11503 shop_id %d, expected %d", notice.GetShopId(), id)
		}
		if after := mailbox(t, game, commander.ID); after != before+1 {
			t.Fatalf("mails: %d -> %d, expected a new one", before, after)
		}
	})
	t.Run("free_packs_only", func(t *testing.T) {
		if !inProcessApart(t, map[string]*string{"shop_scheme.json": text(`{"enabled": false}`)}) {
			return
		}
		var id uint32
		for _, pid := range idsOfPayment(t) {
			if _, ok := openFreePack(pid); ok && contentsFixed(pid) && !payPacks[pid].CruisePass && payPacks[pid].LevelTo == 0 && payPacks[pid].Service != payServiceMonthCard { // the Trade License also sends the day's package (monthcard.go)
				id = pid
				break
			}
		}
		if id == 0 {
			t.Fatal("no free pack with contents")
		}
		game := newGame(t)
		commander := newTestCommander(t, game.DB, date(2026, 12, 1, 12, 0))
		before := mailbox(t, game, commander.ID)
		client := fakeClient(commander.ID)
		if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		ids := idsSent(t, client)
		if r := firstOne[*protobuf.SC_11502](t, client, 11502).GetResult(); r != 5002 {
			t.Fatalf("SC_11502 result %d", r)
		}
		for _, x := range ids {
			if x == 11503 {
				t.Fatalf("without the shop by rotation SC_11503 is not sent (sent %v)", ids)
			}
		}
		if after := mailbox(t, game, commander.ID); after != before+1 {
			t.Fatalf("mails: %d -> %d, expected a new one", before, after)
		}
	})
}

// A layer JSON with an error leaves that feature off, with its line in the
// log, and the server starts with the rest.
func TestCharacterization_Config_BrokenJSON(t *testing.T) {
	broken := text(`{"enabled": tru`)
	if !inProcessApart(t, map[string]*string{
		"fast_timers.json":   broken, // a loader in loadGameData's list
		"shop_scheme.json":   broken, // read once (sync.OnceValue)
		"chapter_stars.json": broken, // read once, mixed
	}) {
		return
	}
	// TestMain already ran loadGameData without error (otherwise we would not get here)
	if len(fastTimers.rules) != 0 {
		t.Errorf("broken fast_timers left %d rules", len(fastTimers.rules))
	}
	if shopScheme() != nil {
		t.Error("broken shop_scheme was left on")
	}
	if allStarsOnWin() {
		t.Error("broken chapter_stars left all_stars_on_win on")
	}
	// the rest, on as in the real configuration
	if !infiniteResources.Enabled || !freePacksOn {
		t.Errorf("the other features were turned off: infinite %v, free packs %v", infiniteResources.Enabled, freePacksOn)
	}
	seen := false
	for _, e := range logger.Recent(0) {
		if e.Scope != "LocalConfig" || e.Level != logger.LOG_LEVEL_WARN {
			continue
		}
		for _, f := range e.Fields {
			if f.Key == "file" && f.Value == "fast_timers.json" {
				seen = true
			}
		}
	}
	if !seen {
		t.Error("the LocalConfig file=fast_timers.json line is missing in the log")
	}
}

// The rules of table_overrides.json change the tables loaded in memory; the
// table files stay as they were. With the rule off ("disabled": true) the
// table is the file's.
func TestCharacterization_Overrides_InMemory(t *testing.T) {
	readFile := func(t *testing.T) (int, []byte) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dataTest, "EN", "ShareCfg", "gameset.json"))
		if err != nil {
			t.Fatal(err)
		}
		var rows map[string]struct {
			KeyValue int `json:"key_value"`
		}
		if err := json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		return rows["max_oil"].KeyValue, raw
	}
	t.Run("on", func(t *testing.T) {
		inFile, before := readFile(t)
		gameset, err := gamedata.Gameset()
		if err != nil {
			t.Fatal(err)
		}
		if gameset["max_oil"] != 999999 {
			t.Fatalf("max_oil in memory %d, the rule says 999999", gameset["max_oil"])
		}
		if inFile == 999999 {
			t.Fatal("the file already has 999999: the test cannot tell")
		}
		_, after := readFile(t)
		if !bytes.Equal(before, after) {
			t.Fatal("gameset.json changed on disk")
		}
		real, err := os.ReadFile(filepath.Join(realData, "EN", "ShareCfg", "gameset.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(real, after) {
			t.Fatal("the gameset.json copy is not equal to the real one")
		}
	})
	t.Run("off", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(realData, "EN", "server", "table_overrides.json"))
		if err != nil {
			t.Fatal(err)
		}
		var rules map[string]json.RawMessage
		if err := json.Unmarshal(raw, &rules); err != nil {
			t.Fatal(err)
		}
		var gameset []map[string]any
		if err := json.Unmarshal(rules["gameset"], &gameset); err != nil {
			t.Fatal(err)
		}
		for _, rule := range gameset {
			rule["disabled"] = true
		}
		rules["gameset"], _ = json.Marshal(gameset)
		fresh, _ := json.Marshal(rules)
		if !inProcessApart(t, map[string]*string{"table_overrides.json": text(string(fresh))}) {
			return
		}
		inFile, _ := readFile(t)
		gs, err := gamedata.Gameset()
		if err != nil {
			t.Fatal(err)
		}
		if int(gs["max_oil"]) != inFile {
			t.Fatalf("with the rule off max_oil %d, the file says %d", gs["max_oil"], inFile)
		}
	})
}
