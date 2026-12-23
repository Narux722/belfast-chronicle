package game

import "testing"

// TestEngine_BossCores: the Specialized Cores of a boss are the wikis', by
// chapter in the campaign and by stage in the events and the War Archives.
func TestEngine_BossCores(t *testing.T) {
	t.Cleanup(extDefaults["bossCoresExt"]())
	got := func(id uint32) uint32 {
		t.Helper()
		template := chapterTemplates[id]
		if template == nil || len(template.bosses) == 0 {
			t.Fatalf("no chapter %d with a boss", id)
		}
		cores := uint32(0)
		for _, drop := range scenarioDrops(template, expeditionTemplate{Type: expeditionTypeBoss}, scoreS) {
			if drop.GetType() == dropTypeVItem && drop.GetId() == vitemSpecializedCore {
				cores += drop.GetNumber()
			}
		}
		return cores
	}
	for id, want := range map[uint32]uint32{
		// the campaign, a chapter each
		101: 1, 204: 1, 304: 1, 404: 1, 501: 2, 604: 2, 702: 2, 804: 3, 901: 4, 1004: 5, 1103: 6, 1204: 7, 1301: 8, 1404: 9, 1501: 10, 1604: 11,
		// Hard
		10101: 5, 10304: 5, 10504: 6, 10701: 6, 10804: 7, 11004: 7, 11104: 8, 11201: 8, 11304: 9, 11404: 10,
		// Swirling Cherry Blossoms in the War Archives, Substellar Crepuscule's SP
		2100201: 2, 2100204: 3, 2100211: 4, 2100216: 6, 1880041: 10,
		// Confluence of Nothingness, whose stages go by T and HT
		1720001: 2, 1720003: 2, 1720004: 3, 1720006: 3, 1720021: 4, 1720026: 6, 1720041: 10,
		// The Enigma and the Shark; Vacation Lane; Universe in Unison; World-Spanning Arclight
		2200061: 2, 2200062: 3, 2200063: 4, 1450002: 2, 1450003: 3, 1450004: 5, 1450041: 10, 2200075: 5, 1590003: 4,
		// a story stage that shows no reward, an EX one
		1200001: 0, 1450051: 0,
	} {
		if n := got(id); n != want {
			t.Errorf("%d (%s): %d cores, wanted %d", id, chapterLabels()[id].name, n, want)
		}
	}
	// and every stage with rewards has some
	for id, template := range chapterTemplates {
		if len(template.awards) == 0 || len(template.bosses) == 0 || chapterOilRules()[id].extra {
			continue
		}
		if n := bossCores(template); n == 0 || n > 11 {
			t.Errorf("%d (%s): %d cores", id, chapterLabels()[id].name, n)
		}
	}
	// a common fleet gives none
	for _, drop := range scenarioDrops(chapterTemplates[1604], expeditionTemplate{}, scoreS) {
		if drop.GetId() == vitemSpecializedCore {
			t.Errorf("a common fleet gave %v", drop)
		}
	}
}
