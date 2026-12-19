package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// roundDrops is what round n (0 first) of a hub gives at now, as type, id and
// number.
func roundDrops(t *testing.T, hub uint32, n int, now time.Time) [][3]uint32 {
	t.Helper()
	config := miniGameHub[hub]
	var drops []*protobuf.DROPINFO
	if stages := miniGameStages(config, nil); n < len(stages) {
		drops = configDrops(stages[n : n+1])
	}
	drops, err := miniGameRoundVouchers(config, drops, now)
	if err != nil {
		t.Fatal(err)
	}
	var out [][3]uint32
	for _, drop := range drops {
		out = append(out, [3]uint32{drop.GetType(), drop.GetId(), drop.GetNumber()})
	}
	return out
}

// TestEngine_MiniGameRoundsGiveURVouchers: each round of "Ready, Go! Racing
// Relay" (To You, My Hero) gives what the client shows for its day and 15 of
// the event's UR vouchers, 105 in all [EN wiki, To You, My Hero: "Each round
// completed will also award 15 ... to a total of 105 UR Vouchers"]; with the
// event over, no vouchers.
func TestEngine_MiniGameRoundsGiveURVouchers(t *testing.T) {
	config, ok := activityConfigs[51226]
	if !ok {
		t.Skip("this data has no To You, My Hero")
	}
	// its exchange page open, whatever runs today
	now := time.Now()
	saved := config
	config.Time = gamedata.Window{Start: now.AddDate(0, 0, -1), End: now.AddDate(0, 0, 1)}
	activityConfigs[51226] = config
	t.Cleanup(func() { activityConfigs[51226] = saved })
	vouchers := uint32(0)
	for n := range 7 {
		drops := roundDrops(t, 80, n, now)
		// a round's own drop may be two (day 4: two Tech Boxes)
		last := len(drops) - 1
		if last < 1 || drops[last] != [3]uint32{8, 66142, 15} {
			t.Fatalf("round %d gives %v, expected its drop and 15 of 8:66142", n+1, drops)
		}
		vouchers += drops[last][2]
	}
	if vouchers != 105 {
		t.Errorf("the seven rounds give %d vouchers, expected 105", vouchers)
	}
	if drops := roundDrops(t, 80, 0, config.Time.End.AddDate(0, 1, 0)); len(drops) != 1 {
		t.Errorf("with the event over a round gives %v, expected its drop alone", drops)
	}
}
