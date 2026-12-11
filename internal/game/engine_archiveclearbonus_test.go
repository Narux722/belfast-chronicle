package game

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"
)

// TestEngine_Clear_ArchiveBonus: a War Archives D map's boss in clearing
// mode gives its gold (600–700 on the first D map, 1050–1150 on the third)
// and 3 to 7 or 3 to 9 T2 or T3 upgrade parts; an archive A map or a D map
// out of clearing mode give nothing.
func TestEngine_Clear_ArchiveBonus(t *testing.T) {
	boss := expeditionTemplate{Type: expeditionTypeBoss}
	byName := map[string]uint32{}
	for id, name := range archiveChapterNames() {
		if current, ok := byName[name]; !ok || id < current {
			byName[name] = id
		}
	}
	for _, name := range []string{"D1", "D3", "A1"} {
		if byName[name] == 0 {
			t.Fatalf("no War Archives stage named %s", name)
		}
	}
	session := func(id uint32, loop bool) *chapterSession {
		s := &chapterSession{template: chapterTemplateFor(id, loop)}
		s.info = newChapter(s.template, sortieFleets{}, 0)
		if loop {
			s.info.LoopFlag = proto.Uint32(1)
		}
		return s
	}
	for name, want := range map[string]struct{ gold, parts [2]uint32 }{
		"D1": {[2]uint32{600, 700}, [2]uint32{3, 7}},
		"D3": {[2]uint32{1050, 1150}, [2]uint32{3, 9}},
	} {
		s := session(byName[name], true)
		for range 500 {
			drops := clearBonus(s, boss)
			gold, parts := uint32(0), uint32(0)
			for _, d := range drops {
				switch {
				case d.GetType() == dropTypeResource && d.GetId() == ResourceGold:
					gold += d.GetNumber()
				case d.GetType() == dropTypeItem && slices.Contains(clearBonusParts, d.GetId()):
					parts += d.GetNumber()
				default:
					t.Fatalf("%s: %v is not gold or a T2/T3 part", name, d)
				}
			}
			if gold < want.gold[0] || gold > want.gold[1] || parts < want.parts[0] || parts > want.parts[1] {
				t.Fatalf("%s: gold %d, %d parts; expected %v and %v", name, gold, parts, want.gold, want.parts)
			}
		}
	}
	if d := clearBonus(session(byName["D1"], false), boss); len(d) != 0 {
		t.Errorf("D1 out of clearing mode: %v", d)
	}
	if d := clearBonus(session(byName["A1"], true), boss); len(d) != 0 {
		t.Errorf("A1 in clearing mode: %v", d)
	}
}
