package game

// The skin story pages (activity type 117, TownSkinStory):
// "Sails and Spooks II" (50202), the "Fantaisie Page" (51605) and the
// Halloween Pages (5623).
//
// What the client fixes [client: controller/command/activity/
// activityunlockstorycommand.lua; view/activity/corepage/sailingship3/
// sailingship3skinlayer.lua (and windfogcorridorskinpagelayer.lua,
// townskinpage.lua); model/vo/drop.lua AddItemCase virtual_type 101]:
//   - the keys are data1: the activity's key item (item_virtual_data_statistics
//     virtual_type 101, link_id the activity) adds to it while the activity
//     runs (islandDraw.tickets and addDrawTickets keep every virtual_type 101
//     item that way; the missions that pay one as an item, placeholderDrop);
//   - CS_11202 cmd 1, arg1 the story's id (NewStoryMgr:StoryName2StoryId of
//     a config_client.story name), opens a story: the page sends it only
//     with data1 > 0, and on result 0 takes a key (data1 - 1) and plays the
//     story, which marks it seen (CS_11017) — a story is open once seen
//     (NewStoryMgr:IsPlayed);
//   - the keys come from the page's missions (config_client.group_*, in
//     their task activity: 50203, 51606), counted as any mission.
// The server refuses a story not of the page, without keys or already seen,
// without taking a key.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const activityTypeSkinStory = 117 // ACTIVITY_TYPE_TownSkinStory

var (
	errSkinStoryNotOfPage = refusal{"story not of this page", resultFailed}
	errSkinStoryNoKey     = refusal{"no key left", resultFailed}
	errSkinStorySeen      = refusal{"story already open", resultFailed}
)

// skinStoryPages are the type 117 activities' stories: config_client.story
// names as their ids in the region's story index (loadMemories, the
// client's StoryName2StoryId).
var skinStoryPages = sync.OnceValue(func() map[uint32][]uint32 {
	pages := map[uint32][]uint32{}
	rows, err := gamedata.Table[struct {
		Type         uint32          `json:"type"`
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	if err != nil {
		return pages
	}
	memories, err := loadMemories()
	if err != nil {
		return pages
	}
	for id, row := range rows {
		if row.Type != activityTypeSkinStory {
			continue
		}
		var client struct {
			Story [][]string `json:"story"`
		}
		if err := json.Unmarshal(row.ConfigClient, &client); err != nil {
			logger.WithFields("Activity").Warn(fmt.Sprintf("the stories of %d: %v", id, err))
			continue
		}
		for _, names := range client.Story {
			if len(names) > 0 {
				if story, ok := memories.stories[names[0]]; ok {
					pages[id] = append(pages[id], story)
				}
			}
		}
	}
	return pages
})

// skinStoryOperation is ActivityUnlockStoryCommand's CS_11202.
func (game *Game) skinStoryOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	story := req.GetArg1()
	err := error(errActivityUnhandled)
	if req.GetCmd() == 1 {
		err = game.tx(ctx, client, func(tx *Tx) error {
			return tx.openSkinStory(config, story)
		})
	}
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: result(nil)})
}

// openSkinStory takes a key of the page for one of its stories not seen yet.
func (tx *Tx) openSkinStory(config activityConfig, story uint32) error {
	if !slices.Contains(skinStoryPages()[config.ID], story) {
		return errSkinStoryNotOfPage
	}
	seen, err := tx.ListStories(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	if slices.Contains(seen, story) {
		return errSkinStorySeen
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	if state.Data1 == 0 {
		return errSkinStoryNoKey
	}
	state.Data1--
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}
