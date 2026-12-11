//go:build !core

package game

import (
	"strconv"
	"testing"
	"time"
)

// TestLocal_BlueprintTargets_GameSeesThem: with a factor, the research ship
// tasks' lowered target_num is the server's (taskConfigs) and the game's
// (ClientDerived), the "Gather" ones included: what the claim takes is the
// lowered amount, as the game takes it from its bag.
func TestLocal_BlueprintTargets_GameSeesThem(t *testing.T) {
	if err := withConfig(t, "blueprint_tasks.json", text(`{"enabled": true, "factor": 0.1, "complete_exp_tasks": false, "remove_all": false, "remove": {"fleet_tech": false}}`), loadBlueprintTasks); err != nil {
		t.Fatal(err)
	}
	if len(blueprintLowered) == 0 {
		t.Fatal("no research task lowered")
	}
	rows := ClientDerived(time.Now())["task_data_template"]
	gather := 0
	for id, official := range blueprintLowered {
		config := taskConfigs[id]
		if config.TargetNum >= official {
			t.Errorf("%d: target_num %d, official %d", id, config.TargetNum, official)
		}
		row := rows[strconv.FormatUint(uint64(id), 10)]
		if row == nil || row["target_num"] != config.TargetNum {
			t.Errorf("%d: the game gets %v, the server uses %d", id, row, config.TargetNum)
		}
		if config.SubType == TaskSubGiveItem || config.SubType == TaskSubGiveResource {
			gather++
			if cost := taskGiveCost(config); cost == nil || cost[2] != config.TargetNum {
				t.Errorf("%d: the claim takes %v, the game %d", id, cost, config.TargetNum)
			}
		}
	}
	if gather == 0 {
		t.Error("no Gather task lowered")
	}
	if len(rows) < len(blueprintLowered) {
		t.Errorf("the game gets %d rows for %d lowered tasks", len(rows), len(blueprintLowered))
	}
}
