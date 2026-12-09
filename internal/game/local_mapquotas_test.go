//go:build !core

package game

import (
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Maps_WithoutQuotas: off (map_quotas.json), the engine's quotas;
// on, it neither counts nor applies them.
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
		layer := onEnter()
		if layer.GetEliteExpeditionCount() != 0 || len(layer.GetChapterCountList()) != 0 {
			t.Errorf("layer on: elite %d, chapters %v; nothing used was expected", layer.GetEliteExpeditionCount(), layer.GetChapterCountList())
		}
	})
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
