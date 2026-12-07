package game

// motor: the Spring Festival fireworks (activity type 92, FIREWORK):
// 4672 (Lunar New Year 2023) and 5186 (2024), made with the event's Festive
// Shooting Stars and counted by the fireworks' PT page.
//
// What the client fixes [cliente: view/activity/backhills/springfestival2023/
// fireworkpanellayer.lua, fireworkpanel2024layer.lua;
// controller/command/activity/activityoperationcommand.lua (FIREWORK, both
// switches); model/vo/activity.lua (readyToAchieve); model/vo/drop.lua
// (virtual_type 25); gametip activity_yanhua_tip4/5/6]:
//   - config_data is [fireworks a day, [resource, cost], the fireworks (items
//     of virtual_type 25)]; data1 is how many can still be made ("You can't
//     make any more fireworks today" at 0), data1_list the ones made;
//   - CS_11202 cmd 1 makes one, arg1 the firework: the client takes one from
//     data1, adds it to data1_list, takes the cost from the resource and adds
//     one to the data1 of the firework's link_id activity when it runs (the
//     fireworks' PT page, type 74: FireworksPtPage counts the fireworks made
//     as its points); the stories of config_client.story play at 0, 7 and 14
//     made.
//
// How many can be made: "a day" accumulates here (day n allows n times the
// daily amount in all), so a day missed isn't lost; the client only shows
// data1 [sin fuente para el acumulado: la alternativa, perder los del día,
// dejaría fuegos sin hacer para siempre].

import (
	"context"
	"encoding/json"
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
	activityTypeFirework = 92 // ACTIVITY_TYPE_FIREWORK
	vitemTypeFirework    = 25
)

// fireworkItems are the virtual_type 25 items, by their link_id activity.
var fireworkItems = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	items := map[uint32]uint32{}
	if err != nil {
		return items
	}
	for id, row := range rows {
		if row.VirtualType == vitemTypeFirework && row.LinkID != 0 {
			items[id] = row.LinkID
		}
	}
	return items
})

// fireworkActivityOf is the open fireworks activity that has the firework.
func fireworkActivityOf(firework uint32, now time.Time) (activityConfig, bool) {
	for _, config := range openActivities(now) {
		if config.Type == activityTypeFirework && slices.Contains(fireworkRulesOf(config).fireworks, firework) {
			return config, true
		}
	}
	return activityConfig{}, false
}

// addFirework is a firework dropped: made at no cost, as the client's Drop
// does (virtual_type 25); kept as a virtual item with no open activity or
// when it was made already.
func (tx *Tx) addFirework(firework, count uint32, now time.Time) error {
	config, open := fireworkActivityOf(firework, now)
	if !open {
		return tx.AddVirtualItem(firework, count)
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	if slices.Contains(state.Data1List, firework) {
		return nil
	}
	state.Data1List = append(state.Data1List, firework)
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return err
	}
	return tx.countFirework(firework, now)
}

var (
	errFireworkUnknown = refusal{"not a firework of the activity, or made already", resultFailed}
	errFireworkToday   = refusal{"no more fireworks today", resultFailed}
)

// fireworkRules is config_data: [a day, [resource, cost], fireworks].
type fireworkRules struct {
	perDay, resource, cost uint32
	fireworks              []uint32
}

func fireworkRulesOf(config activityConfig) fireworkRules {
	var data []json.RawMessage
	var rules fireworkRules
	var price []uint32
	if json.Unmarshal(config.ConfigData, &data) != nil || len(data) < 3 {
		return rules
	}
	_ = json.Unmarshal(data[0], &rules.perDay)
	if json.Unmarshal(data[1], &price) == nil && len(price) >= 2 {
		rules.resource, rules.cost = price[0], price[1]
	}
	_ = json.Unmarshal(data[2], &rules.fireworks)
	return rules
}

// fireworksLeft is data1: what day n allows in all, minus the ones made.
func fireworksLeft(config activityConfig, made int, now time.Time) uint32 {
	rules := fireworkRulesOf(config)
	allowed := min(len(rules.fireworks), activityDayIndex(config, now)*int(rules.perDay))
	return uint32(max(allowed-made, 0))
}

// fireworkInfo is the fireworks as the client reads them.
func fireworkInfo(config activityConfig, info *protobuf.ACTIVITYINFO, now time.Time) {
	info.Data1 = proto.Uint32(fireworksLeft(config, len(info.GetData1List()), now))
}

// fireworkOperation is CS_11202 cmd 1: a firework made.
func (game *Game) fireworkOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	now := time.Now()
	err := game.tx(ctx, client, func(tx *Tx) error {
		if req.GetCmd() != 1 {
			return errActivityUnhandled
		}
		rules := fireworkRulesOf(config)
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		firework := req.GetArg1()
		if !slices.Contains(rules.fireworks, firework) || slices.Contains(state.Data1List, firework) {
			return errFireworkUnknown
		}
		if fireworksLeft(config, len(state.Data1List), now) == 0 {
			return errFireworkToday
		}
		if err := tx.SpendShopResource(rules.resource, rules.cost); err != nil {
			return err
		}
		state.Data1List = append(state.Data1List, firework)
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		return tx.countFirework(firework, now)
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: result(nil)})
}

// countFirework adds a firework made to its link_id activity's data1 while
// that one runs (the fireworks' PT page).
func (tx *Tx) countFirework(firework uint32, now time.Time) error {
	linked, open := openActivity(fireworkItems()[firework], now)
	if !open {
		return nil
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, linked)
	if err != nil {
		return err
	}
	state.Data1++
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}
