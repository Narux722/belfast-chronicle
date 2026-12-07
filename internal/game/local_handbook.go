//go:build !core

package game

// Handbook single-player economy redesign (local).
//
// Configured via <data dir>/<region>/server/handbook_redesign.json (off when
// missing, when "enabled": false, or on parse error). Rebalances:
//   - Rookie Missions (pages 100101..100901): escalating Gold, Oil, Gems,
//     Wisdom Cubes, Quick Finishers, Tech Boxes, Gear Plans and PR/DR Blueprints
//   - Mechanic Tutorials (pages 200101..203401): Gold, Oil, Gems, Cubes plus
//     thematic progression kits per page
//   - Dev. Missions (51101..51240, activity 30445): Gold, Oil, Gems, Cubes,
//     PR/DR Shipyard Blueprints, Combat Data Packs, and UR Gear Design Plans

import (
	"encoding/json"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const handbookRedesignFile = "handbook_redesign.json"

type handbookPhaseRule struct {
	TaskGold      uint32      `json:"task_gold"`
	TaskOil       uint32      `json:"task_oil"`
	TaskGems      uint32      `json:"task_gems"`
	TaskCubes     uint32      `json:"task_cubes"`
	TaskFinishers uint32      `json:"task_finishers"`
	PageGold      uint32      `json:"page_gold"`
	PageOil       uint32      `json:"page_oil"`
	PageGems      uint32      `json:"page_gems"`
	PageCubes     uint32      `json:"page_cubes"`
	PageBonus     [][2]uint32 `json:"page_bonus"`
}

type handbookTutorialRule struct {
	TaskGold  uint32 `json:"task_gold"`
	TaskOil   uint32 `json:"task_oil"`
	TaskGems  uint32 `json:"task_gems"`
	TaskCubes uint32 `json:"task_cubes"`
	PageGold  uint32 `json:"page_gold"`
	PageOil   uint32 `json:"page_oil"`
	PageGems  uint32 `json:"page_gems"`
	PageCubes uint32 `json:"page_cubes"`
}

type handbookDevRule struct {
	TaskGold         uint32 `json:"task_gold"`
	TaskOil          uint32 `json:"task_oil"`
	TaskGems         uint32 `json:"task_gems"`
	TaskCubes        uint32 `json:"task_cubes"`
	PRBPCount        uint32 `json:"pr_bp_count"`
	DRBPCount        uint32 `json:"dr_bp_count"`
	FinalGold        uint32 `json:"final_gold"`
	FinalOil         uint32 `json:"final_oil"`
	FinalGems        uint32 `json:"final_gems"`
	FinalCubes       uint32 `json:"final_cubes"`
	FinalDRBPCount   uint32 `json:"final_dr_bp_count"`
	FinalURGearPlans uint32 `json:"final_ur_gear_plans"`
}

type handbookRedesignConfig struct {
	Comment          json.RawMessage              `json:"_comment"`
	Enabled          bool                         `json:"enabled"`
	KeepVanillaDrops bool                         `json:"keep_vanilla_drops"`
	RookiePhases     map[uint32]handbookPhaseRule `json:"rookie_phases"`
	TutorialBase     handbookTutorialRule         `json:"tutorial_base"`
	DevMissions      handbookDevRule              `json:"dev_missions"`
}

var (
	handbookRedesign handbookRedesignConfig

	handbookPRBlueprints = []uint32{42000, 42010, 42020, 42030, 42040, 42050, 42060, 42070, 42080}
	handbookDRBlueprints = []uint32{42017, 42026, 42036, 42046, 42056, 42066, 42076, 42086}
	handbookT5TechPacks  = []uint32{30015, 30025, 30035, 30045}
	handbookT4TechPacks  = []uint32{30014, 30024, 30034, 30044}
	handbookT4Books      = []uint32{16004, 16014, 16024}
	handbookT4Plates     = []uint32{17004, 17014, 17024, 17034, 17044}
	handbookCombatData   = []uint32{20101, 20102, 20103, 20104, 20105, 20106, 20107, 20108, 20109}
)

func loadHandbookPlus() error {
	handbookRedesign = handbookRedesignConfig{}
	raw, err := gamedata.ServerFile(handbookRedesignFile)
	if err != nil {
		logger.LogEvent("HandbookPlus", "Load", "ignoring "+handbookRedesignFile+": "+err.Error(), logger.LOG_LEVEL_WARN)
		return nil
	}
	if raw == nil {
		return nil
	}
	var cfg handbookRedesignConfig
	if err := gamedata.DecodeStrict(raw, &cfg); err != nil {
		logger.LogEvent("HandbookPlus", "Load", "ignoring "+handbookRedesignFile+": "+err.Error(), logger.LOG_LEVEL_WARN)
		return nil
	}
	if !cfg.Enabled {
		return nil
	}
	handbookRedesign = cfg
	logger.LogEvent("HandbookPlus", "Load", "single-player Handbook redesign enabled", logger.LOG_LEVEL_INFO)
	return nil
}

// pickOne is one of pool for seed (a task or page id; local, 2026-11-30:
// was random). Fixed per task, so the reward pack the game shows
// (rewardpacks.go) is what the claim gives.
func pickOne(pool []uint32, seed uint32) uint32 {
	return pool[(seed*2654435761)%uint32(len(pool))]
}

func addHBResource(drops []*protobuf.DROPINFO, resID, amount uint32) []*protobuf.DROPINFO {
	if amount == 0 {
		return drops
	}
	return mergeDrop(drops, dropTypeResource, resID, amount)
}

func addHBItem(drops []*protobuf.DROPINFO, itemID, amount uint32) []*protobuf.DROPINFO {
	if itemID == 0 || amount == 0 || !storableDrop(dropTypeItem, itemID) {
		return drops
	}
	return mergeDrop(drops, dropTypeItem, itemID, amount)
}

// handbookPageOfTask returns the first tutorial_handbook_task page owning taskID.
func handbookPageOfTask(taskID uint32) uint32 {
	for _, ref := range handbookTaskPages[taskID] {
		if ref.pageTask {
			return ref.page
		}
	}
	return 0
}

// isDevMissionTask reports whether taskID belongs to Dev. Missions (activity 30445: 51101..51240).
func isDevMissionTask(taskID uint32) (isDev bool, isPhaseFinal bool) {
	if taskID < 51101 || taskID > 51240 {
		return false, false
	}
	return true, (taskID-51100)%20 == 0
}

// applyHandbookTaskRewards enriches rewards for Handbook Rookie Missions,
// Mechanic Tutorials, and Dev. Missions (tasks.go claim hook).
func applyHandbookTaskRewards(taskID uint32, vanilla []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	if !handbookRedesign.Enabled {
		return vanilla
	}
	pageID := handbookPageOfTask(taskID)
	isDev, isDevFinal := isDevMissionTask(taskID)
	if pageID == 0 && !isDev {
		return vanilla
	}

	var drops []*protobuf.DROPINFO
	if handbookRedesign.KeepVanillaDrops {
		for _, d := range vanilla {
			drops = mergeDrop(drops, d.GetType(), d.GetId(), d.GetNumber())
		}
	}

	// 1. Rookie Missions (100101..100901)
	if rule, ok := handbookRedesign.RookiePhases[pageID]; ok {
		drops = addHBResource(drops, ResourceGold, rule.TaskGold)
		drops = addHBResource(drops, ResourceOil, rule.TaskOil)
		drops = addHBResource(drops, ResourceFreeGem, rule.TaskGems)
		drops = addHBItem(drops, 20001, rule.TaskCubes)
		drops = addHBItem(drops, 15003, rule.TaskFinishers)
		return drops
	}

	// 2. Mechanic Tutorials (200101..203401)
	if pageID >= 200101 && pageID <= 203401 {
		base := handbookRedesign.TutorialBase
		drops = addHBResource(drops, ResourceGold, base.TaskGold)
		drops = addHBResource(drops, ResourceOil, base.TaskOil)
		drops = addHBResource(drops, ResourceFreeGem, base.TaskGems)
		drops = addHBItem(drops, 20001, base.TaskCubes)
		drops = addTutorialThematicBonus(drops, pageID, false)
		return drops
	}

	// 3. Dev. Missions (51101..51240)
	if isDev {
		dev := handbookRedesign.DevMissions
		if isDevFinal {
			drops = addHBResource(drops, ResourceGold, dev.FinalGold)
			drops = addHBResource(drops, ResourceOil, dev.FinalOil)
			drops = addHBResource(drops, ResourceFreeGem, dev.FinalGems)
			drops = addHBItem(drops, 20001, dev.FinalCubes)
			drops = addHBItem(drops, pickOne(handbookDRBlueprints, taskID), dev.FinalDRBPCount)
			drops = addHBItem(drops, 30915, dev.FinalURGearPlans)
		} else {
			drops = addHBResource(drops, ResourceGold, dev.TaskGold)
			drops = addHBResource(drops, ResourceOil, dev.TaskOil)
			drops = addHBResource(drops, ResourceFreeGem, dev.TaskGems)
			drops = addHBItem(drops, 20001, dev.TaskCubes)
			drops = addHBItem(drops, pickOne(handbookPRBlueprints, taskID), dev.PRBPCount)
			drops = addHBItem(drops, pickOne(handbookDRBlueprints, taskID), dev.DRBPCount)
			drops = addHBItem(drops, pickOne(handbookCombatData, taskID), 2)
		}
		return drops
	}

	return vanilla
}

// applyHandbookPageRewards enriches page/phase completion awards (CS_22304).
func applyHandbookPageRewards(pageID, award uint32, vanilla []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	if !handbookRedesign.Enabled {
		return vanilla
	}
	var drops []*protobuf.DROPINFO
	if handbookRedesign.KeepVanillaDrops {
		for _, d := range vanilla {
			drops = mergeDrop(drops, d.GetType(), d.GetId(), d.GetNumber())
		}
	}

	if rule, ok := handbookRedesign.RookiePhases[pageID]; ok {
		drops = addHBResource(drops, ResourceGold, rule.PageGold)
		drops = addHBResource(drops, ResourceOil, rule.PageOil)
		drops = addHBResource(drops, ResourceFreeGem, rule.PageGems)
		drops = addHBItem(drops, 20001, rule.PageCubes)
		for _, b := range rule.PageBonus {
			drops = addHBItem(drops, b[0], b[1])
		}
		return drops
	}

	if pageID >= 200101 && pageID <= 203401 {
		base := handbookRedesign.TutorialBase
		drops = addHBResource(drops, ResourceGold, base.PageGold)
		drops = addHBResource(drops, ResourceOil, base.PageOil)
		drops = addHBResource(drops, ResourceFreeGem, base.PageGems)
		drops = addHBItem(drops, 20001, base.PageCubes)
		drops = addTutorialThematicBonus(drops, pageID, true)
		return drops
	}

	return vanilla
}

// addTutorialThematicBonus adds system-appropriate progression items for each
// Mechanic Tutorial page (both per-task and stronger on page completion).
func addTutorialThematicBonus(drops []*protobuf.DROPINFO, pageID uint32, isPageAward bool) []*protobuf.DROPINFO {
	switch pageID {
	case 200201, 200801, 200901, 201401: // Build, Shop, Supply Shop, Mail
		if isPageAward {
			return addHBItem(drops, 15003, 10)
		}
		return addHBItem(drops, 15003, 3)
	case 201001, 202901: // Tactical Class, Lecture Hall
		if isPageAward {
			drops = addHBItem(drops, pickOne(handbookT4Books, pageID), 3)
			return addHBItem(drops, 15012, 30)
		}
		return addHBItem(drops, pickOne(handbookT4Books, pageID), 1)
	case 201501, 203001: // Gear, Gear Lab
		if isPageAward {
			drops = addHBItem(drops, 30202, 2)
			return addHBItem(drops, 30915, 1)
		}
		drops = addHBItem(drops, pickOne(handbookT4TechPacks, pageID), 2)
		return addHBItem(drops, 30913, 2)
	case 202501, 202601, 202301: // Lab, Shipyard, Prototype Shop
		if isPageAward {
			drops = addHBItem(drops, pickOne(handbookDRBlueprints, pageID), 5)
			return addHBItem(drops, pickOne(handbookCombatData, pageID), 5)
		}
		drops = addHBItem(drops, pickOne(handbookPRBlueprints, pageID), 3)
		return addHBItem(drops, pickOne(handbookCombatData, pageID), 2)
	case 203201, 203301: // Operation Siren, META Lab
		if isPageAward {
			drops = addHBItem(drops, 16032, 6)
			return addHBItem(drops, 30915, 1)
		}
		drops = addHBItem(drops, 16032, 2)
		return addHBItem(drops, pickOne(handbookT4Plates, pageID), 2)
	default: // General tutorials (Battle, Enhance, Dailies, Guild, Dorm, etc.)
		if isPageAward {
			drops = addHBItem(drops, pickOne(handbookT5TechPacks, pageID), 2)
			return addHBItem(drops, 15012, 25)
		}
		drops = addHBItem(drops, pickOne(handbookT4Plates, pageID), 2)
		return addHBItem(drops, 61001, 1)
	}
}

// The layer comes in through the engine's extension points.
func init() {
	handbookPageRewardsExt = applyHandbookPageRewards
	handbookTaskRewardsExt = applyHandbookTaskRewards
}
