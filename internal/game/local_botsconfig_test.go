//go:build !core

package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/logger"
)

// TestLocal_BotsConfig_ShippedFilesKnowEveryKey: the exercise and guild bot
// files the server folder and the test profile ship have no key the
// readers don't know.
func TestLocal_BotsConfig_ShippedFilesKnowEveryKey(t *testing.T) {
	for _, dir := range []string{filepath.Join(realData, "EN", "server"), testProfileDir} {
		raw, err := os.ReadFile(filepath.Join(dir, exerciseBotsFile))
		if err != nil {
			t.Fatal(err)
		}
		var exercise exerciseBotsConfig
		if err := decodeExerciseBots(raw, &exercise); err != nil {
			t.Errorf("%s: %v", dir, err)
		}
		if raw, err = os.ReadFile(filepath.Join(dir, guildBotsFile)); err != nil {
			t.Fatal(err)
		}
		guild := defaultGuildBotsConfig()
		if err := decodeGuildBots(raw, &guild); err != nil {
			t.Errorf("%s: %v", dir, err)
		}
	}
}

// TestLocal_ExerciseBots_UnknownKeyLeavesThemOff: a key the file's reader
// doesn't know (a typo of one) leaves the bots off and the loader says
// which; a note (a key that starts with "_") doesn't.
func TestLocal_ExerciseBots_UnknownKeyLeavesThemOff(t *testing.T) {
	t.Run("unknown key", func(t *testing.T) {
		err := withConfig(t, exerciseBotsFile, withFields(t, exerciseBotsFile, map[string]any{"enabled": true, "rival_poool": 5}), loadExerciseBots)
		if err == nil || !strings.Contains(err.Error(), "rival_poool") {
			t.Fatalf("the loader's error %v does not name the unknown key", err)
		}
		if len(exerciseBots) > 0 || len(exerciseBotList) > 0 {
			t.Fatal("with an unknown key the bots are on")
		}
	})
	t.Run("note", func(t *testing.T) {
		if err := withConfig(t, exerciseBotsFile, withFields(t, exerciseBotsFile, map[string]any{"enabled": true, "_note": "a note"}), loadExerciseBots); err != nil {
			t.Fatalf("with a note: %v", err)
		}
		if len(exerciseBots) == 0 {
			t.Fatal("with a note the bots are off")
		}
	})
}

// TestLocal_GuildBots_UnknownKeyLeavesThemOff: a key the file's reader
// doesn't know (a typo of one) leaves the bots off with a warning that
// names it; a note (a key that starts with "_") doesn't.
func TestLocal_GuildBots_UnknownKeyLeavesThemOff(t *testing.T) {
	t.Run("unknown key", func(t *testing.T) {
		seq := lastLog()
		if err := withConfig(t, guildBotsFile, withFields(t, guildBotsFile, map[string]any{"enabled": true, "tick_minutse": 5}), loadGuildBots); err != nil {
			t.Fatal(err)
		}
		if guildBotsConf != nil {
			t.Fatal("with an unknown key the bots are on")
		}
		named := false
		for _, e := range logger.Recent(seq) {
			named = named || (e.Level == logger.LOG_LEVEL_WARN && strings.Contains(e.Message, "tick_minutse"))
		}
		if !named {
			t.Fatal("no warning names the unknown key")
		}
	})
	t.Run("note", func(t *testing.T) {
		if err := withConfig(t, guildBotsFile, withFields(t, guildBotsFile, map[string]any{"enabled": true, "_note": "a note"}), loadGuildBots); err != nil {
			t.Fatal(err)
		}
		if guildBotsConf == nil {
			t.Fatal("with a note the bots are off")
		}
	})
}
