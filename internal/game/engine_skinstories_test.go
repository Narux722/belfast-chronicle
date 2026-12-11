package game

// The skin story pages (type 117).

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOracle_SkinStory_Pages: each page's stories (config_client.story by
// StoryName2StoryId) are the ones its "Read the whole story" mission asks
// for in the client itself (task_data_template target_id: 24577 for 50202,
// 29017 for 51605).
func TestOracle_SkinStory_Pages(t *testing.T) {
	for _, tc := range []struct {
		page    uint32
		mission string
	}{{50202, "24577"}, {51605, "29017"}} {
		task, ok := tableClient(t, "task_data_template")[tc.mission].(map[string]any)
		if !ok {
			t.Fatalf("mission %s without a row in the client", tc.mission)
		}
		var wait []uint32
		switch list := task["target_id"].(type) {
		case []any:
			for _, v := range list {
				wait = append(wait, uint32(v.(float64)))
			}
		case map[string]any: // a Lua list saved as an object
			for _, v := range list {
				wait = append(wait, uint32(v.(float64)))
			}
		}
		slices.Sort(wait)
		got := slices.Sorted(slices.Values(skinStoryPages()[tc.page]))
		if !slices.Equal(got, wait) {
			t.Errorf("page %d: stories %v, mission %s asks for %v", tc.page, got, tc.mission, wait)
		}
	}
}

// TestEngine_SkinStory_Keys: 50202's key, which its missions pay as item
// [2, 65720, 1], adds to data1 (placeholderDrop, virtual_type 101); opening
// a story of the page takes one; without keys, with a foreign story or an
// already seen one, it is refused without taking any.
func TestEngine_SkinStory_Keys(t *testing.T) {
	if kind, id := placeholderDrop(dropTypeItem, 65720); kind != dropTypeVItem || id != 65720 {
		t.Fatalf("[2, 65720] = [%d, %d], it is virtual item 65720 (virtual_type 101 of 50202)", kind, id)
	}
	const page = 50202
	old, existed := activityConfigs[page]
	defer func() {
		if existed {
			activityConfigs[page] = old
		} else {
			delete(activityConfigs, page)
		}
	}()
	activityConfigs[page] = activityConfig{ID: page, Type: activityTypeSkinStory, ConfigID: 65720, Time: gamedata.Window{Always: true}}
	config := activityConfigs[page]
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	keys := func() uint32 {
		state, err := activityState(t.Context(), game.DB.Queries, c.ID, config)
		if err != nil {
			t.Fatal(err)
		}
		return state.Data1
	}
	open := func(story uint32) error {
		var err error
		inTx(t, game, c.ID, func(tx *Tx) error {
			err = tx.openSkinStory(config, story)
			if refused(err) {
				return nil
			}
			return err
		})
		return err
	}
	// mission 24561 pays [2, 65720, 1]
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeItem, 65720, 1}}))
	})
	if got := keys(); got != 1 {
		t.Fatalf("data1 after the mission = %d, expected 1", got)
	}
	if err := open(9999); err != errSkinStoryNotOfPage || keys() != 1 {
		t.Errorf("another's story: %v, keys %d", err, keys())
	}
	if err := game.DB.AddStory(t.Context(), db.AddStoryParams{CommanderID: c.ID, StoryID: 7191}); err != nil {
		t.Fatal(err)
	}
	if err := open(7191); err != errSkinStorySeen || keys() != 1 {
		t.Errorf("story already seen: %v, keys %d", err, keys())
	}
	if err := open(7195); err != nil || keys() != 0 {
		t.Errorf("opening 7195: %v, keys %d (expected 0)", err, keys())
	}
	if err := open(7196); err != errSkinStoryNoKey || keys() != 0 {
		t.Errorf("without keys: %v, keys %d", err, keys())
	}
	// through the dispatcher: SC_11203 result 0
	inTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(65720), Number: proto.Uint32(1)}})
	})
	client := fakeClient(c.ID)
	if err := game.handleActivityOperation(client, &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1), Arg1: proto.Uint32(7196)}); err != nil {
		t.Fatal(err)
	}
	if reply := firstOne[*protobuf.SC_11203](t, client, 11203); reply.GetResult() != 0 || keys() != 0 {
		t.Errorf("CS_11202 cmd 1 arg1 7196: result %d, llaves %d", reply.GetResult(), keys())
	}
}
