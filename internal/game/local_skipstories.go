//go:build !core

package game

// Skip chapter cutscenes in Clearing Mode / Auto-Search (local, 2026-11-29).
//
// In the official client (ChapterOpCommand.PlayChapterStory / NewStoryMgr),
// unplayed chapter stories always play even in Auto-Search and interrupt
// farming. Once a story's id is in SC_11003.story_list, NewStoryMgr:IsPlayed
// returns true and the client skips it immediately.
//
// With data/EN/server/skip_chapter_stories.json {"enabled": true}, the server
// resolves every story referenced by chapter_template (pre_story,
// story_refresh, story_refresh_boss, defeat_story) through GameCfg/story.json
// (region index + index_again) and merges those ids into SC_11003.story_list
// in memory only — commander_stories in SQLite is never modified, so turning
// enabled: false restores the commander's exact played list. Tutorials and
// Operation Siren stories (not in chapter_template) are untouched.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/region"
)

var skipChapterStoryIDs []uint32

func loadSkipChapterStories() error {
	skipChapterStoryIDs = nil
	raw, err := gamedata.ServerFile("skip_chapter_stories.json")
	if err != nil || raw == nil {
		return err
	}
	file := struct {
		Enabled bool `json:"enabled"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		return fmt.Errorf("skip_chapter_stories.json: %w", err)
	}
	if !file.Enabled {
		return nil
	}

	nameToIDs, err := loadStoryNameIndex()
	if err != nil {
		return err
	}
	chapters, err := gamedata.Table[struct {
		PreStory         json.RawMessage `json:"pre_story"`
		StoryRefresh     json.RawMessage `json:"story_refresh"`
		StoryRefreshBoss json.RawMessage `json:"story_refresh_boss"`
		DefeatStory      json.RawMessage `json:"defeat_story"`
	}]("chapter_template")
	if err != nil {
		return err
	}

	seen := map[uint32]bool{}
	addRef := func(raw json.RawMessage) {
		if len(raw) == 0 {
			return
		}
		var oneStr string
		if json.Unmarshal(raw, &oneStr) == nil {
			for _, id := range nameToIDs[strings.ToUpper(strings.TrimSpace(oneStr))] {
				seen[id] = true
			}
			return
		}
		var oneNum uint32
		if json.Unmarshal(raw, &oneNum) == nil {
			if oneNum > 0 {
				seen[oneNum] = true
			}
			return
		}
		var list []json.RawMessage
		if json.Unmarshal(raw, &list) == nil {
			for _, item := range list {
				var s string
				if json.Unmarshal(item, &s) == nil {
					for _, id := range nameToIDs[strings.ToUpper(strings.TrimSpace(s))] {
						seen[id] = true
					}
					continue
				}
				var n uint32
				if json.Unmarshal(item, &n) == nil && n > 0 {
					seen[n] = true
				}
			}
		}
	}

	for _, row := range chapters {
		addRef(row.PreStory)
		addRef(row.StoryRefresh)
		addRef(row.StoryRefreshBoss)
		addRef(row.DefeatStory)
	}

	ids := make([]uint32, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	skipChapterStoryIDs = ids
	logger.WithFields("SkipStories").Info(fmt.Sprintf("on: %d chapter story ids added to SC_11003.story_list (campaign & events, DB untouched)", len(ids)))
	return nil
}

// loadStoryNameIndex maps uppercase story script names to all their numeric
// ids in the region's story index and index_again (GameCfg/story.json).
func loadStoryNameIndex() (map[string][]uint32, error) {
	raw, err := os.ReadFile(filepath.Join(gamedata.RegionDir(), "GameCfg", "story.json"))
	if err != nil {
		return nil, fmt.Errorf("GameCfg/story.json: %w", err)
	}
	var files map[string]json.RawMessage
	if err := json.Unmarshal(raw, &files); err != nil {
		return nil, err
	}
	out := map[string][]uint32{}
	addIndex := func(key string) {
		blob, ok := files[key]
		if !ok {
			return
		}
		var byKey map[string]string
		if json.Unmarshal(blob, &byKey) == nil {
			for k, name := range byKey {
				if id, err := strconv.ParseUint(k, 10, 32); err == nil && name != "" {
					u := strings.ToUpper(strings.TrimSpace(name))
					out[u] = append(out[u], uint32(id))
				}
			}
			return
		}
		var list []*string
		if json.Unmarshal(blob, &list) == nil {
			for i, name := range list {
				if name != nil && *name != "" {
					u := strings.ToUpper(strings.TrimSpace(*name))
					out[u] = append(out[u], uint32(i+1))
				}
			}
		}
	}
	addIndex(storyIndexes[region.Current()])
	addIndex("index_again")
	return out, nil
}

// withSkippedChapterStories merges skipChapterStoryIDs into the commander's
// played stories for SC_11003.story_list when skip_chapter_stories.json is on.
func withSkippedChapterStories(stories []uint32) []uint32 {
	if len(skipChapterStoryIDs) == 0 {
		return stories
	}
	seen := make(map[uint32]bool, len(stories)+len(skipChapterStoryIDs))
	merged := make([]uint32, 0, len(stories)+len(skipChapterStoryIDs))
	for _, id := range stories {
		if !seen[id] {
			seen[id] = true
			merged = append(merged, id)
		}
	}
	for _, id := range skipChapterStoryIDs {
		if !seen[id] {
			seen[id] = true
			merged = append(merged, id)
		}
	}
	return merged
}

// The layer comes in through the engine's extension points.
func init() {
	storiesSeenExt = withSkippedChapterStories
}
