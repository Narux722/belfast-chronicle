package game

import (
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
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

