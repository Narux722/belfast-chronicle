package game

// "Help me, Miss Lala!" (activity type 1001, PUZZLE_CONNECT):
// r08's 5691, seven requests, one a day.
//
// What the client fixes [client: view/activity/puzzleconnectmediator.lua
// (GetPuzzleActivityState, GetRedTip), puzzleconnect/puzzleconnectmenu.lua
// (setActivity); controller/command/activity/activityoperationcommand.lua
// (PUZZLE_CONNECT); activity_tolove_jigsaw]:
//   - CS_11202 cmd n (1 hand in, 2 assemble, 3 connect), arg1 a request of
//     config_data; the client then adds it to data1_list, data2_list or
//     data3_list, and on cmd 1 takes need (200 Energy Fragments, resource
//     441) off its own count; cmd 3's award_list is shown;
//   - a request's step follows the lists: not handed in, then not
//     assembled, then not connected, then done;
//   - request n opens on the activity's day n (getDayIndex: TimeMgr.DiffDay
//     from its start, + 1) and once request n - 1 is done;
//   - connecting gives the request's reward (the gear show_award shows).
// The Energy Fragments come from the event's maps (expedition_activity_template)
// and, while it runs, "any campaign stage of chapter 3 and beyond"
// (desc_step; the JP wiki: normal mode only); how many a campaign stage gives
// has no source (puzzleConnectStageFragments).

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypePuzzleConnect = 1001 // ACTIVITY_TYPE_PUZZLE_CONNECT

	// data2_list and data3_list, kept as key-value lists (not sent as such)
	puzzleConnectAssembled = 0xB0FF1002
	puzzleConnectConnected = 0xB0FF1003
)

var (
	errPuzzleConnectNotOfPage = refusal{"not a request of the page", resultFailed}
	errPuzzleConnectLocked    = refusal{"request not open yet: its day or the one before not done", resultFailed}
	errPuzzleConnectStep      = refusal{"not this request's next step", resultFailed}
)

// activity_tolove_jigsaw row
type puzzleConnectRequest struct {
	Need   []uint32 `json:"need"`   // [1, resource, count]
	Reward []uint32 `json:"reward"` // [type, id, count]
}

var puzzleConnectRequests = sync.OnceValue(func() map[uint32]puzzleConnectRequest {
	rows, err := gamedata.Table[puzzleConnectRequest]("activity_tolove_jigsaw")
	if err != nil {
		return map[uint32]puzzleConnectRequest{}
	}
	return rows
})

// puzzleConnectState is a commander's page: data1_list from the row, the
// other two lists from the key-value lists.
type puzzleConnectState struct {
	db.CommanderActivity
	assembled, connected []uint32
}

func puzzleConnectStateOf(row db.CommanderActivity, lists map[uint32][]*protobuf.KEYVALUE_P11) puzzleConnectState {
	s := puzzleConnectState{CommanderActivity: row}
	s.assembled = keyValueKeys(lists[puzzleConnectAssembled])
	s.connected = keyValueKeys(lists[puzzleConnectConnected])
	return s
}

// puzzleConnectInfo is the page as the client reads it (SC_11200).
func puzzleConnectInfo(state db.CommanderActivity, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	s := puzzleConnectStateOf(state, lists)
	info.Data2List = s.assembled
	info.Data3List = s.connected
}

// activityDayIndex is Activity:getDayIndex: the server days since the
// activity's start, counting its first as 1.
func activityDayIndex(config activityConfig, now time.Time) int {
	if config.Time.Start.IsZero() {
		return 0
	}
	return int(periodStart(now, day).Sub(periodStart(config.Time.Start, day))/day) + 1
}

// puzzleConnectOperation is the page's CS_11202.
func (game *Game) puzzleConnectOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		drops, err := tx.puzzleConnectStep(config, req.GetCmd(), req.GetArg1(), time.Now())
		if err != nil {
			return err
		}
		tx.questStateChanged() // the requests connected, 9005 (questmore.go)
		reply.AwardList = drops
		return tx.grantDrops(drops)
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// puzzleConnectStep does a request's step cmd: the drops it gives.
func (tx *Tx) puzzleConnectStep(config activityConfig, cmd, id uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	if cmd < 1 || cmd > 3 {
		return nil, errActivityUnhandled
	}
	requests := gamedata.IDs(config.ConfigData)
	at := slices.Index(requests, id)
	request, ok := puzzleConnectRequests()[id]
	if at < 0 || !ok {
		return nil, errPuzzleConnectNotOfPage
	}
	row, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, err
	}
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return nil, err
	}
	s := puzzleConnectStateOf(row, lists[config.ID])
	if at+1 > activityDayIndex(config, now) || (at > 0 && !slices.Contains(s.connected, requests[at-1])) {
		return nil, errPuzzleConnectLocked
	}
	handedIn := slices.Contains(s.Data1List, id)
	assembled := slices.Contains(s.assembled, id)
	connected := slices.Contains(s.connected, id)
	switch {
	case cmd == 1 && !handedIn:
		if len(request.Need) >= 3 {
			if err := tx.SpendResource(request.Need[1], request.Need[2]); err != nil {
				return nil, err
			}
		}
		s.Data1List = append(slices.Clone(s.Data1List), id)
		s.CommanderID, s.ActivityID = tx.commanderID, config.ID
		return nil, tx.SaveActivity(tx.ctx, db.SaveActivityParams(s.CommanderActivity))
	case cmd == 2 && handedIn && !assembled:
		return nil, tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, puzzleConnectAssembled, id, 1)
	case cmd == 3 && assembled && !connected:
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, puzzleConnectConnected, id, 1); err != nil {
			return nil, err
		}
		if len(request.Reward) < 3 {
			return nil, nil
		}
		return []*protobuf.DROPINFO{dropInfo(request.Reward[0], request.Reward[1], request.Reward[2])}, nil
	}
	return nil, errPuzzleConnectStep
}

// puzzleConnectStageFragments are the fragments of a campaign boss while a page
// runs, from chapter puzzleConnectFromChapter on.
//
// Inferred: 40, the least the event's own maps give: a request (200) is five
// stages.
const (
	puzzleConnectStageFragments = 40
	puzzleConnectFromChapter    = 3
)

// puzzleConnectPageFragments are, for a boss beaten on a campaign stage, the
// fragments each running page gives (the resource its requests ask for), by
// the page's activity.
func puzzleConnectPageFragments(template *chapterTemplate, now time.Time) map[uint32][]*protobuf.DROPINFO {
	if template == nil || template.mapID < puzzleConnectFromChapter || chapterQuotaRules()[template.id].mapType != mapTypeScenario {
		return nil
	}
	pages := map[uint32][]*protobuf.DROPINFO{}
	var resources []uint32
	for _, page := range openActivities(now) {
		if page.Type != activityTypePuzzleConnect {
			continue
		}
		for _, id := range gamedata.IDs(page.ConfigData) {
			if need := puzzleConnectRequests()[id].Need; len(need) >= 3 && !slices.Contains(resources, need[1]) {
				resources = append(resources, need[1])
				pages[page.ID] = append(pages[page.ID], dropInfo(dropTypeResource, need[1], puzzleConnectStageFragments))
			}
		}
	}
	return pages
}

// campaignFragments are the fragments a boss beaten on a campaign stage gives.
func campaignFragments(template *chapterTemplate, boss bool, now time.Time) []*protobuf.DROPINFO {
	if !boss {
		return nil
	}
	pages := puzzleConnectPageFragments(template, now)
	var drops []*protobuf.DROPINFO
	for _, activity := range slices.Sorted(maps.Keys(pages)) {
		drops = append(drops, pages[activity]...)
	}
	return drops
}
