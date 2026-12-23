package game

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_NewEducate_SkippedSchedule: a schedule skipped leaves what the
// client counts from the reply, every plan's own drops first and the bonuses
// after them, each step within the limits: with 100 Mood and half of its gains
// taken, five plans that give 6 end in 85, not in 97.
func TestEngine_NewEducate_SkippedSchedule(t *testing.T) {
	ne := educateAt(1, 12)
	mood := ne.resOfType(neResMood)
	var rest uint32 // a plan that only gives Mood
	for _, id := range sortedKeys(nePlans) {
		if drops := neDropsOf(nePlans[id].Result); len(drops) == 1 && drops[0] == (neDrop{neDropRes, mood, 6}) {
			rest = id
			break
		}
	}
	if rest == 0 {
		t.Fatal("no plan gives 6 Mood")
	}
	ne.System, ne.PlanSet, ne.Res[mood] = neSysPlan, true, 100
	for slot := uint32(1); slot <= 5; slot++ {
		ne.PlanList = append(ne.PlanList, [2]uint32{slot, rest})
	}
	ne.Buffs = append(ne.Buffs, neBuff{ID: 41211, Round: 12}) // Turbocharge Mode: Mood gained -50%
	table := newEducateTable(t, ne)
	table.must(table.game.handleNewEducateScheduleSkip(table.client, &protobuf.CS_29046{Id: proto.Uint32(1)}))
	after := table.load()
	var reply *protobuf.SC_29047
	for _, sent := range sentPackets(t, table.client) {
		if msg, ok := sent.Msg.(*protobuf.SC_29047); ok {
			reply = msg
		}
	}
	counted := ne.Res[mood]
	for _, list := range [][]*protobuf.TBDROP{reply.GetDrop().GetBaseDrop(), reply.GetDrop().GetBenefitDrop()} {
		for _, drop := range list {
			if drop.GetType() == neDropRes && drop.GetId() == mood {
				counted = min(max(counted+int64(drop.GetNumber()), neResources[mood].Min), neResources[mood].Max)
			}
		}
	}
	if after.Res[mood] != 85 || counted != after.Res[mood] || !after.planDone() {
		t.Errorf("%d Mood after the schedule, the client counts %d; expected 85", after.Res[mood], counted)
	}
}
