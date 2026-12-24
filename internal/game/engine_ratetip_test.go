package game

import (
	"encoding/json"
	"regexp"
	"testing"
)

// TestEngine_RateTip_EveryLineIsRead: every line of a construction's rate_tip that gives a
// rate is read, with the colon after the color or in it ("<color=#ffde38>Bristol:</color>
// 2.0%", the light pool's of January 2022), and the first one of a color is a rarity's.
func TestEngine_RateTip_EveryLineIsRead(t *testing.T) {
	rate := regexp.MustCompile(`[:：]\s*[0-9.]+%`)
	rarities := map[string]bool{}
	for _, name := range []string{"Ultra Rare", "Super Rare", "Elite", "Rare", "Normal", "Common"} {
		rarities[name] = true
	}
	tips := 0
	for id, raw := range activityClients() {
		var client struct {
			Tip []string `json:"rate_tip"`
		}
		if json.Unmarshal(raw, &client) != nil || len(client.Tip) == 0 {
			continue
		}
		tips++
		seen := map[string]bool{}
		for _, line := range client.Tip {
			match := rateTipLine.FindStringSubmatch(line)
			if match == nil {
				if rate.MatchString(rateTipTags.ReplaceAllString(line, "")) {
					t.Errorf("%d: %q isn't read", id, line)
				}
				continue
			}
			if color := match[1]; !seen[color] {
				seen[color] = true
				if name := match[2] + match[3]; !rarities[name] {
					t.Errorf("%d: the rate of the rarity in %q is %q's", id, color, name)
				}
			}
		}
	}
	if tips == 0 {
		t.Fatal("no rate_tip")
	}
	for line, name := range map[string]string{
		"<color=#ffde38>Bristol:</color> 2.0% <color=#92FC63>(UP!)</color>": "Bristol",
		"<color=#ffde38>Super Rare</color>: 7%":                             "Super Rare",
		"Normal: 55%": "Normal", "Elite:: 12%": "Elite", "通常：30%": "通常",
	} {
		if match := rateTipLine.FindStringSubmatch(line); match == nil || match[2]+match[3] != name {
			t.Errorf("%q is read as %v, want %q", line, match, name)
		}
	}
}
