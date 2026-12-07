package game

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The Specialized Core's monthly cap. gameset
// urpt_chapter_max is [limit id, cap]: the Specialized Core (virtual type
// 20) is stored as the item of the limit id, and a month gives at most cap
// of it [cliente: model/vo/drop.lua, virtual type 20: min(cap −
// BagProxy:GetLimitCntById(id), count), then AddLimitCnt]. The client reads
// the count from SC_15001.limit_list at login and sets it back to 0 at the
// month's change (ShopsProxy timeCall, ClearLimitCnt) [cliente:
// model/proxy/bagproxy.lua, shopsproxy.lua]; the retire screen and the
// tasks cap by it too (ShipCalcHelper.CalcDestoryRes, Task).
//
// The count lives in commander_activity_key_values with no activity (0),
// the limit id as its list and the month (server time, year * 100 + month)
// as its key. The local layer can lift the cap.

const coreLimitNoActivity = 0

// coreLimitMonth is the month the count runs in: the calendar month on the
// server clock (the client's monthly timeCall), not the local layer's
// shortened shop periods.
func coreLimitMonth(now time.Time) uint32 {
	now = now.In(gamedata.Zone())
	return uint32(now.Year()*100 + int(now.Month()))
}

// specializedCoresThisMonth is how many the commander got this month.
func specializedCoresThisMonth(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (uint32, error) {
	list, err := queries.ActivityKeyList(ctx, commanderID, coreLimitNoActivity, specializedCoreCap[0])
	if err != nil {
		return 0, err
	}
	return list[coreLimitMonth(now)], nil
}

// grantSpecializedCores gives count Specialized Cores, capped to what is left
// of the month's cap, and counts them; it returns how many it gave.
func (tx *Tx) grantSpecializedCores(count uint32, now time.Time) (uint32, error) {
	if coreCapLiftedExt() { // motor: an extension point (motor_ext.go)
		return count, tx.AddItem(itemSpecializedCore, count)
	}
	got, err := specializedCoresThisMonth(tx.ctx, tx.Queries, tx.commanderID, now)
	if err != nil {
		return 0, err
	}
	given := min(count, specializedCoreCap[1]-min(got, specializedCoreCap[1]))
	if given == 0 {
		return 0, nil
	}
	if err := tx.AddItem(itemSpecializedCore, given); err != nil {
		return 0, err
	}
	return given, tx.SetActivityKeyValue(tx.ctx, tx.commanderID, coreLimitNoActivity, specializedCoreCap[0], coreLimitMonth(now), got+given)
}

// specializedCoreLimitList is SC_15001's limit_list: the month's count of the
// limit id.
func specializedCoreLimitList(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) ([]*protobuf.ITEMINFO, error) {
	got, err := specializedCoresThisMonth(ctx, queries, commanderID, now)
	if err != nil {
		return nil, err
	}
	if coreCapLiftedExt() { // motor: an extension point (motor_ext.go)
		got = 0
	}
	return []*protobuf.ITEMINFO{{Id: proto.Uint32(specializedCoreCap[0]), Count: proto.Uint32(got)}}, nil
}
