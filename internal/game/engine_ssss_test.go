package game

import (
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_SSSS_SupportGauges: on T2 (Rikka and the first Kaiju) the
// squad flag comes with the fourth defeated enemy and the Kaiju flag with
// the tenth move; in Clearing Mode both from the start; on a TSS map its
// own flags from the start; a map without a gauge gets nothing. SP draws one
// of its three pilots and one of its two Kaiju, and keeps them.
func TestEngine_SSSS_SupportGauges(t *testing.T) {
	session := func(id uint32, loop bool, kills, steps uint32) *chapterSession {
		info := &protobuf.CURRENTCHAPTERINFO{KillCount: proto.Uint32(kills), MoveStepCount: proto.Uint32(steps)}
		if loop {
			info.LoopFlag = proto.Uint32(1)
		}
		return &chapterSession{template: &chapterTemplate{id: id}, info: info}
	}
	cases := []struct {
		name         string
		id           uint32
		loop         bool
		kills, steps uint32
		want         []uint32
	}{
		{"T2 empty", 1590002, false, 3, 9, nil},
		{"T2 squad full", 1590002, false, 4, 9, []uint32{9401}},
		{"T2 both full", 1590002, false, 4, 10, []uint32{9401, 9461}},
		{"T4 clearing mode", 1590004, true, 0, 0, []uint32{9441, 9481}},
		{"TSS1 own flags", 1590021, false, 0, 0, []uint32{9441, 9481}},
		{"T1 no gauge", 1590001, true, 9, 99, nil},
	}
	for _, c := range cases {
		s := session(c.id, c.loop, c.kills, c.steps)
		s.fillSupportGauges()
		got := slices.Clone(s.info.GetBuffList())
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: buff_list %v, expected %v", c.name, got, c.want)
		}
	}
	pilots, kaiju := map[uint32]bool{}, map[uint32]bool{}
	for range 200 {
		sp := session(1590041, false, 4, 9)
		sp.fillSupportGauges()
		if got := sp.info.GetBuffList(); len(got) != 1 || !slices.Contains([]uint32{9401, 9421, 9441}, got[0]) {
			t.Fatalf("SP squad full: buff_list %v", got)
		}
		sp.info.MoveStepCount = proto.Uint32(10)
		for range 3 {
			sp.fillSupportGauges()
		}
		got := sp.info.GetBuffList()
		if len(got) != 2 || !slices.Contains([]uint32{9461, 9481}, got[1]) {
			t.Fatalf("SP both full: buff_list %v", got)
		}
		pilots[got[0]], kaiju[got[1]] = true, true
	}
	if len(pilots) != 3 || len(kaiju) != 2 {
		t.Errorf("SP draws %d pilots and %d Kaiju", len(pilots), len(kaiju))
	}
	won := session(1590002, true, 0, 0)
	won.fillSupportGauges()
	counted := 0
	for _, event := range buffWinEvents(won) {
		if taskConfigs[18981].target.matches(event.Target) {
			counted++
		}
	}
	if counted == 0 {
		t.Error("a win with the gauges full doesn't count for 18981")
	}
}

// TestEngine_SSSS_GaugesOnSortie: the flags a map starts with are in the
// sortie's own answer: TSS1's strategy holds them, and the panel shows no
// picture for a full gauge without its flag.
func TestEngine_SSSS_GaugesOnSortie(t *testing.T) {
	official(t)
	const stage, laffey = 1590021, 101171
	openTestActivity(t, 4932, activityConfigs[4932].Type)
	game, cid, _ := sortieOfTest(t, stage, []uint32{laffey}, 0)
	session, err := loadChapter(t.Context(), game.DB.Queries, cid)
	if err != nil {
		t.Fatal(err)
	}
	got := slices.Clone(session.info.GetBuffList())
	slices.Sort(got)
	if !slices.Equal(got, []uint32{9441, 9481}) {
		t.Errorf("TSS1 starts with the flags %v", got)
	}
}
