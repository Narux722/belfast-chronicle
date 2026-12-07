package game

// Event daily and weekly missions (local, 2026-11-30, daily_tasks.json
// event_dailies): the tasks of an event's task page (TaskProxy activity
// tasks) of type 36 (Task.TYPE_ACTIVITY_ROUTINE, "daily") start over every
// server day and those of type 46 (weekly) every Monday, as in the official
// game. Belfast kept a claimed one claimed for good, so an event's daily PT
// and tickets (r04: 11 missions, about 2,850 PT a day) came once.
//
// A task starts over by losing its row (progress and claim): the client is
// told with SC_20204 (TaskProxy:removeActData drops it, claimed or not) and
// SC_20203 (addActData, progress 0). The day each task activity last
// started over is kept per commander in commander_activity_key_values, under
// a synthetic activity (eventDailyStore) the client never lists.

import (
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	eventDailyStore      = 990000002 // synthetic activity: list key = task activity, item 1 day, item 2 week
	taskTypeEventDaily   = 36
	taskTypeEventWeekly  = 46
	eventDailyItemDay    = 1
	eventDailyItemWeek   = 2
	secondsPerDayEventDT = 86400
)

// eventDailyRenewal is what renewEventDailies changed, as the client hears it.
type eventDailyRenewal struct {
	removed *protobuf.SC_20204
	added   *protobuf.SC_20203
	count   int
}

