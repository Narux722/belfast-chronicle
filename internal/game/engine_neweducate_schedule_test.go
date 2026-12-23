package game

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_NewEducate_MoodPlanByPlan: a plan's bonus counts the Mood that the
// ones before it leave, though the client takes it all with the schedule. With
// 62 Mood and four classes of 5 Fitness that cost 1, the first three get the
// 40% and the fourth doesn't, 26 in all, one by one and skipping them [wiki
// CN's own example].
func TestEngine_NewEducate_MoodPlanByPlan(t *testing.T) {
	const class = 1101
	for _, skip := range []bool{false, true} {
		ne := educateAt(1, 5)
		ne.Res[1], ne.Res[2] = 500, 62
		table := newEducateTable(t, ne)
		var plans []*protobuf.KVDATA
		for slot := uint32(1); slot <= 4; slot++ {
			plans = append(plans, &protobuf.KVDATA{Key: proto.Uint32(slot), Value: proto.Uint32(class)})
		}
		table.must(table.game.handleNewEducateSchedule(table.client, &protobuf.CS_29040{Id: proto.Uint32(1), Plans: plans}))
		if got := table.load(); got.Res[2] != 58 || len(got.PlanList) != 4 {
			t.Fatalf("%d Mood once scheduled, %v: expected 58 and four classes", got.Res[2], got.PlanList)
		}
		if skip {
			table.must(table.game.handleNewEducateScheduleSkip(table.client, &protobuf.CS_29046{Id: proto.Uint32(1)}))
		} else {
			for range 4 {
				table.must(table.game.handleNewEducateNextPlan(table.client, &protobuf.CS_29042{Id: proto.Uint32(1)}))
				table.finish(0)
			}
		}
		got := table.load()
		if gained := got.Attrs[101] - ne.Attrs[101]; gained != 26 || got.Res[2] != 58 || !got.planDone() {
			t.Errorf("skipping %v: %d Fitness and %d Mood after the four classes, expected 26 and 58", skip, gained, got.Res[2])
		}
	}
}

// TestEngine_NewEducate_AlternatingStatuses: an alternating status of Oceana's
// shop gives more of its stat one turn and less the next, on and on.
func TestEngine_NewEducate_AlternatingStatuses(t *testing.T) {
	const more, less = 2041, 2042 // Dexterity +20% and -20%
	ne := educateAt(1, 12)
	ne.Res[ne.resOfType(neResMood)] = 50
	ne.Buffs = append(ne.Buffs, neBuff{ID: more, Round: 12})
	table := newEducateTable(t, ne)
	for turn, want := range []uint32{less, more, less} {
		now := table.load()
		now.System, now.Node = neSysPhase, 0
		table.save(now)
		table.must(table.game.handleNewEducateChangePhase(table.client, &protobuf.CS_29025{Id: proto.Uint32(1)}))
		now = table.load()
		if now.buff(want) == nil || now.buff(more+less-want) != nil {
			t.Fatalf("%d turns on: +20%% %v, -20%% %v", turn+1, now.buff(more) != nil, now.buff(less) != nil)
		}
		sign := int64(20)
		if want == less {
			sign = -sign
		}
		if extra := now.bonus([]neDrop{{neDropAttr, 103, 100}}, nil); len(extra) != 1 || extra[0].Number != sign {
			t.Errorf("%d turns on: 100 Dexterity gets %v, expected %+d", turn+1, extra, sign)
		}
	}
}
