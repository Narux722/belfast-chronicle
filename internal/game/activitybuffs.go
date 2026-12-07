package game

// Buffs earned as drops (drop type 24, DROP_TYPE_BUFF).
//
// What the client fixes [cliente: model/vo/drop.lua, AddItemCase
// [DROP_TYPE_BUFF]; model/vo/activity.lua Ctor; model/vo/activitybuff.lua
// isActivate; model/vo/commonbuff.lua]:
//   - a buff drop doesn't go to the bag nor to the player's buff list
//     (SC_11015): it goes to its activity, benefit_buff_template.act_id, as
//     ActivityBuff(act_id, id, now + max_time), and only while that activity
//     hasn't ended;
//   - at login the activity reads them back from ACTIVITYINFO.buff_list (id,
//     timestamp);
//   - an ActivityBuff is active while its activity runs and its
//     benefit_condition holds (chapter, lv, pt, activity); its timestamp
//     isn't read. So max_time 0 (the Atelier Yumia buffs, 300201-300221) is
//     a buff for the whole event.
// The engine dropped them ("drop not stored") before: the battle buffs of
// Atelier Yumia's 20 missions (50065, r09) were lost at the next login.
//
// Kept in commander_activity_key_values: activity act_id, list
// activityBuffList (never sent as a data1 key-value list: those are the
// small list keys the client reads), item the buff, value its timestamp.

import (
	"encoding/json"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	dropTypeBuff = 24 // DROP_TYPE_BUFF, benefit_buff_template
	// activityBuffList is the key-value list of an activity's buffs
	activityBuffList = 0xB0FF0024
)

// activityBuffTemplates are benefit_buff_template's activity and lifetime
// by buff id.
var activityBuffTemplates = sync.OnceValue(func() map[uint32]struct{ activity, maxTime uint32 } {
	rows, err := gamedata.Table[struct {
		ActID   json.RawMessage `json:"act_id"`
		MaxTime json.RawMessage `json:"max_time"`
	}]("benefit_buff_template")
	buffs := map[uint32]struct{ activity, maxTime uint32 }{}
	if err != nil {
		logger.WithFields("Drops").Warn("benefit buffs: " + err.Error())
		return buffs
	}
	for id, row := range rows {
		buffs[id] = struct{ activity, maxTime uint32 }{uint32(luaNumber(row.ActID)), uint32(luaNumber(row.MaxTime))}
	}
	return buffs
})

// addActivityBuff keeps a buff drop on its activity, as the client adds it:
// nothing when the buff has no activity or the activity isn't running.
func (tx *Tx) addActivityBuff(id uint32, now time.Time) error {
	template, ok := activityBuffTemplates()[id]
	if !ok || template.activity == 0 {
		logger.WithFields("Drops", logger.FieldValue("buff", id)).Warn("buff drop without an activity: not stored")
		return nil
	}
	// open as commanderActivity sees it: at its activity_template time or
	// at the commander's own (commanderActivities)
	if _, open := openActivity(template.activity, now); !open {
		own, err := commanderActivities(tx.ctx, tx.Queries, tx.commanderID, now)
		if err != nil {
			return err
		}
		if _, running := own[template.activity]; !running {
			return nil
		}
	}
	return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, template.activity, activityBuffList, id, uint32(now.Unix())+template.maxTime)
}

// activityBuffs are an activity's stored buffs, as ACTIVITYINFO.buff_list.
func activityBuffs(lists map[uint32][]*protobuf.KEYVALUE_P11) []*protobuf.BENEFITBUFF {
	var buffs []*protobuf.BENEFITBUFF
	for _, entry := range lists[activityBuffList] {
		buffs = append(buffs, &protobuf.BENEFITBUFF{Id: proto.Uint32(entry.GetKey()), Timestamp: proto.Uint32(entry.GetValue())})
	}
	slices.SortFunc(buffs, func(a, b *protobuf.BENEFITBUFF) int { return int(a.GetId()) - int(b.GetId()) })
	return buffs
}
