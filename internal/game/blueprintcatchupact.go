package game

import (
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The PR-Catchup activities (ACTIVITY_TYPE_BLUEPRINT_CATCHUP, 69):
// while one is open, a claimed research project also gives blueprints
// of the activity's ship, up to its obtain_max.
//   - FinishTechnologyCommand and FinishQueueTechnologyCommand add each
//     catchupact_list count to the open activity's data1 [client:
//     controller/command/technology/finishtechnologycommand.lua,
//     finishqueuetechnologycommand.lua];
//   - the page shows the item config_client.itemid and data1 out of
//     activity_event_blueprint_catchup.obtain_max [client:
//     view/activity/subpages/templatepage/teccatchuptemplatepage.lua];
//   - that they come with every research done, up to 30: wiki EN, Blueprint
//     Completion Plan.
//
// How many a project gives has no source (the wiki gives no number).
// Inferred: one per two hours of the project, at least one.

const catchupActivitySeconds = 2 * 3600 // a project's time per blueprint

// catchupActivityUnits is how many PR-Catchup activity blueprints a project
// gives.
func catchupActivityUnits(config researchConfig) uint32 {
	return max(1, config.Time/catchupActivitySeconds)
}

const activityTypeBlueprintCatchup = 69 // ACTIVITY_TYPE_BLUEPRINT_CATCHUP

// blueprintCatchupAct is a PR-Catchup activity: the blueprint it gives and
// how many at most.
type blueprintCatchupAct struct {
	item uint32 // activity_template config_client.itemid
	max  uint32 // activity_event_blueprint_catchup obtain_max
}

var blueprintCatchupActs = sync.OnceValue(func() map[uint32]blueprintCatchupAct {
	var templates map[uint32]struct {
		Type         uint32          `json:"type"`
		ConfigID     uint32          `json:"config_id"`
		ConfigClient json.RawMessage `json:"config_client"`
	}
	var rows map[uint32]struct {
		ObtainMax uint32 `json:"obtain_max"`
	}
	acts := map[uint32]blueprintCatchupAct{}
	err := gamedata.LoadAll(
		gamedata.Load("activity_template", &templates),
		gamedata.Load("activity_event_blueprint_catchup", &rows),
	)
	if err != nil {
		logger.WithFields("Research").Warn("PR-Catchup activities: " + err.Error())
		return acts
	}
	for id, template := range templates {
		if template.Type != activityTypeBlueprintCatchup {
			continue
		}
		var client struct {
			ItemID uint32 `json:"itemid"`
		}
		row, ok := rows[template.ConfigID]
		if json.Unmarshal(template.ConfigClient, &client) != nil || client.ItemID == 0 || !ok {
			continue
		}
		acts[id] = blueprintCatchupAct{item: client.ItemID, max: row.ObtainMax}
	}
	return acts
})

// researchActivityCatchupDrop is a claimed project's catchupact_list: units
// blueprints of the open PR-Catchup activity (the client looks up one, by
// type), counted in its data1 up to obtain_max. With several open, the one
// of lowest id that isn't complete.
func (tx *Tx) researchActivityCatchupDrop(units uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	if units == 0 {
		return nil, nil
	}
	acts := blueprintCatchupActs()
	ids := make([]uint32, 0, len(acts))
	for id := range acts {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		config, open := openActivity(id, now)
		if !open {
			continue
		}
		act := acts[id]
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return nil, err
		}
		if state.Data1 >= act.max {
			// motor: with two PR-Catchup activities open (two events of a
			// rotation), the next one once this one is complete
			continue
		}
		count := min(units, act.max-state.Data1)
		state.Data1 += count
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return nil, err
		}
		drops := []*protobuf.DROPINFO{dropInfo(dropTypeItem, act.item, count)}
		return drops, tx.grantDrops(drops)
	}
	return nil, nil
}
