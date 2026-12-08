package game

import (
	"context"
	"maps"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The progress of the boss rush archives (War Archives, re_map_template
// activity_type SEA / SIA: an archive played through its activity, started
// as a permanent activity, permanent.go). The War Archives show each
// archive's progress, the chapter_progress of the furthest series passed
// (BossRushChapterRemasterHelper.GetProgress). While the archive runs the
// client works it out from the activity; for one that doesn't run it shows
// what SC_11210 progress says, and before starting another archive it sends
// the running one's (RecordActivityPermanentProgressCommand, CS_11216) and
// waits for SC_11217 to go on.
//
// The series passed stay with the server when an archive stops (starting it
// again only resets the activity's state), so the progress is worked out
// from them: what the client sends is checked against it, not kept.
// [client 9.3.397: view/helper/bossrushchapterremasterhelper.lua,
// controller/command/activity/recordactivitypermanentprogresscommand.lua,
// model/proxy/activitypermanentproxy.lua, view/level/levelremasterview.lua]

// archiveRush is a boss rush archive: its series (config_data) and the
// progress each one passed stands for (chapter_progress).
type archiveRush struct {
	series, progress []uint32
}

// archiveRushes are the boss rush archives by activity.
var archiveRushes = sync.OnceValues(func() (map[uint32]archiveRush, error) {
	rows, err := gamedata.Table[struct {
		ActivityID      uint32   `json:"activity_id"`
		ActivityType    uint32   `json:"activity_type"`
		ConfigData      []uint32 `json:"config_data"`
		ChapterProgress []uint32 `json:"chapter_progress"`
	}]("re_map_template")
	if err != nil {
		return nil, err
	}
	rushes := map[uint32]archiveRush{}
	for _, row := range rows {
		if row.ActivityID != 0 && (row.ActivityType == remasterTypeSEA || row.ActivityType == remasterTypeSIA) {
			rushes[row.ActivityID] = archiveRush{series: row.ConfigData, progress: row.ChapterProgress}
		}
	}
	return rushes, nil
})

// archiveRushProgress is the progress of the commander in a boss rush
// archive: the highest chapter_progress among its series passed.
func archiveRushProgress(ctx context.Context, queries *db.Queries, commanderID, activityID uint32, rush archiveRush) (uint32, error) {
	passed, err := bossRushPassed(ctx, queries, commanderID, activityID)
	if err != nil {
		return 0, err
	}
	progress := uint32(0)
	for i, series := range rush.series {
		if passed[series] && i < len(rush.progress) {
			progress = max(progress, rush.progress[i])
		}
	}
	return progress, nil
}

// archiveRushProgressList is SC_11210 progress: the archives the commander
// made progress in, by activity.
func archiveRushProgressList(ctx context.Context, queries *db.Queries, commanderID uint32) ([]*protobuf.KVDATA, error) {
	rushes, err := archiveRushes()
	if err != nil {
		return nil, err
	}
	var list []*protobuf.KVDATA
	for _, activityID := range slices.Sorted(maps.Keys(rushes)) {
		progress, err := archiveRushProgress(ctx, queries, commanderID, activityID, rushes[activityID])
		if err != nil {
			return nil, err
		}
		if progress > 0 {
			list = append(list, &protobuf.KVDATA{Key: proto.Uint32(activityID), Value: proto.Uint32(progress)})
		}
	}
	return list, nil
}

// handleArchiveProgress answers RecordActivityPermanentProgressCommand
// (CS_11216): the progress the client worked out for the boss rush archive
// it is leaving. Result 0 when the server's own count reaches it, and the
// client keeps it (ActivityPermanentProxy:UpdateActivityProgress); a
// progress the series passed don't give, or an activity that isn't a boss
// rush archive, is refused, which the client tips before going on.
func (game *Game) handleArchiveProgress(client *connection.Client, req *protobuf.CS_11216) error {
	ctx := context.Background()
	rushes, err := archiveRushes()
	if err != nil {
		return err
	}
	rush, ok := rushes[req.GetActId()]
	err = errRefused
	if ok {
		progress, countErr := archiveRushProgress(ctx, game.DB.Queries, client.CommanderID, req.GetActId(), rush)
		if countErr != nil {
			return countErr
		}
		if req.GetProgress() <= progress {
			err = nil
		}
	}
	return client.Send(&protobuf.SC_11217{Result: result(err)})
}
