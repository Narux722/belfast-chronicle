package game

// motor: the second hot spring (activity type 100, HOTSPRING_2):
// the pools of Uncharted Summer's island (4864) and of the Lunar New Year
// plazas of 2025 and 2026 (5787, 50421).
//
// What the client fixes [cliente: model/vo/activityvos/spring2activity.lua;
// view/activity/backhills/fireworkandspring/fireworkandspringmediator.lua,
// anniversaryisland2023/anniversaryislandhotspringmediator.lua;
// controller/command/activity/activityoperationcommand.lua (HOTSPRING_2)]:
//   - config_data is [morale per tick, places, tasks by day]; data1_list the
//     ship of each place (0 empty): every place is there from the start (no
//     opening as in type 91; what the page locks behind PT, config_client
//     unlockPt, is its own);
//   - CS_11202 cmd 1 (OPERATION_SETSHIP) sets places, kvargs1 {key place,
//     value ship or 0};
//   - its tasks are an ITaskActivity's: SC_20201 and CS_20205 (tasks.go
//     taskActivityTypes), not this request.

import (
	"encoding/json"
)

// hotSpring2Places is config_data[2], the pool's places.
func hotSpring2Places(config activityConfig) uint32 {
	var data []json.RawMessage
	var places uint32
	if json.Unmarshal(config.ConfigData, &data) == nil && len(data) >= 2 {
		_ = json.Unmarshal(data[1], &places)
	}
	return places
}

