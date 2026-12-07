package game

// motor: the beach's red envelopes (activity type 90, RED_PACKET_LOTTER):
// 4616, the board of ten envelopes of the New Year resort of 2022-12.
//
// What the client fixes [cliente: view/activity/backhills/newyearfestival/
// beachpacketlayer.lua; controller/command/activity/activityoperationcommand.lua
// (RED_PACKET_LOTTER)]:
//   - one envelope a day, ten in all: the page allows min(10, days since
//     data2 + 1) - data1 picks, data2 being when the count starts and data1
//     the envelopes opened; data2_list are the places opened and data1_list
//     the prizes won;
//   - CS_11202 cmd 1 opens a place, arg1 the place (1 to 10): the client adds
//     one to data1, the place to data2_list and number[1], the prize, to
//     data1_list, and shows award_list;
//   - config_client lists the ten prizes {id, {type, item}, count, rank} the
//     page shows; config_data groups them {{{id, pool}...}, weight}: each id
//     is won once.
//
// The draw: a group by its weight among the groups with prizes left, then
// one of its prizes left (the pools of config_data are server tables belfast
// doesn't have; what each id gives is config_client's own).

import (
	"context"
	"encoding/json"
	"math/rand/v2"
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
	activityTypePacketLottery = 90         // ACTIVITY_TYPE_RED_PACKET_LOTTER
	packetLotteryPlaces       = 10         // math.min(10, ...) in the page
	packetLotteryOpened       = 0xB0FF5A02 // the places opened (data2_list; a key-value list, the row has no such column)
)

// activityClientConfigs are the activities' config_client as they are.
var activityClientConfigs = sync.OnceValue(func() map[uint32]json.RawMessage {
	rows, err := gamedata.Table[struct {
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	out := map[uint32]json.RawMessage{}
	if err != nil {
		return out
	}
	for id, row := range rows {
		out[id] = row.ConfigClient
	}
	return out
})

var (
	errPacketPlace = refusal{"not a place of the board, or opened already", resultFailed}
	errPacketToday = refusal{"no envelope left to open today", resultFailed}
)

// packetPrizes are config_client's prizes by id, and config_data's groups.
type packetPrizes struct {
	drops  map[uint32][]uint32 // id -> {type, item, count}
	groups []packetGroup
}

type packetGroup struct {
	ids    []uint32
	weight int
}

func packetPrizesOf(config activityConfig, client json.RawMessage) packetPrizes {
	prizes := packetPrizes{drops: map[uint32][]uint32{}}
	var shown [][]json.RawMessage
	if json.Unmarshal(client, &shown) == nil {
		for _, entry := range shown {
			var id, count uint32
			var item []uint32
			if len(entry) < 3 || json.Unmarshal(entry[0], &id) != nil || json.Unmarshal(entry[1], &item) != nil || json.Unmarshal(entry[2], &count) != nil || len(item) < 2 {
				continue
			}
			prizes.drops[id] = []uint32{item[0], item[1], count}
		}
	}
	var groups [][]json.RawMessage
	if json.Unmarshal(config.ConfigData, &groups) == nil {
		for _, raw := range groups {
			var pairs [][]uint32
			var weight int
			if len(raw) < 2 || json.Unmarshal(raw[0], &pairs) != nil || json.Unmarshal(raw[1], &weight) != nil {
				continue
			}
			group := packetGroup{weight: weight}
			for _, pair := range pairs {
				if len(pair) > 0 {
					group.ids = append(group.ids, pair[0])
				}
			}
			prizes.groups = append(prizes.groups, group)
		}
	}
	return prizes
}

// draw is a prize not won yet: a group by weight, then one of its prizes.
func (prizes packetPrizes) draw(won db.IDList) uint32 {
	var groups []packetGroup
	total := 0
	for _, group := range prizes.groups {
		left := packetGroup{weight: group.weight}
		for _, id := range group.ids {
			if _, known := prizes.drops[id]; known && !slices.Contains(won, id) {
				left.ids = append(left.ids, id)
			}
		}
		if len(left.ids) > 0 && left.weight > 0 {
			groups = append(groups, left)
			total += left.weight
		}
	}
	if total == 0 {
		return 0
	}
	roll := rand.IntN(total)
	for _, group := range groups {
		if roll < group.weight {
			return group.ids[rand.IntN(len(group.ids))]
		}
		roll -= group.weight
	}
	return 0
}

// packetLotteryInfo is the board as the client reads it: the days count from
// the activity's start.
func packetLotteryInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	if info.GetData2() == 0 && !config.Time.Start.IsZero() {
		info.Data2 = proto.Uint32(uint32(config.Time.Start.Unix()))
	}
	info.Data2List = keyValueKeys(lists[packetLotteryOpened])
}

// packetLotteryOperation is CS_11202 cmd 1: a place opened.
func (game *Game) packetLotteryOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		if req.GetCmd() != 1 {
			return errActivityUnhandled
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
		if err != nil {
			return err
		}
		opened := keyValueKeys(lists[config.ID][packetLotteryOpened])
		place := req.GetArg1()
		if place < 1 || place > packetLotteryPlaces || slices.Contains(opened, place) {
			return errPacketPlace
		}
		if min(packetLotteryPlaces, activityDayIndex(config, now)) <= int(state.Data1) {
			return errPacketToday
		}
		prizes := packetPrizesOf(config, activityClientConfigs()[config.ID])
		prize := prizes.draw(state.Data1List)
		if prize == 0 {
			return errPacketPlace
		}
		drops := configDrops([][]uint32{prizes.drops[prize]})
		if err := tx.grantDrops(drops); err != nil {
			return err
		}
		state.Data1++
		state.Data1List = append(state.Data1List, prize)
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, packetLotteryOpened, place, 1); err != nil {
			return err
		}
		reply.Number, reply.AwardList = []uint32{prize}, drops
		return nil
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
