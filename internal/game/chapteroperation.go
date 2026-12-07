package game

import (
	"context"
	"encoding/json"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The operation item of a sortie.
// CS_13101.operation_item is the special operation
// ticket the player turned on for the stage (the High-Efficiency Combat
// Logistics Plan, 61001; LevelFleetView, Chapter:GetActiveSPItemID). The
// client sends it only when [cliente: model/vo/chapter.lua GetSpItems,
// GetActiveSPItemID; model/vo/activitybuff.lua GetBenefitCondition]:
//   - the stage takes it: its special_operation_list, read through getConfig
//     (only Clearing Mode rows have one: [47, 48] in 1155 of them), has a
//     "desc" benefit_buff_template row whose benefit_condition is the item (a
//     number reads as {"item", n});
//   - the player has one (an item of type SPECIAL_OPERATION_TICKET);
//   - the chapter has no daily bonus left (GetRestDailyBonus).
//
// When the sortie goes through, the client takes one item and the sortie's
// oil x GetExtraCostRate, which it reads from the reply's operation_buff
// [cliente: controller/command/stage/trackingcommand.lua sendProto]. Those
// buffs are the item's usage_arg (61001: [5, 8, 9, 47, 48]), the list
// TrackingCommand.CalculateSpItemMoreCostRate reads to check the oil before
// sending; no capture shows the official reply. The sortie's battles read
// them from there: the oil and the morale (GetExtraCostRate, scenariooil.go).

// itemTypeSpecialOperation is Item.SPECIAL_OPERATION_TICKET.
const itemTypeSpecialOperation = 19

// benefitDesc is Chapter.OPERATION_BUFF_TYPE_DESC: the buff a stage lists
// for an item it takes.
const benefitDesc = "desc"

// operationItems are the special operation tickets' buffs (usage_arg) by item.
var operationItems = sync.OnceValue(func() map[uint32][]uint32 {
	rows, err := gamedata.Table[struct {
		Type     uint32          `json:"type"`
		UsageArg json.RawMessage `json:"usage_arg"`
	}]("item_data_statistics")
	items := map[uint32][]uint32{}
	if err != nil {
		logger.WithFields("Chapter").Warn("operation items: " + err.Error())
		return items
	}
	for id, row := range rows {
		if row.Type == itemTypeSpecialOperation {
			items[id] = gamedata.IDs(row.UsageArg)
		}
	}
	return items
})

// operationDescBuffs are the "desc" benefit_buff_template rows' items
// (benefit_condition) by buff.
var operationDescBuffs = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		BenefitType      string          `json:"benefit_type"`
		BenefitCondition json.RawMessage `json:"benefit_condition"`
	}]("benefit_buff_template")
	buffs := map[uint32]uint32{}
	if err != nil {
		return buffs
	}
	for id, row := range rows {
		if row.BenefitType != benefitDesc {
			continue
		}
		if items := gamedata.IDs(row.BenefitCondition); len(items) == 1 {
			buffs[id] = items[0]
		}
	}
	return buffs
})

// stageTakesItem tells whether the stage's special_operation_list has a
// desc buff for item (GetSpItems).
func stageTakesItem(template *chapterTemplate, item uint32) bool {
	return slices.ContainsFunc(template.specialOperations, func(buff uint32) bool {
		return operationDescBuffs()[buff] == item
	})
}

// sortieOperationBuffs are the operation_buff of a sortie with item on
// template (nil without one), or a refusal: an item that isn't a special
// operation ticket, that the stage doesn't take, or a chapter with daily
// bonus left. Whether the player has one is checked when it is spent.
func sortieOperationBuffs(ctx context.Context, queries *db.Queries, commanderID uint32, template *chapterTemplate, item uint32) ([]uint32, error) {
	if item == 0 {
		return nil, nil
	}
	buffs, ok := operationItems()[item]
	if !ok || !stageTakesItem(template, item) {
		return nil, errRefused
	}
	progress, err := chapterProgress(ctx, queries, commanderID, template.id)
	if err != nil {
		return nil, err
	}
	if rest, _ := chapterDailyBonus(template, progress.TodayDefeatCount); rest > 0 {
		return nil, errRefused
	}
	return buffs, nil
}

// sortieOil is what a sortie costs (TrackingCommand sendProto): the stage's
// oil, plus the submarine support's (supportSubmarineOil), x
// GetExtraCostRate.
func sortieOil(session *chapterSession, fleets sortieFleets) uint32 {
	oil := session.template.oil + supportSubmarineOil(session.template, fleets)
	return uint32(float64(oil) * scenarioOilRate(session))
}

// The operation item's rewards: its buffs' benefit_buff_
// template rows [cliente: view/battle/battleresultlayer.lua extraDrops; the
// rows 8, 9, 48 of 61001]:
//   - chapter_up (48, 100): "Mood, Affection, Commander EXP, Meowfficer EXP,
//     and Ship EXP Bonus", +100% each (the mood is the battle's morale,
//     scenariooil.go battleMorale);
//   - extra_drop (8, 1): one more roll of the battle's random drops [W EN:
//     Combat § High-Efficiency Combat Logistics Plan, "random drops are
//     rolled twice instead of being doubled"; medio], which the reply lists
//     apart in SC_40004.extra_drop_info and the client shows apart: the
//     items and the ship, not the coins nor the Specialized Cores;
//   - extra_activity_drop (9, 1): "Provide an extra drop for event stages",
//     the event's drops once more [W EN: the event pages, "doubles drops and
//     the boss PT"; medio]; the stage's daily first-win bonus never meets it
//     (the item isn't taken with the bonus left).

const (
	benefitExtraDrop         = "extra_drop"
	benefitExtraActivityDrop = "extra_activity_drop"
	benefitChapterUp         = "chapter_up"
)

// operationBenefits are benefit_buff_template's type and effect by id.
var operationBenefits = sync.OnceValue(func() map[uint32]struct {
	kind   string
	effect float64
} {
	rows, err := gamedata.Table[struct {
		BenefitType   string          `json:"benefit_type"`
		BenefitEffect json.RawMessage `json:"benefit_effect"`
	}]("benefit_buff_template")
	benefits := map[uint32]struct {
		kind   string
		effect float64
	}{}
	if err != nil {
		logger.WithFields("Battle").Warn("operation benefits: " + err.Error())
		return benefits
	}
	for id, row := range rows {
		benefits[id] = struct {
			kind   string
			effect float64
		}{row.BenefitType, luaNumber(row.BenefitEffect)}
	}
	return benefits
})

// operationEffect is the sum of the sortie's operation buffs of a benefit
// type.
func operationEffect(session *chapterSession, kind string) float64 {
	total := 0.0
	for _, buff := range session.info.GetOperationBuff() {
		if benefit := operationBenefits()[buff]; benefit.kind == kind {
			total += benefit.effect
		}
	}
	return total
}

// chapterUpRate is 1 + chapter_up / 100.
func chapterUpRate(session *chapterSession) float64 {
	return 1 + operationEffect(session, benefitChapterUp)/100
}

// raiseAffinity gives the battle's ships rate times the affinity they won.
func raiseAffinity(ships *battleShips, rate float64) {
	if rate <= 1 {
		return
	}
	for _, exp := range ships.exps {
		gained := exp.GetIntimacy() - min(exp.GetIntimacy(), maxIntimacy)
		extra := uint32(float64(gained) * (rate - 1))
		exp.Intimacy = proto.Uint32(exp.GetIntimacy() + extra)
		for i := range ships.updated {
			if ships.updated[i].ID == exp.GetShipId() {
				ships.updated[i].Intimacy = raiseIntimacy(ships.updated[i], extra) // motor: up to the oathed cap (affinity.go)
			}
		}
	}
}

// operationExtraDrops are SC_40004.extra_drop_info: extra_drop rolls of the
// battle's random drops and extra_activity_drop copies of its event drops.
func operationExtraDrops(session *chapterSession, expedition expeditionTemplate, score uint32, eventDrops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	var extra []*protobuf.DROPINFO
	for range int(operationEffect(session, benefitExtraDrop)) {
		for _, drop := range scenarioDrops(session.template, expedition, score) {
			fixed := drop.GetType() == dropTypeResource && drop.GetId() == ResourceGold || drop.GetType() == dropTypeVItem && drop.GetId() == vitemSpecializedCore
			if !fixed {
				extra = append(extra, drop)
			}
		}
		// the Clear Bonus is rolled again too (W EN; chapterclearbonus.go)
		extra = append(extra, clearBonus(session, expedition)...)
	}
	for range int(operationEffect(session, benefitExtraActivityDrop)) {
		for _, drop := range eventDrops {
			extra = append(extra, proto.CloneOf(drop))
		}
	}
	return extra
}
