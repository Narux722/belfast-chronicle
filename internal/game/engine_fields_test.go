package game

// The ticks of the gold and oil fields.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Fields_Tick: the ticks go every 20 minutes from registration,
// and on each one the server sends SC_11004 with what the fields produced.
func TestEngine_Fields_Tick(t *testing.T) {
	record := time.Date(2026, 12, 1, 10, 7, 30, 0, time.UTC).Unix()
	for _, tc := range []struct {
		now  time.Time
		wait time.Time
	}{
		{time.Unix(record, 0), time.Unix(record+1200, 0)},
		{time.Unix(record+1199, 0), time.Unix(record+1200, 0)},
		{time.Unix(record+1200, 0), time.Unix(record+2400, 0)},
		{time.Unix(record+5000, 0), time.Unix(record+6000, 0)},
	} {
		if got := nextFieldTick(record, tc.now); !got.Equal(tc.wait) {
			t.Errorf("after %v: %v, expected %v", tc.now.Sub(time.Unix(record, 0)), got.Sub(time.Unix(record, 0)), tc.wait.Sub(time.Unix(record, 0)))
		}
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now().Add(-2*time.Hour))
	client := fakeClient(c.ID)
	if err := game.pushFieldTick(client); err != nil {
		t.Fatal(err)
	}
	msg := firstOne[*protobuf.SC_11004](t, client, 11004)
	fields := map[uint32]uint32{}
	for _, r := range msg.GetResourceList() {
		fields[r.GetType()] = r.GetNum()
	}
	if fields[ResourceOilField] == 0 || fields[ResourceGoldField] == 0 {
		t.Errorf("two hours after registration, fields %v: they should have produced", fields)
	}
}
