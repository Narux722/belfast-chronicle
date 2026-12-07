//go:build !core

package game

// Submarines in the "Deployed ships ≤ N" star (local):
// the client checks a type 4 star against the
// init_ship_count the server sends (chapterleveldata.lua orignalShipCount,
// ChapterConst.AchieveType4 "Deployed ships≤ %d"), and which fleets the
// official server counts there is not known (no capture, the wiki doesn't
// say). This layer's choice: the submarine fleet sorties with the main fleets,
// so its ships always count, whether or not they join a battle (the count is
// taken when the sortie starts). The support fleet stays out: it doesn't go
// on the map, it only lends its strategies (getChapterSupportFleet,
// StgTypeBindSupportConsume). The engine counts the surface fleets only, as
// before. Read the first time a sortie starts.
//
// data/<region>/server/chapter_stars.json:
//
//	{"enabled": true, "deployed_ships_count_submarines": true}

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// deployedShipsCountSubmarines is chapter_stars.json's
// deployed_ships_count_submarines (off without the file, or with an error in
// it: logged).
var deployedShipsCountSubmarines = sync.OnceValue(func() bool {
	raw, err := gamedata.ServerFile("chapter_stars.json")
	if err != nil || raw == nil {
		return false
	}
	var file chapterStarsFile
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("ChapterStars").Warn(fmt.Sprintf("chapter_stars.json: %v (deployed ships: surface fleets only)", err))
		return false
	}
	on := file.Enabled && file.DeployedShipsCountSubmarines
	logger.WithFields("ChapterStars").Info(fmt.Sprintf("submarines count as deployed ships: %v", on))
	return on
})

// localDeployedSubmarines is how many ships of the sortie's submarine fleets
// init_ship_count adds (newChapter's hook), 0 when the option is off.
func localDeployedSubmarines(fleets sortieFleets) uint32 {
	if !deployedShipsCountSubmarines() {
		return 0
	}
	count := 0
	for _, fleet := range fleets.submarine {
		count += len(fleet.team.GetShipList())
	}
	return uint32(count)
}

// The layer comes in through the engine's extension points.
func init() {
	deployedSubmarinesExt = localDeployedSubmarines
}
