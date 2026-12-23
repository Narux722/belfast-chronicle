package game

// motor: a PT page whose steps ask what to add (ACTIVITY_TYPE_PIZZA_PT, 66):
// Manjuu Creamery, 984. It is a page of points like the others (eventpages.go);
// four of its steps are the flavor, the shape, the toppings and the stick of
// the ice cream, and claiming one of them says which of three was picked.
//
// What the client fixes [client: view/activity/subpages/icecreamptpage.lua;
// controller/command/activity/activitynewptopcommand.lua, cmd 1]:
//   - config_data are the steps, from 1, where the page opens its menu
//     instead of claiming;
//   - the claim then carries arg2, the pick (1 to 3), and the client puts it at
//     the end of data2_list, in the order of the steps;
//   - with the four in data2_list the ice cream is done: what is drawn after
//     that is kept in the device.
//
// The picks are kept in commander_activity_key_values, ptPicksList: the order
// (from 1) and the pick. They are never sent as a key-value list.

import (
	"slices"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypePizzaPT = 66 // ACTIVITY_TYPE_PIZZA_PT

	ptPicksList   = 0xB0FF4A04
	ptPickOptions = 3
)

var errPtPick error = refusal{"the step asks for a pick and has none, or it isn't one of its options", resultFailed}

// isPTPage is whether an activity is a page of points: activity_event_pt's
// targets, claimed one by one.
func isPTPage(kind uint32) bool {
	return kind == activityTypePTBuff || kind == activityTypePTBuffMark2 || kind == activityTypePizzaPT
}

// takePTPick keeps the pick a claim of target index i carries.
func (tx *Tx) takePTPick(config activityConfig, i int, pick uint32) error {
	if config.Type != activityTypePizzaPT {
		return nil
	}
	step := slices.Index(gamedata.IDs(config.ConfigData), uint32(i)+1)
	if step < 0 {
		return nil
	}
	if pick < 1 || pick > ptPickOptions {
		return errPtPick
	}
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, config.ID, ptPicksList, uint32(step)+1, pick)
}

// ptPicksInfo is the page's data2_list.
func ptPicksInfo(config activityConfig, info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	if config.Type != activityTypePizzaPT {
		return
	}
	picks := slices.Clone(lists[ptPicksList])
	slices.SortFunc(picks, func(a, b *protobuf.KEYVALUE_P11) int { return int(a.GetKey()) - int(b.GetKey()) })
	info.Data2List = nil
	for _, pick := range picks {
		info.Data2List = append(info.Data2List, pick.GetValue())
	}
}
