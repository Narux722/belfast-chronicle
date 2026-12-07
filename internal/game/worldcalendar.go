package game

// Operation Siren's month and week as calendar keys. The client takes the
// server's zone from monday_0oclock_timestamp at login, so a month or a week
// is a calendar one in the zone in force. The engine kept them as instants
// (the Unix start of the month or week in the zone of the moment), and a
// change of zone (the server clock's offset, `$ dia`) moves that instant:
// every change used to start the Arbiters' month again (the Normal back to
// full hp and its rewards again, the 4200 reopened though submitted), give
// the week's oil purchases of AP back, and leave the monthly reset's date
// behind. Now they are a month key (year * 12 + month - 1) and a week index
// since mondayReference, which a zone change doesn't move. Stored instants
// (older saves) are read as the calendar month or week they fall in, half
// a day in to stay clear of a zone's edge.

import (
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// calendarKeyLimit: a stored month or week below it is already a key.
const calendarKeyLimit = 1_000_000

// calendarMonth is now's month key in the server's zone.
func calendarMonth(now time.Time) uint32 {
	local := now.In(gamedata.Zone())
	return uint32(local.Year()*12 + int(local.Month()) - 1)
}

// storedMonthKey reads a stored month: a key, or an instant inside the month.
func storedMonthKey(stored uint32) uint32 {
	if stored < calendarKeyLimit {
		return stored
	}
	return calendarMonth(time.Unix(int64(stored)+12*3600, 0))
}

// calendarWeek is now's week index since mondayReference.
func calendarWeek(now time.Time) int64 {
	elapsed := now.Unix() - mondayReference()
	span := int64(week / time.Second)
	if elapsed < 0 {
		return (elapsed - span + 1) / span
	}
	return elapsed / span
}

// weekKey reads a stored week: an index, or an instant inside the week.
func weekKey(stored int64) int64 {
	if stored > -calendarKeyLimit && stored < calendarKeyLimit {
		return stored
	}
	return calendarWeek(time.Unix(stored+12*3600, 0))
}

// sameWeekAs tells whether a stored week start (an instant) is now's week,
// and sameMonthAs a stored month start: as calendar keys, so that a change
// of the server's zone (`$ dia`) doesn't start the week or the month again
// (the guild's rankings and the Arcade's weekly and monthly counts
// kept instants, as Operation Siren did before).
func sameWeekAs(stored int64, now time.Time) bool {
	return stored != 0 && weekKey(stored) == calendarWeek(now)
}

func sameMonthAs(stored int64, now time.Time) bool {
	return stored != 0 && storedMonthKey(uint32(stored)) == calendarMonth(now)
}

// expiry is last_change_group_timestamp: the start, in the server's zone
// now, of the month the stored date opens (0 for none).
func (state *worldState) expiry() uint32 {
	if state.ExpiredTime == 0 {
		return 0
	}
	return uint32(startOfMonth(time.Unix(int64(state.ExpiredTime)+12*3600, 0)).Unix())
}
