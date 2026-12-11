package game

// Tests of the clear bonus of chapters 9 to 16.

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
)

// bonusOfWiki reads the "Coins (clear)" (or "Avg Coins (clear)") column of
// the "Oil Caps and Farming Efficiency" table of the chapter's EN wiki page:
// [min, max] per stage.
func bonusOfWiki(t *testing.T, chapter int) map[uint32][2]uint32 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "assets", "wiki", "en", "texto", "Chapter "+strconv.Itoa(chapter)+".md"))
	if err != nil {
		t.Skipf("no downloaded EN wiki: %v", err)
	}
	text := string(raw)
	text = text[strings.Index(text, "Oil Caps and Farming Efficiency"):]
	numbers := regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)
	bonuses := map[uint32][2]uint32{}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		cell := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "|"))
		m := regexp.MustCompile(`^` + strconv.Itoa(chapter) + `-([1-4])$`).FindStringSubmatch(cell)
		if m == nil {
			continue
		}
		var cells []string // the cells that follow (lines that start with "|")
		for _, next := range lines[i+1:] {
			if l := strings.TrimSpace(next); strings.HasPrefix(l, "|") {
				cells = append(cells, strings.TrimSpace(strings.TrimPrefix(l, "|")))
			}
			if len(cells) == 6 {
				break
			}
		}
		if len(cells) < 6 {
			continue
		}
		value := cells[5]                           // Map | escort | boss | sub | per sortie | map | clear
		if j := strings.Index(value, ","); j >= 0 { // 15-4: "~2852-3097, 2970": the range
			value = value[:j]
		}
		var vals []uint32
		for _, n := range numbers.FindAllString(value, -1) {
			f, _ := strconv.ParseFloat(n, 64)
			vals = append(vals, uint32(math.Round(f)))
		}
		stage, _ := strconv.Atoi(m[1])
		id := uint32(chapter*100 + stage)
		switch len(vals) {
		case 1:
			bonuses[id] = [2]uint32{vals[0], vals[0]}
		case 2:
			bonuses[id] = [2]uint32{vals[0], vals[1]}
		}
	}
	return bonuses
}

// TestOracle_Clear_BonusOfWiki: the bonus of each stage of chapters 9 to 16
// is the EN wiki's (weak wiki).
func TestOracle_Clear_BonusOfWiki(t *testing.T) {
	for chapter := 9; chapter <= 16; chapter++ {
		wiki := bonusOfWiki(t, chapter)
		if len(wiki) != 4 {
			t.Errorf("chapter %d: the wiki gives %d stages (%v)", chapter, len(wiki), wiki)
		}
		for id, rank := range wiki {
			if got := clearBonusCoins[id]; got != rank {
				t.Errorf("%d: bonus %v, the wiki %v", id, got, rank)
			}
		}
	}
}

// TestEngine_Clear_Bonus: defeating 9-1's boss in clearing mode adds gold
// within 650–750; outside clearing mode, with another fleet or before 9, nothing.
func TestEngine_Clear_Bonus(t *testing.T) {
	boss := expeditionTemplate{Type: expeditionTypeBoss}
	common := expeditionTemplate{Type: 1}
	cleared := func(id uint32, loop bool) *chapterSession {
		s := &chapterSession{template: chapterTemplateFor(id, loop)}
		s.info = newChapter(s.template, sortieFleets{}, 0)
		if loop {
			s.info.LoopFlag = proto.Uint32(1)
		}
		return s
	}
	s := cleared(901, true)
	seen := map[uint32]bool{}
	for range 2000 {
		d := clearBonus(s, boss)
		if len(d) != 1 || d[0].GetType() != dropTypeResource || d[0].GetId() != ResourceGold || d[0].GetNumber() < 650 || d[0].GetNumber() > 750 {
			t.Fatalf("9-1 in clearing mode: %v (gold 650–750)", d)
		}
		seen[d[0].GetNumber()] = true
	}
	if !seen[650] || !seen[750] {
		t.Errorf("the draw does not reach the edges of 650–750")
	}
	for _, tc := range []struct {
		s    *chapterSession
		exp  expeditionTemplate
		name string
	}{{cleared(901, false), boss, "9-1 normal"}, {s, common, "9-1 common fleet"}, {cleared(804, true), boss, "8-4 in clearing mode"}} {
		if d := clearBonus(tc.s, tc.exp); len(d) != 0 {
			t.Errorf("%s: bonus %v", tc.name, d)
		}
	}
}
