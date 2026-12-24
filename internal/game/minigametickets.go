package game

// motor: the tickets of the hubs without daily ones (mini_game_hub.reborn_times 0) that
// no item gives (miniGameKeyItems): the event they are of does.
//
//   - 3, Round Up The Resistance (hololive, Looking Glass of Fact and Fiction): the
//     stage N of its eight opens with the map TN of the event with three stars and the
//     stages before it, the seventh with the sixth and the last with the other seven
//     [client: HoloLiveLinkLinkSelectScene:updateEntranceList opens the next one with a
//     ticket left; activity_event_linkgame.unlock_txt, "Clear T1 with 3 stars" to "Clear
//     S1 - S7"; gametip hololive_lianliankan].
//   - 7, Decryption (Northern Overture): a ticket for every 200 points of the event ever
//     got ("For every 200 Intel Pts you earn, you will gain 1 Decryption attempt", gametip
//     decodegame_gametip; spending them takes none back, JP wiki, 情報解読).
//
// Both screens ask for the hubs when they open.

import (
	"context"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

const (
	hubHololiveLink = 3
	hubDecryption   = 7

	decryptionPT        = 143 // player_resource maoxi_pt
	decryptionPTPerTurn = 200
)

// hololiveLinkMaps are T1 to T6 of Looking Glass of Fact and Fiction; the stages that
// open by themselves after them, two.
var hololiveLinkMaps = []uint32{1290002, 1290004, 1290006, 1290007, 1290009, 1290011}

const hololiveLinkStages = 8

// eventTickets are the tickets the event of a hub gave till now, and the most it gives.
func eventTickets(ctx context.Context, queries *db.Queries, commanderID uint32, hub miniGameHubConfig, now time.Time) (given, top uint32, err error) {
	switch hub.ID {
	case hubHololiveLink:
		for _, stage := range hololiveLinkMaps {
			progress, err := chapterProgress(ctx, queries, commanderID, stage)
			if err != nil {
				return 0, 0, err
			}
			if !threeStars(stage, progress) {
				return given, hololiveLinkStages, nil
			}
			given++
		}
		return hololiveLinkStages, hololiveLinkStages, nil
	case hubDecryption:
		tables := eventPages()
		if tables == nil {
			return 0, hub.RewardNeed, nil
		}
		for _, page := range openActivities(now) {
			row, ok := tables.pts[page.ConfigID]
			if !isPTPage(page.Type) || !ok || row.Pt != decryptionPT {
				continue
			}
			state, err := activityState(ctx, queries, commanderID, page)
			if err != nil {
				return 0, 0, err
			}
			total, err := ptTotal(ctx, queries, commanderID, state, row)
			if err != nil {
				return 0, 0, err
			}
			given = max(given, total/decryptionPTPerTurn)
		}
	}
	return given, hub.RewardNeed, nil
}
