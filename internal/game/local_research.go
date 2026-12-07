//go:build !core

package game

// Research Academy single-player redesign (local).
//
// Configured via <data dir>/<region>/server/research_redesign.json (off when
// missing, when "enabled": false, or on parse error). Works alongside
// fast_timers.json (5s projects) to provide:
//   - Discounted resource costs (35% Gold/Cubes) and skipping rare item costs
//   - Unlimited daily offer refreshes (RefreshFlag = 0)
//   - Auto-completed hidden condition tasks so projects never stall
//   - Stronger focus pool (4 of 5 offers from focused series) + high-rarity bias
//   - Rebalanced single-player loot: x3 PR/DR blueprints, x3 gear designs,
//     x3 specialized cores, x3 catch-up per project & cap, plus rarity-scaled
//     Gold, Oil, Gems, Cubes, Cognitive Arrays and SR/UR Gear Design Plans.

import (
	"context"
	"encoding/json"
	"math"
	"math/rand/v2"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const researchRedesignFile = "research_redesign.json"

type researchRarityBonus struct {
	Gold        uint32 `json:"gold"`
	Oil         uint32 `json:"oil"`
	Gems        uint32 `json:"gems"`
	Cubes       uint32 `json:"cubes"`
	CogArrays   uint32 `json:"cog_arrays"`
	SRGearPlans uint32 `json:"sr_gear_plans"`
	URGearPlans uint32 `json:"ur_gear_plans"`
}

type researchRedesignConfig struct {
	Comment                   json.RawMessage                `json:"_comment"`
	Enabled                   bool                           `json:"enabled"`
	CostMultiplier            float64                        `json:"cost_multiplier"`
	SkipItemCosts             bool                           `json:"skip_item_costs"`
	UnlimitedRefresh          bool                           `json:"unlimited_refresh"`
	AutoCompleteConditions    bool                           `json:"auto_complete_conditions"`
	FocusOffers               int                            `json:"focus_offers"`
	BoostHighRarity           bool                           `json:"boost_high_rarity"`
	BlueprintMultiplier       uint32                         `json:"blueprint_multiplier"`
	DesignMultiplier          uint32                         `json:"design_multiplier"`
	MaterialMultiplier        uint32                         `json:"material_multiplier"`
	SpecializedCoreMultiplier uint32                         `json:"specialized_core_multiplier"`
	CatchupMultiplier         uint32                         `json:"catchup_multiplier"`
	CatchupCapMultiplier      uint32                         `json:"catchup_cap_multiplier"`
	BonusByRarity             map[uint32]researchRarityBonus `json:"bonus_by_rarity"`
}

var researchRedesign researchRedesignConfig

func loadResearchPlus() error {
	researchRedesign = researchRedesignConfig{}
	raw, err := gamedata.ServerFile(researchRedesignFile)
	if err != nil {
		logger.LogEvent("ResearchPlus", "Load", "ignoring "+researchRedesignFile+": "+err.Error(), logger.LOG_LEVEL_WARN)
		return nil
	}
	if raw == nil {
		return nil
	}
	var cfg researchRedesignConfig
	if err := gamedata.DecodeStrict(raw, &cfg); err != nil {
		logger.LogEvent("ResearchPlus", "Load", "ignoring "+researchRedesignFile+": "+err.Error(), logger.LOG_LEVEL_WARN)
		return nil
	}
	if !cfg.Enabled {
		return nil
	}
	if cfg.CostMultiplier < 0 {
		cfg.CostMultiplier = 0
	}
	if cfg.FocusOffers <= 0 || cfg.FocusOffers > researchOffers {
		cfg.FocusOffers = researchFocusOffers
	}
	if cfg.BlueprintMultiplier == 0 {
		cfg.BlueprintMultiplier = 1
	}
	if cfg.DesignMultiplier == 0 {
		cfg.DesignMultiplier = 1
	}
	if cfg.MaterialMultiplier == 0 {
		cfg.MaterialMultiplier = 1
	}
	if cfg.SpecializedCoreMultiplier == 0 {
		cfg.SpecializedCoreMultiplier = 1
	}
	if cfg.CatchupMultiplier == 0 {
		cfg.CatchupMultiplier = 1
	}
	if cfg.CatchupCapMultiplier == 0 {
		cfg.CatchupCapMultiplier = 1
	}
	researchRedesign = cfg
	logger.LogEvent("ResearchPlus", "Load", "single-player Research Academy redesign enabled", logger.LOG_LEVEL_INFO)
	return nil
}

func researchUnlimitedRefresh() bool {
	return researchRedesign.Enabled && researchRedesign.UnlimitedRefresh
}

func researchAutoCompleteConditions() bool {
	return researchRedesign.Enabled && researchRedesign.AutoCompleteConditions
}

func researchFocusOfferCount() int {
	if researchRedesign.Enabled && researchRedesign.FocusOffers > 0 {
		return researchRedesign.FocusOffers
	}
	return researchFocusOffers
}

// researchAdjustedConsume scales research costs for single-player sustainability.
func researchAdjustedConsume(consume [][]uint32) [][]uint32 {
	if !researchRedesign.Enabled {
		return consume
	}
	if researchRedesign.CostMultiplier == 0 {
		return nil
	}
	out := make([][]uint32, 0, len(consume))
	for _, entry := range consume {
		if len(entry) < 3 {
			continue
		}
		kind, id, amt := entry[0], entry[1], entry[2]
		// Skip non-cube item sacrifices (rare gear blueprints, plates, tech boxes)
		if researchRedesign.SkipItemCosts && kind == dropTypeItem && id != 20001 {
			continue
		}
		scaled := uint32(math.Round(float64(amt) * researchRedesign.CostMultiplier))
		if scaled == 0 && amt > 0 {
			scaled = 1
		}
		out = append(out, []uint32{kind, id, scaled})
	}
	return out
}

// researchPickWeighted shuffles ids with a high-rarity bias when boost_high_rarity is on.
func researchPickWeighted(ids []uint32) {
	if !researchRedesign.Enabled || !researchRedesign.BoostHighRarity {
		rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		return
	}
	// Partition into high-rarity (Gold/Rainbow: rarity >= 4) and normal, shuffling each
	var high, mid, low []uint32
	for _, id := range ids {
		r := researchProjects[id].Rarity
		switch {
		case r >= 4:
			high = append(high, id)
		case r == 3:
			mid = append(mid, id)
		default:
			low = append(low, id)
		}
	}
	shuf := func(s []uint32) { rand.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] }) }
	shuf(high)
	shuf(mid)
	shuf(low)
	// Interleave: put 2 high-rarity candidates first (if any), then mix mid + remaining high + low
	var ordered []uint32
	takeHigh := min(2, len(high))
	ordered = append(ordered, high[:takeHigh]...)
	rest := append(append([]uint32{}, high[takeHigh:]...), mid...)
	shuf(rest)
	ordered = append(ordered, rest...)
	ordered = append(ordered, low...)
	copy(ids, ordered)
}

func researchCatchupCap(base uint32) uint32 {
	if !researchRedesign.Enabled || researchRedesign.CatchupCapMultiplier <= 1 {
		return base
	}
	return base * researchRedesign.CatchupCapMultiplier
}

func researchCatchupUnits(base uint32) uint32 {
	if !researchRedesign.Enabled || researchRedesign.CatchupMultiplier <= 1 {
		return base
	}
	return base * researchRedesign.CatchupMultiplier
}

// applyResearchRedesignDrops multiplies vanilla Research outputs by item type
// and adds single-player progression bonuses scaled by project rarity.
func applyResearchRedesignDrops(config researchConfig, drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	if !researchRedesign.Enabled {
		return drops
	}
	for _, d := range drops {
		kind, id, num := d.GetType(), d.GetId(), d.GetNumber()
		switch {
		case kind == dropTypeVItem && id == vitemSpecializedCore:
			d.Number = proto.Uint32(num * researchRedesign.SpecializedCoreMultiplier)
		case kind == dropTypeItem:
			it := researchItems[id]
			switch it.Type {
			case itemTypeBlueprint:
				d.Number = proto.Uint32(max(3, num*researchRedesign.BlueprintMultiplier))
			case itemTypeDesign:
				d.Number = proto.Uint32(num * researchRedesign.DesignMultiplier)
			case itemTypeMaterial:
				d.Number = proto.Uint32(num * researchRedesign.MaterialMultiplier)
			}
		}
	}

	rarity := config.Rarity
	if rarity < 2 {
		rarity = 2
	}
	if rarity > 5 {
		rarity = 5
	}
	if bonus, ok := researchRedesign.BonusByRarity[rarity]; ok {
		if bonus.Gold > 0 {
			drops = mergeDrop(drops, dropTypeResource, ResourceGold, bonus.Gold)
		}
		if bonus.Oil > 0 {
			drops = mergeDrop(drops, dropTypeResource, ResourceOil, bonus.Oil)
		}
		if bonus.Gems > 0 {
			drops = mergeDrop(drops, dropTypeResource, ResourceFreeGem, bonus.Gems)
		}
		if bonus.Cubes > 0 && storableDrop(dropTypeItem, 20001) {
			drops = mergeDrop(drops, dropTypeItem, 20001, bonus.Cubes)
		}
		if bonus.CogArrays > 0 && storableDrop(dropTypeItem, 15012) {
			drops = mergeDrop(drops, dropTypeItem, 15012, bonus.CogArrays)
		}
		if bonus.SRGearPlans > 0 && storableDrop(dropTypeItem, 30914) {
			drops = mergeDrop(drops, dropTypeItem, 30914, bonus.SRGearPlans)
		}
		if bonus.URGearPlans > 0 && storableDrop(dropTypeItem, 30915) {
			drops = mergeDrop(drops, dropTypeItem, 30915, bonus.URGearPlans)
		}
	}
	return drops
}

// localSendResearchRefresh sends CS_63007's reply (handleRefreshResearch's
// hook) and, with unlimited refreshes, the academy's state again behind it:
// the client counts the day's refresh itself.
func (game *Game) localSendResearchRefresh(client *connection.Client, reply *protobuf.SC_63008, err error) error {
	if err := client.Send(reply); err != nil {
		return err
	}
	if err == nil && researchUnlimitedRefresh() {
		if info, err := researchInfo(context.Background(), game.DB.Queries, client.CommanderID, time.Now()); err == nil {
			return client.PushAfterReply(info)
		}
	}
	return nil
}

// The layer comes in through the engine's extension points.
func init() {
	researchUnlimitedRefreshExt = researchUnlimitedRefresh
	researchConditionsDoneExt = researchAutoCompleteConditions
	researchFocusOffersExt = researchFocusOfferCount
	researchConsumeExt = researchAdjustedConsume
	researchCatchupCapExt = researchCatchupCap
	researchCatchupUnitsExt = researchCatchupUnits
	researchShuffleExt = researchPickWeighted
	researchDropsExt = applyResearchRedesignDrops
	researchRefreshReplyExt = (*Game).localSendResearchRefresh
}
