package game

// The missions whose award in the client's table isn't the one the official
// server gave: server/task_awards.json, each with its source. The game takes what
// the answer to the claim says (SC_20006 award_list), so it adds the right amount
// whatever its table has. Engine data, no switch.

import (
	"encoding/json"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const taskAwardsFile = "task_awards.json"

// officialTaskAwards are the file's awards, by mission.
var officialTaskAwards = sync.OnceValue(func() map[uint32][][]uint32 {
	raw, err := gamedata.ServerFile(taskAwardsFile)
	if err != nil || raw == nil {
		if err != nil {
			logger.WithFields("Task").Warn(taskAwardsFile + ": " + err.Error())
		}
		return nil
	}
	var file struct {
		Missions []struct {
			Awards map[uint32][][]uint32 `json:"awards"`
		} `json:"missions"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("Task").Warn(taskAwardsFile + ": " + err.Error())
		return nil
	}
	awards := map[uint32][][]uint32{}
	for _, missions := range file.Missions {
		for id, award := range missions.Awards {
			awards[id] = award
		}
	}
	return awards
})
