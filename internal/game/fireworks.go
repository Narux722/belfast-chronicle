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
	"encoding/json"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

const (
	activityTypeFirework = 92 // ACTIVITY_TYPE_FIREWORK
	vitemTypeFirework    = 25
)

// fireworkActivityOf is the open fireworks activity that has the firework.
func fireworkActivityOf(firework uint32, now time.Time) (activityConfig, bool) {
	for _, config := range openActivities(now) {
		if config.Type == activityTypeFirework && slices.Contains(fireworkRulesOf(config).fireworks, firework) {
			return config, true
		}
	}
	return activityConfig{}, false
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

