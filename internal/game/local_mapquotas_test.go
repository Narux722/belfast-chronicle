//go:build !core

package game

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Maps_WithoutQuotas: off (map_quotas.json), the engine's quotas;
// on, it doesn't apply them and tells the game the day's wins, as the game
// counts them.
func TestLocal_Maps_WithoutQuotas(t *testing.T) {
	if err := withConfig(t, mapQuotasFile, text(`{"enabled": false}`), loadMapQuotas); err != nil {
		t.Fatal(err)
	}
	quotasOfDay(t, func(hardRefusal func() string, onEnter func() *protobuf.SC_13201) {
		if err := withConfig(t, mapQuotasFile, text(`{"enabled": true}`), loadMapQuotas); err != nil {
			t.Fatal(err)
		}
		if r := hardRefusal(); r != "" {
			t.Errorf("layer on: refused (%s)", r)
		}
		// three wins on a Hard map and one on an SP stage today (quotasOfDay)
		layer := onEnter()
		if layer.GetEliteExpeditionCount() != 3 || len(layer.GetChapterCountList()) != 1 || layer.GetChapterCountList()[0].GetCount() != 1 {
			t.Errorf("layer on: elite %d, chapters %v; the day's wins, 3 and [1], were expected", layer.GetEliteExpeditionCount(), layer.GetChapterCountList())
		}
	})
}

// TestLocal_Maps_GameWithoutQuotas: with map_quotas.json on, the game gets
// the rows it checks its own count of the day against with a quota no day
// reaches: every stage with a daily count and the Hard maps' quota. It counts
// by itself, so with the official rows it refused the second win of an SP
// stage until the next login. The count stays above 0: with 0 the stage
// stops being an SP one for the game (Chapter:IsSpChapter). Off, it keeps its
// own rows.
func TestLocal_Maps_GameWithoutQuotas(t *testing.T) {
	limited := map[string]bool{}
	for id, rule := range chapterQuotaRules() {
		if rule.count > 0 {
			limited[strconv.FormatUint(uint64(id), 10)] = true
		}
	}
	if len(limited) == 0 || eliteQuota() != 3 {
		t.Fatalf("the official tables: %d stages with a daily count, elite_quota %d", len(limited), eliteQuota())
	}
	if err := withConfig(t, mapQuotasFile, text(`{"enabled": false}`), loadMapQuotas); err != nil {
		t.Fatal(err)
	}
	derived := ClientDerived(time.Now())
	if row, ok := derived["gameset"]["elite_quota"]; ok {
		t.Errorf("off, the game gets elite_quota %v", row)
	}
	for id, row := range derived["chapter_template"] {
		if _, ok := row["count"]; ok {
			t.Errorf("off, the game gets chapter %s with count %v", id, row["count"])
		}
	}
	if err := withConfig(t, mapQuotasFile, text(`{"enabled": true}`), loadMapQuotas); err != nil {
		t.Fatal(err)
	}
	derived = ClientDerived(time.Now())
	if got, _ := derived["gameset"]["elite_quota"]["key_value"].(int); got < 100 {
		t.Errorf("on, elite_quota %d, one no day reaches was expected", got)
	}
	for id := range limited {
		if got, _ := derived["chapter_template"][id]["count"].(int); got < 100 {
			t.Fatalf("on, chapter %s gets a daily count of %d: above 0, for it to stay an SP stage, and one no day reaches", id, got)
		}
	}
	for id := range derived["chapter_template"] {
		if _, ok := derived["chapter_template"][id]["count"]; ok && !limited[id] {
			t.Errorf("on, chapter %s, without a daily count, gets one", id)
		}
	}
}

// TestLocal_Config_KeyMisspelled: a key the configuration does not have (a
// typo) leaves the feature off and the loader says so, like a syntax error;
// the note keys ("_comment") pass.
func TestLocal_Config_KeyMisspelled(t *testing.T) {
	if err := withConfig(t, mapQuotasFile, text(`{"_comment": "a note", "enabled": true}`), loadMapQuotas); err != nil || !mapQuotasLifted() {
		t.Fatalf("with a note: %v, on %v", err, mapQuotasLifted())
	}
	err := withConfig(t, mapQuotasFile, text(`{"enabled": true, "enabeld": true}`), loadMapQuotas)
	if err == nil || !strings.Contains(err.Error(), "enabeld") {
		t.Errorf("misspelled key: %v, the error with its name was expected", err)
	}
	if mapQuotasLifted() {
		t.Error("with a misspelled key the feature was left on")
	}
}
