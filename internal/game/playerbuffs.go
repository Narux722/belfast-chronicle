package game

// The player's own benefit buffs (Player.buff_list, SC_11015) and the
// backyard's EXP buffs.
//
// What the client fixes [cliente: model/proxy/playerproxy.lua on(11015);
// model/vo/commonbuff.lua isActivate; model/vo/activitybuff.lua isActivate;
// view/helper/buffhelper.lua GenBuffsForActivity, GetBenefitTypeBuffs,
// GetBackYardExpBuffs; view/backyard/ship/cards/backyardshipcard.lua
// GetBaseExp; controller/command/item/useitemcommand.lua and
// controller/command/backyard/addfoodcommand.lua (usage_food)]:
//   - SC_11015 replaces the player's buff list (id, timestamp). A CommonBuff
//     counts while the server's time is at most its timestamp, whatever its
//     benefit_condition; the backyard's right panel shows the dorm_exp ones
//     (CourtYardRightPanel, GetBackYardPlayerBuffs).
//   - A meal (usage_food) is usage_arg [food, buff, seconds]: on result 0
//     the client adds the food itself (AddFoodCommand) and nothing else, so
//     its buff is the server's to give, through SC_11015.
//   - The backyard EXP of a tick is multiplied by 1 + Σ benefit_effect/100
//     of the dorm_exp buffs active: the player's and the activities' (the
//     buffs an activity earned as drops, GetBuffList; BUFF 30: config_id or
//     config_data; the buildings 67: config_data's buildings, 97: those of
//     config_data[1] and config_id, every buff of each; the PT pages with
//     buffs 74/174: data3_list, the buffs in force). An ActivityBuff counts
//     while its activity runs, the PT pages' only in their buff_time, and
//     while its benefit_condition holds ("activity": that activity runs, and
//     on a building page a third value other than 0; "lv": the commander's
//     level; "chapter" and "dungeon": always; none: always; anything else,
//     never). The Atelier link's buffs (88) are none of them dorm_exp in
//     9.3.397 and are not read.
// A meal eaten again adds its time to what is left, up to the buff's
// max_time from now (24 h for the three meals) [base: 07 §3.3]. Before this
// the login sent an empty SC_11015 and no meal gave its buff: the Dorm's
// +5/10/20% never counted, neither on the server nor in the game.
//
// The activity buffs count for the ticks inside their activity's window, the
// player's up to their timestamp; the conditions are read at the
// settlement. Kept in commander_activity_key_values: the synthetic activity
// playerBuffStore, list playerBuffList, item the buff, value its timestamp
// (expired entries stay: they still count for ticks not settled yet).

import (
	"encoding/json"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const (
	// playerBuffStore is the synthetic activity holding the player's buffs
	// (eventdailies.go uses 990000002)
	playerBuffStore = 990000003
	playerBuffList  = 1
	// benefitDormExp is BuffUsageConst.DORM_EXP
	benefitDormExp = "dorm_exp"
)

// benefitBuff is a benefit_buff_template row as the backyard reads it.
type benefitBuff struct {
	kind      string // benefit_type
	effect    float64
	maxTime   int64
	condition json.RawMessage
}

var benefitBuffs = sync.OnceValue(func() map[uint32]benefitBuff {
	rows, err := gamedata.Table[struct {
		BenefitType      string          `json:"benefit_type"`
		BenefitEffect    json.RawMessage `json:"benefit_effect"`
		MaxTime          json.RawMessage `json:"max_time"`
		BenefitCondition json.RawMessage `json:"benefit_condition"`
	}]("benefit_buff_template")
	buffs := map[uint32]benefitBuff{}
	if err != nil {
		logger.WithFields("Buffs").Warn("benefit_buff_template: " + err.Error())
		return buffs
	}
	for id, row := range rows {
		buffs[id] = benefitBuff{kind: row.BenefitType, effect: luaNumber(row.BenefitEffect), maxTime: int64(luaNumber(row.MaxTime)), condition: row.BenefitCondition}
	}
	return buffs
})

// dormBuff is a dorm_exp buff of the training: its benefit_effect and the
// span of ticks it counts for, [from, to] (to 0: no end).
type dormBuff struct {
	effect   float64
	from, to int64
}

// dormBuffTicks is Σ benefit_effect/100 over the ticks first..last each buff
// covers: tick i ends at load + i*period and counts when that is inside the
// buff's span.
func dormBuffTicks(buffs []dormBuff, load, period, first, last int64) float64 {
	if period <= 0 || last < first {
		return 0
	}
	total := 0.0
	for _, buff := range buffs {
		from, to := first, last
		if buff.from > load {
			from = max(from, (buff.from-load+period-1)/period)
		}
		if buff.to > 0 {
			if buff.to < load {
				continue
			}
			to = min(to, (buff.to-load)/period)
		}
		if to >= from {
			total += buff.effect / 100 * float64(to-from+1)
		}
	}
	return total
}
