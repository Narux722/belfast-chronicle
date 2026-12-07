//go:build !core

package game

// All stars on a win (local, single-player "easy" option): a won chapter
// gets its three stars whatever they ask, every counter set to what achieves
// its star; read the first time a chapter ends.
//
// data/<region>/server/chapter_stars.json:
//
//	{"enabled": true, "all_stars_on_win": true}

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// chapterStarsFile is server/chapter_stars.json: this option and the one of
// local_deployedships.go.
type chapterStarsFile struct {
	Enabled                      bool `json:"enabled"`
	AllStarsOnWin                bool `json:"all_stars_on_win"`
	DeployedShipsCountSubmarines bool `json:"deployed_ships_count_submarines"`
}

// allStarsOnWin is chapter_stars.json's all_stars_on_win (off without the
// file, or with an error in it: logged).
var allStarsOnWin = sync.OnceValue(func() bool {
	raw, err := gamedata.ServerFile("chapter_stars.json")
	if err != nil || raw == nil {
		return false
	}
	var file chapterStarsFile
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("ChapterStars").Warn(fmt.Sprintf("chapter_stars.json: %v (off)", err))
		return false
	}
	on := file.Enabled && file.AllStarsOnWin
	logger.WithFields("ChapterStars").Info(fmt.Sprintf("three stars on every won chapter: %v", on))
	return on
})

// localAllStars sets every star's counter of a won chapter to what achieves
// it (recordChapterStars' hook), false when the option is off.
func localAllStars(rules [3][2]uint32, counters [3]*uint32) bool {
	if !allStarsOnWin() {
		return false
	}
	for i, rule := range rules {
		if rule[0] != 0 {
			*counters[i] = max(*counters[i], starNeed(rule[0], rule[1]))
		}
	}
	return true
}

// The layer comes in through the engine's extension points.
func init() {
	allStarsExt = localAllStars
}
