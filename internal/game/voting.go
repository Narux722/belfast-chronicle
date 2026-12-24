package game

// Voting in the popularity election (activity type 19, VOTE), like
// 1094, Group A (activity_vote 41). votes.go builds the candidates;
// this file keeps the commander's votes.
//
// What the client fixes [client: controller/command/vote/votecommand.lua;
// model/proxy/voteproxy.lua; model/vo/vote/votegroup.lua; model/vo/drop.lua
// (virtual_type 2); view/vote/2023/voteawardwindowpage.lua; activity_vote]:
//   - data1 is the votes in hand, data2 the votes cast in the stage, data3
//     the stage's own ballots (ticket_id_period) received;
//   - a ballot (virtual_type 2) adds its count to every vote activity's data1
//     (and to data3 when it is the stage's ticket_id_period);
//   - CS_11202 cmd 1: arg1 the stage (config_id, is_in_game 1), arg2 the
//     candidate, arg3 the votes; sent while the stage votes (time_vote) and
//     with votes enough; on result 0 the client takes them off data1, adds
//     them to data2 and to the candidate, and shows award_list;
//   - the stage's rewards (voteawardwindowpage): period_reward's vote counts
//     as targets, reached by data2, each showing its period_reward_display
//     drop; nothing claims them, the vote that reaches a target gives it;
//   - the poll's rewards, "Total Votes" (idem, GenAccPtData): the targets of
//     the PT page the poll's entrance names (config_client[1]: 1086 in 2023,
//     1110 in 2025; activity_event_pt type 7), whose data1 is the votes cast
//     in every stage. Nothing claims them either.
// The other players' votes don't exist with one player: the ranking is the
// commander's own votes.

import (
	"context"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeVote = 19 // ACTIVITY_TYPE_VOTE
	vitemTypeBallot  = 2

	// the votes cast for each candidate, kept on the vote activity (not
	// sent as a key-value list)
	voteCastList = 0xB0FF0013
)

var (
	errVoteStage = refusal{"not the page's stage, or the stage doesn't vote now", resultFailed}
	errVoteShip  = refusal{"not a candidate of the stage", resultFailed}
)

// activity_vote row, what voting reads
type voteRound struct {
	IsInGame            uint32          `json:"is_in_game"`
	TimeVote            gamedata.Window `json:"time_vote"`
	TicketIDPeriod      uint32          `json:"ticket_id_period"`
	PeriodReward        [][]uint32      `json:"period_reward"`         // [votes, server drop id]
	PeriodRewardDisplay [][]uint32      `json:"period_reward_display"` // the drop each shows
}

var voteRounds = sync.OnceValue(func() map[uint32]voteRound {
	rows, err := gamedata.Table[voteRound]("activity_vote")
	if err != nil {
		return map[uint32]voteRound{}
	}
	return rows
})

// ballotItems are the virtual_type 2 items.
var ballotItems = sync.OnceValue(func() map[uint32]bool {
	rows, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
	}]("item_virtual_data_statistics")
	items := map[uint32]bool{}
	if err != nil {
		return items
	}
	for id, row := range rows {
		if row.VirtualType == vitemTypeBallot {
			items[id] = true
		}
	}
	return items
})

// addBallots adds ballots to the open vote activities, or keeps them as a
// virtual item as before when none is open.
func (tx *Tx) addBallots(item, count uint32, now time.Time) error {
	added := false
	for _, config := range openActivities(now) {
		if config.Type != activityTypeVote {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data1 += count
		if voteRounds()[config.ConfigID].TicketIDPeriod == item {
			state.Data3 += count
		}
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		added = true
	}
	if !added {
		return tx.AddVirtualItem(item, count)
	}
	return nil
}

// voteOperation is the vote page's CS_11202: cmd 1 votes.
func (game *Game) voteOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := error(errActivityUnhandled)
	if req.GetCmd() == 1 {
		err = game.tx(ctx, client, func(tx *Tx) error {
			drops, err := tx.castVotes(config, req.GetArg1(), req.GetArg2(), req.GetArg3(), time.Now())
			if err != nil {
				return err
			}
			reply.AwardList = drops
			return tx.grantDrops(drops)
		})
	}
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// castVotes gives count votes of the page to a candidate of its stage: the
// rewards whose target the votes cast reach.
func (tx *Tx) castVotes(config activityConfig, stage, candidate, count uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	round, ok := voteRounds()[stage]
	if stage != config.ConfigID || !ok || round.IsInGame != 1 || !round.TimeVote.Open(now) {
		return nil, errVoteStage
	}
	if !slices.Contains(voteRankings[stage], candidate) {
		return nil, errVoteShip
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return nil, err
	}
	if count == 0 || state.Data1 < count {
		return nil, ErrNotEnough
	}
	before := state.Data2
	state.Data1 -= count
	state.Data2 += count
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return nil, err
	}
	cast, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, config.ID, voteCastList)
	if err != nil {
		return nil, err
	}
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, voteCastList, candidate, cast[candidate]+count); err != nil {
		return nil, err
	}
	var drops []*protobuf.DROPINFO
	for i, reward := range round.PeriodReward {
		if len(reward) > 0 && before < reward[0] && state.Data2 >= reward[0] && i < len(round.PeriodRewardDisplay) && len(round.PeriodRewardDisplay[i]) >= 3 {
			shown := round.PeriodRewardDisplay[i]
			drops = append(drops, dropInfo(shown[0], shown[1], shown[2]))
		}
	}
	total, err := tx.countPollVotes(config, count, now)
	if err != nil {
		return nil, err
	}
	return resolveMysteryDrops(append(drops, total...)), nil // motor: mysterydrops.go
}

// ptCountVotes is the activity_event_pt type of the pages that count the votes cast.
const ptCountVotes = 7

// countPollVotes adds count votes just cast in a stage to the open page that counts the
// ones of the whole poll, and gives the rewards they reach. The page starts with the
// ones cast before it counted.
func (tx *Tx) countPollVotes(stage activityConfig, count uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	tables := eventPages()
	if tables == nil {
		return nil, nil
	}
	var drops []*protobuf.DROPINFO
	for _, page := range openActivities(now) {
		row, ok := tables.pts[page.ConfigID]
		if !isPTPage(page.Type) || !ok || row.Type != ptCountVotes {
			continue
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, page)
		if err != nil {
			return nil, err
		}
		if state.Data1 > 0 {
			state.Data1 += count
		} else if state.Data1, err = tx.pollVotes(page); err != nil {
			return nil, err
		}
		for i, target := range row.Target {
			if target > state.Data1 || slices.Contains(state.Data1List, target) {
				continue
			}
			state.Data1List = append(state.Data1List, target)
			if i < len(row.DropClient) && len(row.DropClient[i]) >= 3 {
				drop := row.DropClient[i]
				drops = mergeDrop(drops, drop[0], drop[1], drop[2])
			}
		}
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return nil, err
		}
		if err := tx.tellActivity(page, state, now); err != nil {
			return nil, err
		}
	}
	return drops, nil
}

// pollVotes are the votes cast in the stages that vote while the page is open.
func (tx *Tx) pollVotes(page activityConfig) (uint32, error) {
	total := uint32(0)
	for _, config := range activityConfigs {
		if config.Type != activityTypeVote || config.Time.Start.Before(page.Time.Start) || !page.Time.End.IsZero() && config.Time.Start.After(page.Time.End) {
			continue
		}
		cast, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, config.ID, voteCastList)
		if err != nil {
			return 0, err
		}
		for _, votes := range cast {
			total += votes
		}
	}
	return total, nil
}

// voteRanking is a stage's ranking with the commander's votes (value1 the
// total, value2 the in-game votes, both theirs), best first, ties in the
// candidates' order.
func voteRanking(ctx context.Context, q *db.Queries, commanderID, stage uint32) ([]*protobuf.MULKEYVALUE_P17, error) {
	cast := map[uint32]uint32{}
	for _, config := range activityConfigs {
		if config.Type != activityTypeVote || config.ConfigID != stage {
			continue
		}
		votes, err := q.ActivityKeyList(ctx, commanderID, config.ID, voteCastList)
		if err != nil {
			return nil, err
		}
		for candidate, n := range votes {
			cast[candidate] += n
		}
	}
	candidates := slices.Clone(voteRankings[stage])
	slices.SortStableFunc(candidates, func(a, b uint32) int { return int(cast[b]) - int(cast[a]) })
	list := make([]*protobuf.MULKEYVALUE_P17, 0, len(candidates))
	for _, key := range candidates {
		list = append(list, &protobuf.MULKEYVALUE_P17{
			Key:    proto.Uint32(key),
			Value1: proto.Uint32(cast[key]),
			Value2: proto.Uint32(cast[key]),
			Value3: proto.Uint32(0),
		})
	}
	return list, nil
}
