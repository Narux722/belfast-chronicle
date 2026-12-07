package game

// The zones' record files (12 folders of 6, World collection files). Each
// file starts from a spawner event, 110000 + (folder-1)*6 + (file-1), that no
// effect brings: the server puts it on the file's zone (the odd files) or on
// that zone's Safe Zone (the even ones). The spawner needs the previous file
// (condition collection), brings 101xxx, which goes away if the file is
// owned already and else brings the "Collection - File" event 100xxx, whose
// drop 102000GF is the file. Which zone has which file: server data
// world_record_files.json (wiki CN, checked against the client's
// achievements). They used to be never put, so no file could be found.

import (
	"encoding/json"
	"math/rand/v2"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const worldRecordFilesFile = "world_record_files.json"

// worldRecordSpawners are the record file spawners of each map.
var worldRecordSpawners = sync.OnceValue(func() map[uint32][]uint32 {
	raw, err := gamedata.ServerFile(worldRecordFilesFile)
	if err != nil || raw == nil {
		if err != nil {
			logger.WithFields("World").Warn(worldRecordFilesFile + ": " + err.Error())
		}
		return nil
	}
	var file struct {
		Spawners map[uint32][]uint32 `json:"spawners"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		logger.WithFields("World").Warn(worldRecordFilesFile + ": " + err.Error())
		return nil
	}
	return file.Spawners
})

// placeRecordSpawners puts on a newly made map its zone's record file
// spawners.
func placeRecordSpawners(m *worldMap, rng *rand.Rand) {
	template := worldTemplates[m.TemplateID]
	if template == nil {
		return
	}
	for _, id := range worldRecordSpawners()[m.RandomID] {
		if _, ok := worldEvents[id]; ok {
			spawnWorldEvent(m, template, id, nil, rng)
		}
	}
}
