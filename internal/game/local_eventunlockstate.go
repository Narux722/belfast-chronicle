//go:build !core

package game

// Events unlocked from the first day, for what the server stored before
// (local, 2026-12-04; event_unlock.json,
// gamedata/local_eventunlock.go). The windows of the active rotation start
// "days" earlier, but two activity types keep their start in their stored
// state, written the first time the commander had them:
//   - a task list (18): data1, the day its days count from
//     (openTaskListDays: the day N tasks are handed out from day N);
//   - a PT page (74): data2, the day its day_unlock counts from
//     (ActivityPtData.startTime, ptUnlocked).
// The main server stored r05's at its activation (2026-12-04 04:18) and the
// windows moved back at 10:14: those pages still opened one day a day. With
// event_unlock on, a stored start later than the window's is read as the
// window's (the client gets it in SC_11200 and counts from it as well).
// Off, the stored state is left as it is.

import (
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// eventUnlockState is state with its start no later than its window's.
func eventUnlockState(config activityConfig, state db.CommanderActivity) db.CommanderActivity {
	if config.Type != activityTypeTaskList && config.Type != activityTypePTBuff {
		return state
	}
	if config.Time.Start.IsZero() || gamedata.EventUnlockDays() == 0 {
		return state
	}
	start := uint32(config.Time.Start.Unix())
	if config.Type == activityTypeTaskList {
		state.Data1 = min(state.Data1, start)
	} else if state.Data2 != 0 {
		state.Data2 = min(state.Data2, start)
	}
	return state
}

// The layer comes in through the engine's extension points.
func init() {
	activityStateExt = eventUnlockState
}
