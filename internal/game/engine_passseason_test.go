package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// cruiseOfTest is a cruise pass (7020) with its season ending at end, every
// other one with no time at all.
func cruiseOfTest(t *testing.T, end time.Time) (activityConfig, battlepassConfig, *passTables) {
	t.Helper()
	const cruise = 7020
	for id, config := range activityConfigs {
		if config.Type != activityTypeCruise {
			continue
		}
		changed := config
		changed.Time = gamedata.Window{}
		if id == cruise {
			changed.Time = gamedata.Window{Start: end.Add(-60 * day), End: end}
		}
		activityConfigs[id] = changed
		t.Cleanup(func() { activityConfigs[id] = config })
	}
	pass, kind, ok := passOf(activityConfigs[cruise])
	if !ok || len(pass.Target) < 5 {
		t.Fatalf("%d is no pass: %+v", cruise, activityConfigs[cruise])
	}
	return activityConfigs[cruise], pass, kind
}

func compensationsOf(t *testing.T, game *Game, commanderID uint32) []db.Compensation {
	t.Helper()
	list, err := game.DB.ListCompensations(context.Background(), db.ListCompensationsParams{CommanderID: commanderID, Now: 0})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// TestEngine_CruiseSeason_Unclaimed: the levels reached and not claimed when
// a season ends come once as a compensation, for 30 days after it; the bonus
// track's only with the track bought.
func TestEngine_CruiseSeason_Unclaimed(t *testing.T) {
	game := newGame(t)
	end := time.Now().Add(-time.Hour).Truncate(time.Second)
	config, pass, kind := cruiseOfTest(t, end)
	commander := func(bought uint32) db.Commander {
		c := newTestCommander(t, game.DB, time.Now())
		inTx(t, game, c.ID, func(tx *Tx) error {
			// four levels reached, the first claimed
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams{
				CommanderID: c.ID, ActivityID: config.ID, Data1: pass.Target[3] + 1, Data2: bought, Data1List: db.IDList{pass.Target[0]},
			})
		})
		return c
	}
	sweep := func(c db.Commander, now time.Time) (sent int) {
		inTx(t, game, c.ID, func(tx *Tx) (err error) {
			sent, err = tx.compensateCruises(now)
			return err
		})
		return sent
	}
	owed := func(bought bool) db.Drops {
		var drops []*protobuf.DROPINFO
		for level := range 4 {
			if drop := passAward(kind, pass.Award, level); level > 0 && drop != nil {
				drops = mergeDrop(drops, drop[0], drop[1], drop[2])
			}
			if drop := passAward(kind, pass.AwardPay, level); bought && drop != nil {
				drops = mergeDrop(drops, drop[0], drop[1], drop[2])
			}
		}
		list, err := Mail{Title: "x", Attachments: resolveMysteryDrops(drops)}.check()
		if err != nil {
			t.Fatal(err)
		}
		return list
	}

	for _, bought := range []uint32{0, 1} {
		c := commander(bought)
		if n := sweep(c, end.Add(-time.Second)); n != 0 {
			t.Errorf("track %d: %d sent before the season ends", bought, n)
		}
		if n := sweep(c, end); n != 1 {
			t.Errorf("track %d: %d sent as it ends", bought, n)
		}
		if n := sweep(c, end.Add(day)); n != 0 {
			t.Errorf("track %d: %d sent the next day", bought, n)
		}
		list := compensationsOf(t, game, c.ID)
		if len(list) != 1 {
			t.Fatalf("track %d: %d compensations", bought, len(list))
		}
		sortDrops := func(drops db.Drops) db.Drops {
			return slices.SortedFunc(slices.Values(drops), func(a, b [3]uint32) int { return slices.Compare(a[:], b[:]) })
		}
		// what a Mystery item turns into is drawn each time: those go by how many
		got, want := sortDrops(list[0].Attachments), sortDrops(owed(bought == 1))
		drawn := map[uint32]bool{}
		for level := range 4 {
			for _, drop := range [][]uint32{passAward(kind, pass.Award, level), passAward(kind, pass.AwardPay, level)} {
				if len(drop) > 1 && drop[0] == dropTypeItem && mysteryPlaceholder(drop[1]) {
					for _, ref := range dropPools[drop[1]] {
						drawn[ref.id] = true
					}
				}
			}
		}
		split := func(drops db.Drops) (fixed db.Drops, luck uint32) {
			for _, drop := range drops {
				if drop[0] == dropTypeItem && drawn[drop[1]] {
					luck += drop[2]
				} else {
					fixed = append(fixed, drop)
				}
			}
			return fixed, luck
		}
		gotFixed, gotLuck := split(got)
		wantFixed, wantLuck := split(want)
		if !slices.Equal(gotFixed, wantFixed) || gotLuck != wantLuck {
			t.Errorf("track %d: sent %v, owed %v", bought, got, want)
		}
		if list[0].Expires != end.Add(30*day).Unix() {
			t.Errorf("track %d: it expires %v after the season", bought, time.Unix(list[0].Expires, 0).Sub(end))
		}
		if s := stateOf(t, game, c.ID, config); !slices.Equal(s.Data1List, pass.Target[:4]) {
			t.Errorf("track %d: levels claimed %v", bought, s.Data1List)
		}
		for i, want := range []bool{true, false} {
			client := fakeClient(c.ID)
			if err := game.handleClaimCompensation(client, &protobuf.CS_30104{RewardId: proto.Uint32(list[0].ID)}); err != nil {
				t.Fatal(err)
			}
			if ok := firstOne[*protobuf.SC_30105](t, client, 30105).GetResult() == 0; ok != want {
				t.Errorf("track %d, claim %d: given %v", bought, i+1, ok)
			}
		}
	}

	late := commander(1)
	if n := sweep(late, end.Add(30*day)); n != 0 {
		t.Errorf("%d sent 30 days after the season", n)
	}
	// a commander who never took part
	if c := newTestCommander(t, game.DB, time.Now()); sweep(c, end) != 0 {
		t.Error("something sent to a commander with no points")
	}

	// at login, and as the season ends with the game open
	c := commander(1)
	if err := game.engineOnLogin(context.Background(), c, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := len(compensationsOf(t, game, c.ID)); n != 1 {
		t.Errorf("%d compensations after a login", n)
	}
	c = commander(1)
	for i, want := range []int{1, 0} {
		client := fakeClient(c.ID)
		if err := game.cruiseNewDay(context.Background(), client, time.Now()); err != nil {
			t.Fatal(err)
		}
		told := 0
		for _, sent := range sentPackets(t, client) {
			if state, ok := sent.Msg.(*protobuf.SC_30101); ok && state.GetNumber() == 1 {
				told++
			}
		}
		if told != want {
			t.Errorf("new day %d: told %d times", i+1, told)
		}
	}
}

// TestEngine_CruiseSeason_Storable: every reward of every cruise pass can go
// in a compensation.
func TestEngine_CruiseSeason_Storable(t *testing.T) {
	tables, err := passData()
	if err != nil {
		t.Fatal(err)
	}
	cruise := tables[activityTypeCruise]
	for id, pass := range cruise.passes {
		for level := range pass.Target {
			for _, ids := range [][]uint32{pass.Award, pass.AwardPay} {
				drop := passAward(cruise, ids, level)
				if drop == nil {
					continue
				}
				for _, d := range resolveMysteryDrops([]*protobuf.DROPINFO{dropInfo(drop[0], drop[1], drop[2])}) {
					if !mailStorable(d.GetType(), d.GetId()) {
						t.Errorf("pass %d, level %d: %v can't go in one", id, level+1, d)
					}
				}
			}
		}
	}
}

// TestEngine_MergeDrops_MetaApart: two of a META ship go in two lines, as the
// client turns one duplicate a line into crystals; an ordinary ship and an
// item add up.
func TestEngine_MergeDrops_MetaApart(t *testing.T) {
	newBase(t)
	meta := uint32(0)
	for id := range metaBreakouts {
		meta = max(meta, id)
	}
	if meta == 0 {
		t.Fatal("no META ship")
	}
	got := mergeDrops([]*protobuf.DROPINFO{
		dropInfo(dropTypeShip, meta, 1), dropInfo(dropTypeItem, 20001, 2), dropInfo(dropTypeShip, meta, 2), dropInfo(dropTypeItem, 20001, 3),
		dropInfo(dropTypeShip, 101031, 1), dropInfo(dropTypeShip, 101031, 1),
	})
	var lines [][3]uint32
	for _, drop := range got {
		lines = append(lines, [3]uint32{drop.GetType(), drop.GetId(), drop.GetNumber()})
	}
	want := [][3]uint32{
		{dropTypeShip, meta, 1}, {dropTypeItem, 20001, 5}, {dropTypeShip, meta, 1}, {dropTypeShip, meta, 1}, {dropTypeShip, 101031, 2},
	}
	if !slices.Equal(lines, want) {
		t.Errorf("lines = %v, want %v", lines, want)
	}
}
