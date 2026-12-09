package game

// Guild oracles.

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// suppliesClient is Guild:getSupplyCnt (model/vo/guild/guild.lua): the
// supply days the client believes the member can claim, and for which it
// sends CS_62009 (guildgetsupplyawardcommand.lua). It uses:
//   - getSupplyStartTime: max(end − guild_award_duration + 1, the day it
//     joined), with GuildMember:GetJoinZeroTime = TimeMgr:GetNextTimeByTimeStamp,
//     which is the midnight that started that day (GetTimeToNextTime − 86400);
//   - the cap GuildConst.MAX_SUPPLY_CNT = 3.
func suppliesClient(end, previousEnd, claim, login, now, duracion int64) int64 {
	t := now
	if end > 0 {
		t = min(end, now)
	}
	dayLogin := startOfDay(time.Unix(login, 0)).Unix()
	start := max(end-duracion+1, dayLogin)
	var n int64
	if claim == 0 || start > claim {
		n = int64(math.Ceil(float64(t-start) / 86400))
	} else {
		n = int64(math.Floor(float64(max(0, t-claim)) / 86400))
	}
	if previousEnd > 0 && previousEnd > claim && dayLogin <= previousEnd {
		base := claim
		if claim <= 0 {
			base = dayLogin
		}
		n += int64(math.Ceil(float64(previousEnd-base) / 86400))
	}
	return min(n, 3)
}

// TestOracle_Guild_SupplyDays: guildSupplyCount must give the same as
// Guild:getSupplyCnt. If the client counts more, it sends CS_62009, gets 1
// and sends it again on each visit (the log's reply=62010 result=1); if it
// counts less, it does not let claim what the server would give.
func TestOracle_Guild_SupplyDays(t *testing.T) {
	if guildSupplyMax != 3 {
		t.Errorf("guildset guild_award_max = %d, the client uses GuildConst.MAX_SUPPLY_CNT = 3", guildSupplyMax)
	}
	d := int64(guildSupplyDuration)
	day := startOfDay(date(2026, 12, 1, 12, 0)).Unix()
	const h = 3600
	logins := []int64{day - 30*86400 + 5*h, day - 2*86400 + 20*h}
	var purchases []int64 // when the current purchase started (0: none)
	for _, shift := range []int64{-10, -5, -3, -1, 0} {
		purchases = append(purchases, day+shift*86400+13*h)
	}
	purchases = append(purchases, 0)
	var different []string
	cases := 0
	for _, login := range logins {
		for _, purchase := range purchases {
			end := int64(0)
			if purchase > 0 {
				end = purchase + d
			}
			for _, previous := range []int64{0, day - 12*86400 + 9*h} {
				if previous > 0 && purchase > 0 && previous > purchase {
					continue
				}
				// claim: never, yesterday at midnight (the client keeps that of the day it
				// claimed) or at the end of the previous purchase
				for _, claim := range []int64{0, day - 86400, previous} {
					for _, hours := range []int64{1, 12, 23, 24 + 2, 48 + 5} {
						now := day + hours*h
						if purchase > now || login > now || claim > now {
							continue
						}
						cases++
						want := suppliesClient(end, previous, claim, login, now, d)
						logistics := db.GuildLogistic{BenefitFinishTime: uint32(end), LastBenefitFinishTime: uint32(previous)}
						member := db.GuildMember{JoinTime: uint32(login)}
						got := int64(guildSupplyCount(logistics, member, uint32(claim), time.Unix(now, 0)))
						if got != want {
							different = append(different, fmt.Sprintf("join %s, purchase %s, previous %s, claim %s, now %s: engine %d, client %d",
								fmtT(login), fmtT(purchase), fmtT(previous), fmtT(claim), fmtT(now), got, want))
						}
					}
				}
			}
		}
	}
	if cases == 0 {
		t.Fatal("no case")
	}
	for i, d := range different {
		if i == 15 {
			t.Errorf("... and %d more", len(different)-15)
			break
		}
		t.Error(d)
	}
	if len(different) > 0 {
		t.Errorf("%d of %d cases differ", len(different), cases)
	}
}

func fmtT(ts int64) string {
	if ts == 0 {
		return "-"
	}
	return time.Unix(ts, 0).In(time.UTC).Format("01-02 15h")
}
