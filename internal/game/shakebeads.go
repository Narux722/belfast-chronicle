package game

// motor: the lottery wheel of colored balls (ACTIVITY_TYPE_SHAKE_BEADS, 78):
// Luck of the Draw, 4120.
//
// What the client fixes [client: view/activity/subpages/jiujiuyoyopage.lua;
// controller/command/activity/activityoperationcommand.lua (SHAKE_BEADS);
// model/vo/drop.lua, virtual_type 16; gametip tips_shakebeads]:
//   - config_id is the voucher, a virtual item of virtual_type 16: one dropped
//     adds to data1, the draws left;
//   - config_data[1] are the balls, [number, how many, the server's drop], and
//     config_client.award what each number gives;
//   - data1_key_value_list 1 has how many of each number came out;
//   - CS_11202 cmd 1 draws one: number[1] is the ball, award_list its prize,
//     and the client takes one from data1 and adds the ball to its list;
//   - cmd 2 is the prize for emptying the wheel, which only the Japanese and
//     Taiwanese clients ask for ("JP only: 4th Anniversary Chat Frame", in the
//     English notes of 2021-09-16): refused here.
//
// Inferred: every ball left in the wheel is as likely as any other. The client
// says how many of each there are and that they run out, and the official
// server draws.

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
	activityTypeShakeBeads = 78 // ACTIVITY_TYPE_SHAKE_BEADS
	vitemTypeBeadTicket    = 16 // item_virtual_data_statistics.virtual_type

	beadsDrawnList = 1 // data1_key_value_list 1: number -> how many came out
	beadsDraw      = 1
)

var errBeads = refusal{"no voucher or no ball left", resultFailed}

// beadTickets are the virtual_type 16 items.
var beadTickets = sync.OnceValue(func() map[uint32]bool {
	rows, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
	}]("item_virtual_data_statistics")
	items := map[uint32]bool{}
	if err != nil {
		return items
	}
	for id, row := range rows {
		if row.VirtualType == vitemTypeBeadTicket {
			items[id] = true
		}
	}
	return items
})

// bead is a color of the wheel: its number and how many there are.
type bead struct{ number, count uint32 }

// beadsOf are the balls of a wheel (config_data[0]).
func beadsOf(config activityConfig) []bead {
	var data []json.RawMessage
	var rows [][]uint32
	if json.Unmarshal(config.ConfigData, &data) != nil || len(data) == 0 || json.Unmarshal(data[0], &rows) != nil {
		return nil
	}
	var beads []bead
	for _, row := range rows {
		if len(row) >= 2 {
			beads = append(beads, bead{row[0], row[1]})
		}
	}
	return beads
}

// beadPrizes is config_client.award, a prize per number (from 1).
func beadPrizes(id uint32) [][]uint32 {
	rows, err := gamedata.Table[struct {
		Type         uint32          `json:"type"`
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	var client struct {
		Award [][]uint32 `json:"award"`
	}
	if err != nil || json.Unmarshal(rows[id].ConfigClient, &client) != nil {
		return nil
	}
	return client.Award
}

// drawBead takes one of the balls left, roll choosing it among n; ok false for
// an empty wheel.
func drawBead(beads []bead, drawn map[uint32]uint32, roll func(n uint32) uint32) (number uint32, ok bool) {
	left := uint32(0)
	for _, b := range beads {
		left += b.count - min(b.count, drawn[b.number])
	}
	if left == 0 {
		return 0, false
	}
	at := roll(left)
	for _, b := range beads {
		here := b.count - min(b.count, drawn[b.number])
		if at < here {
			return b.number, true
		}
		at -= here
	}
	return 0, false
}

// addBeadTickets gives count draws to the open wheel of a voucher, or keeps
// them as a virtual item without one.
func (tx *Tx) addBeadTickets(item, count uint32, now time.Time) error {
	i := slices.IndexFunc(openActivities(now), func(config activityConfig) bool {
		return config.Type == activityTypeShakeBeads && config.ConfigID == item
	})
	if i < 0 {
		return tx.AddVirtualItem(item, count)
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, openActivities(now)[i])
	if err != nil {
		return err
	}
	state.Data1 += count
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// shakeBeadsOperation is the wheel's CS_11202.
func (game *Game) shakeBeadsOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		if req.GetCmd() != beadsDraw {
			return errActivityUnhandled
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		drawn, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, config.ID, beadsDrawnList)
		if err != nil {
			return err
		}
		number, ok := drawBead(beadsOf(config), drawn, rand.Uint32N)
		if state.Data1 == 0 || !ok {
			return errBeads
		}
		state.Data1--
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, beadsDrawnList, number, drawn[number]+1); err != nil {
			return err
		}
		reply.Number = []uint32{number}
		if prizes := beadPrizes(config.ID); int(number) <= len(prizes) {
			reply.AwardList = resolveMysteryDrops(configDrops(prizes[number-1 : number]))
		}
		return tx.grantDrops(reply.AwardList)
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}

// shakeBeadsInfo is the wheel as the client reads it: list 1 is there from the
// first day, which the page indexes unchecked.
func shakeBeadsInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Date1KeyValueList = []*protobuf.KEYVALUELIST_P11{{Key: proto.Uint32(beadsDrawnList), ValueList: lists[beadsDrawnList]}}
}
