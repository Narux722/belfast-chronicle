package game

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"testing"
)

// extDefault gives the function that leaves an extension point at the value
// it was born with (the official behavior) and returns how to go back to the
// one it had.
func extDefault[T any](ptr *T, value T) func() func() {
	return func() func() {
		recorded := *ptr
		*ptr = value
		return func() { *ptr = recorded }
	}
}

// extDefaults has each extension point of the package with its default
// value: the initializer runs before any init, so each value is the one
// motor_ext.go declares.
var extDefaults = map[string]func() func(){
	"timerExt":                    extDefault(&timerExt, timerExt),
	"quickFinishLateExt":          extDefault(&quickFinishLateExt, quickFinishLateExt),
	"startCommissionReplyExt":     extDefault(&startCommissionReplyExt, startCommissionReplyExt),
	"fleetTechReplyExt":           extDefault(&fleetTechReplyExt, fleetTechReplyExt),
	"fleetTechRefusalExt":         extDefault(&fleetTechRefusalExt, fleetTechRefusalExt),
	"guildOperationStartedExt":    extDefault(&guildOperationStartedExt, guildOperationStartedExt),
	"guildDispatchedExt":          extDefault(&guildDispatchedExt, guildDispatchedExt),
	"guildBossUpExt":              extDefault(&guildBossUpExt, guildBossUpExt),
	"guildMissionSpeedExt":        extDefault(&guildMissionSpeedExt, guildMissionSpeedExt),
	"loginTimersExt":              extDefault(&loginTimersExt, loginTimersExt),
	"shoppingReplyExt":            extDefault(&shoppingReplyExt, shoppingReplyExt),
	"metaBattleExpExt":            extDefault(&metaBattleExpExt, metaBattleExpExt),
	"pushMetaSkillsExt":           extDefault(&pushMetaSkillsExt, pushMetaSkillsExt),
	"metaSwitchesPerDayExt":       extDefault(&metaSwitchesPerDayExt, metaSwitchesPerDayExt),
	"metaBookExpExt":              extDefault(&metaBookExpExt, metaBookExpExt),
	"bossInfoExt":                 extDefault(&bossInfoExt, bossInfoExt),
	"bossInfiniteSummonsExt":      extDefault(&bossInfiniteSummonsExt, bossInfiniteSummonsExt),
	"fillSummonsExt":              extDefault(&fillSummonsExt, fillSummonsExt),
	"selfBossInfoExt":             extDefault(&selfBossInfoExt, selfBossInfoExt),
	"summonsToSpendExt":           extDefault(&summonsToSpendExt, summonsToSpendExt),
	"clearBossRanksExt":           extDefault(&clearBossRanksExt, clearBossRanksExt),
	"bossRankListExt":             extDefault(&bossRankListExt, bossRankListExt),
	"supportCooldownExt":          extDefault(&supportCooldownExt, supportCooldownExt),
	"bossSupportExt":              extDefault(&bossSupportExt, bossSupportExt),
	"pushBossAttackExt":           extDefault(&pushBossAttackExt, pushBossAttackExt),
	"bossSyncPtExt":               extDefault(&bossSyncPtExt, bossSyncPtExt),
	"rankCountsExt":               extDefault(&rankCountsExt, rankCountsExt),
	"bossFormationExt":            extDefault(&bossFormationExt, bossFormationExt),
	"bossFreeOilExt":              extDefault(&bossFreeOilExt, bossFreeOilExt),
	"afterMetaBattleExt":          extDefault(&afterMetaBattleExt, afterMetaBattleExt),
	"autoBattleOilExt":            extDefault(&autoBattleOilExt, autoBattleOilExt),
	"bossSeasonExt":               extDefault(&bossSeasonExt, bossSeasonExt),
	"guildExtraMembersExt":        extDefault(&guildExtraMembersExt, guildExtraMembersExt),
	"guildExtraMemberInfoExt":     extDefault(&guildExtraMemberInfoExt, guildExtraMemberInfoExt),
	"guildClientSeenExt":          extDefault(&guildClientSeenExt, guildClientSeenExt),
	"guildFoundedExt":             extDefault(&guildFoundedExt, guildFoundedExt),
	"guildChatExt":                extDefault(&guildChatExt, guildChatExt),
	"guildSetDutyExt":             extDefault(&guildSetDutyExt, guildSetDutyExt),
	"guildFireExt":                extDefault(&guildFireExt, guildFireExt),
	"guildListExt":                extDefault(&guildListExt, guildListExt),
	"guildSearchExt":              extDefault(&guildSearchExt, guildSearchExt),
	"guildApplyExt":               extDefault(&guildApplyExt, guildApplyExt),
	"guildAssaultFleetsExt":       extDefault(&guildAssaultFleetsExt, guildAssaultFleetsExt),
	"guildSupportShipExt":         extDefault(&guildSupportShipExt, guildSupportShipExt),
	"guildRecommendedExt":         extDefault(&guildRecommendedExt, guildRecommendedExt),
	"guildRecommendExt":           extDefault(&guildRecommendExt, guildRecommendExt),
	"otherIslandExt":              extDefault(&otherIslandExt, otherIslandExt),
	"saveOtherIslandExt":          extDefault(&saveOtherIslandExt, saveOtherIslandExt),
	"friendRequestExt":            extDefault(&friendRequestExt, friendRequestExt),
	"blockPlayerExt":              extDefault(&blockPlayerExt, blockPlayerExt),
	"blacklistExt":                extDefault(&blacklistExt, blacklistExt),
	"otherPlayersExt":             extDefault(&otherPlayersExt, otherPlayersExt),
	"searchPlayerExt":             extDefault(&searchPlayerExt, searchPlayerExt),
	"shopPeriodEndExt":            extDefault(&shopPeriodEndExt, shopPeriodEndExt),
	"shopPeriodStartExt":          extDefault(&shopPeriodStartExt, shopPeriodStartExt),
	"monthShopKeyExt":             extDefault(&monthShopKeyExt, monthShopKeyExt),
	"groupResetAtExt":             extDefault(&groupResetAtExt, groupResetAtExt),
	"shopPurchasesExt":            extDefault(&shopPurchasesExt, shopPurchasesExt),
	"shopGroupPurchasesExt":       extDefault(&shopGroupPurchasesExt, shopGroupPurchasesExt),
	"oilRowBuyableExt":            extDefault(&oilRowBuyableExt, oilRowBuyableExt),
	"portRotationExt":             extDefault(&portRotationExt, portRotationExt),
	"portBoughtExt":               extDefault(&portBoughtExt, portBoughtExt),
	"researchUnlimitedRefreshExt": extDefault(&researchUnlimitedRefreshExt, researchUnlimitedRefreshExt),
	"researchConditionsDoneExt":   extDefault(&researchConditionsDoneExt, researchConditionsDoneExt),
	"researchFocusOffersExt":      extDefault(&researchFocusOffersExt, researchFocusOffersExt),
	"researchConsumeExt":          extDefault(&researchConsumeExt, researchConsumeExt),
	"researchCatchupCapExt":       extDefault(&researchCatchupCapExt, researchCatchupCapExt),
	"researchCatchupUnitsExt":     extDefault(&researchCatchupUnitsExt, researchCatchupUnitsExt),
	"researchShuffleExt":          extDefault(&researchShuffleExt, researchShuffleExt),
	"researchDropsExt":            extDefault(&researchDropsExt, researchDropsExt),
	"researchRefreshReplyExt":     extDefault(&researchRefreshReplyExt, researchRefreshReplyExt),
	"blueprintNoCooldownExt":      extDefault(&blueprintNoCooldownExt, blueprintNoCooldownExt),
	"blueprintStartExt":           extDefault(&blueprintStartExt, blueprintStartExt),
	"blueprintStartedExt":         extDefault(&blueprintStartedExt, blueprintStartedExt),
	"blueprintStartReplyExt":      extDefault(&blueprintStartReplyExt, blueprintStartReplyExt),
	"researchTaskProgressExt":     extDefault(&researchTaskProgressExt, researchTaskProgressExt),
	"blueprintTaskTriggeredExt":   extDefault(&blueprintTaskTriggeredExt, blueprintTaskTriggeredExt),
	"blueprintTasksAtLoginExt":    extDefault(&blueprintTasksAtLoginExt, blueprintTasksAtLoginExt),
	"archiveStarExt":              extDefault(&archiveStarExt, archiveStarExt),
	"researchTaskClaimedExt":      extDefault(&researchTaskClaimedExt, researchTaskClaimedExt),
	"dailyRaidDropsExt":           extDefault(&dailyRaidDropsExt, dailyRaidDropsExt),
	"dailyRaidsAllDailyExt":       extDefault(&dailyRaidsAllDailyExt, dailyRaidsAllDailyExt),
	"dailyRaidsAllDaysExt":        extDefault(&dailyRaidsAllDaysExt, dailyRaidsAllDaysExt),
	"dailyRaidCountsExt":          extDefault(&dailyRaidCountsExt, dailyRaidCountsExt),
	"dailyRaidLimitExt":           extDefault(&dailyRaidLimitExt, dailyRaidLimitExt),
	"dailyRaidReplyExt":           extDefault(&dailyRaidReplyExt, dailyRaidReplyExt),
	"dailyQuickSystemExt":         extDefault(&dailyQuickSystemExt, dailyQuickSystemExt),
	"dailyQuickRewardsExt":        extDefault(&dailyQuickRewardsExt, dailyQuickRewardsExt),
	"monopolyRollStartExt":        extDefault(&monopolyRollStartExt, monopolyRollStartExt),
	"monopolyUsedRollsExt":        extDefault(&monopolyUsedRollsExt, monopolyUsedRollsExt),
	"monopolyLapDropsExt":         extDefault(&monopolyLapDropsExt, monopolyLapDropsExt),
	"monopolyCellEventExt":        extDefault(&monopolyCellEventExt, monopolyCellEventExt),
	"monopolyRollExt":             extDefault(&monopolyRollExt, monopolyRollExt),
	"monopolyDropsExt":            extDefault(&monopolyDropsExt, monopolyDropsExt),
	"miniGameVoucherPageExt":      extDefault(&miniGameVoucherPageExt, miniGameVoucherPageExt),
	"streetStockExt":              extDefault(&streetStockExt, streetStockExt),
	"streetPurchaseLimitExt":      extDefault(&streetPurchaseLimitExt, streetPurchaseLimitExt),
	"rivalExtraExt":               extDefault(&rivalExtraExt, rivalExtraExt),
	"standingNotCommanderExt":     extDefault(&standingNotCommanderExt, standingNotCommanderExt),
	"exerciseStandingsExt":        extDefault(&exerciseStandingsExt, exerciseStandingsExt),
	"exerciseTargetExt":           extDefault(&exerciseTargetExt, exerciseTargetExt),
	"exerciseRivalPoolExt":        extDefault(&exerciseRivalPoolExt, exerciseRivalPoolExt),
	"exerciseArenaRankExt":        extDefault(&exerciseArenaRankExt, exerciseArenaRankExt),
	"exerciseDuelExt":             extDefault(&exerciseDuelExt, exerciseDuelExt),
	"exerciseInfoSentExt":         extDefault(&exerciseInfoSentExt, exerciseInfoSentExt),
	"worldLootExt":                extDefault(&worldLootExt, worldLootExt),
	"worldBattleDropsExt":         extDefault(&worldBattleDropsExt, worldBattleDropsExt),
	"worldBossDropsExt":           extDefault(&worldBossDropsExt, worldBossDropsExt),
	"worldEventDropsExt":          extDefault(&worldEventDropsExt, worldEventDropsExt),
	"worldSearchDropsExt":         extDefault(&worldSearchDropsExt, worldSearchDropsExt),
	"worldSectorDropsExt":         extDefault(&worldSectorDropsExt, worldSectorDropsExt),
	"otherBossAssistsExt":         extDefault(&otherBossAssistsExt, otherBossAssistsExt),
	"otherBossesPushExt":          extDefault(&otherBossesPushExt, otherBossesPushExt),
	"otherBossRankExt":            extDefault(&otherBossRankExt, otherBossRankExt),
	"otherBossCheckExt":           extDefault(&otherBossCheckExt, otherBossCheckExt),
	"otherBossListExt":            extDefault(&otherBossListExt, otherBossListExt),
	"otherBossBeginExt":           extDefault(&otherBossBeginExt, otherBossBeginExt),
	"otherBossFinishExt":          extDefault(&otherBossFinishExt, otherBossFinishExt),
	"dormLevelExt":                extDefault(&dormLevelExt, dormLevelExt),
	"dormRulesExt":                extDefault(&dormRulesExt, dormRulesExt),
	"dormRestTrainsExt":           extDefault(&dormRestTrainsExt, dormRestTrainsExt),
	"dormComfortExpExt":           extDefault(&dormComfortExpExt, dormComfortExpExt),
	"dormExtensionExt":            extDefault(&dormExtensionExt, dormExtensionExt),
	"dormMealEffectExt":           extDefault(&dormMealEffectExt, dormMealEffectExt),
	"guildShopGoodsExt":           extDefault(&guildShopGoodsExt, guildShopGoodsExt),
	"guildGoodsLimitExt":          extDefault(&guildGoodsLimitExt, guildGoodsLimitExt),
	"guildBossDailyLimitExt":      extDefault(&guildBossDailyLimitExt, guildBossDailyLimitExt),
	"guildBossShownCountExt":      extDefault(&guildBossShownCountExt, guildBossShownCountExt),
	"guildShownJoinsExt":          extDefault(&guildShownJoinsExt, guildShownJoinsExt),
	"guildJoinsCapExt":            extDefault(&guildJoinsCapExt, guildJoinsCapExt),
	"playerBattleExpExt":          extDefault(&playerBattleExpExt, playerBattleExpExt),
	"shipExpRateExt":              extDefault(&shipExpRateExt, shipExpRateExt),
	"skillBookExpExt":             extDefault(&skillBookExpExt, skillBookExpExt),
	"keptCurrencyExt":             extDefault(&keptCurrencyExt, keptCurrencyExt),
	"affinityGainExt":             extDefault(&affinityGainExt, affinityGainExt),
	"companionTrustExt":           extDefault(&companionTrustExt, companionTrustExt),
	"battleFragmentsExt":          extDefault(&battleFragmentsExt, battleFragmentsExt),
	"buildTimesExt":               extDefault(&buildTimesExt, buildTimesExt),
	"handoverPastClientExt":       extDefault(&handoverPastClientExt, handoverPastClientExt),
	"deployedSubmarinesExt":       extDefault(&deployedSubmarinesExt, deployedSubmarinesExt),
	"clearingModeOpenExt":         extDefault(&clearingModeOpenExt, clearingModeOpenExt),
	"juusPostExt":                 extDefault(&juusPostExt, juusPostExt),
	"juusTopicExt":                extDefault(&juusTopicExt, juusTopicExt),
	"juusPictureExt":              extDefault(&juusPictureExt, juusPictureExt),
	"juusTextsExt":                extDefault(&juusTextsExt, juusTextsExt),
	"oldEventBossLoopExt":         extDefault(&oldEventBossLoopExt, oldEventBossLoopExt),
	"oldEventBossForceLoopExt":    extDefault(&oldEventBossForceLoopExt, oldEventBossForceLoopExt),
	"refillWaveExt":               extDefault(&refillWaveExt, refillWaveExt),
	"allStarsExt":                 extDefault(&allStarsExt, allStarsExt),
	"collabClearsExt":             extDefault(&collabClearsExt, collabClearsExt),
	"coreCapLiftedExt":            extDefault(&coreCapLiftedExt, coreCapLiftedExt),
	"mapQuotaCountsExt":           extDefault(&mapQuotaCountsExt, mapQuotaCountsExt),
	"mapQuotasLiftedExt":          extDefault(&mapQuotasLiftedExt, mapQuotasLiftedExt),
	"pageShipKeptExt":             extDefault(&pageShipKeptExt, pageShipKeptExt),
	"enemyShipChanceExt":          extDefault(&enemyShipChanceExt, enemyShipChanceExt),
	"transportDrawnExt":           extDefault(&transportDrawnExt, transportDrawnExt),
	"enemyShipPickExt":            extDefault(&enemyShipPickExt, enemyShipPickExt),
	"mapBoxExt":                   extDefault(&mapBoxExt, mapBoxExt),
	"mapBoxDropsExt":              extDefault(&mapBoxDropsExt, mapBoxDropsExt),
	"enemyAirStrikeDamageExt":     extDefault(&enemyAirStrikeDamageExt, enemyAirStrikeDamageExt),
	"missileDamageExt":            extDefault(&missileDamageExt, missileDamageExt),
	"enemyItemDropsExt":           extDefault(&enemyItemDropsExt, enemyItemDropsExt),
	"bossCoresExt":                extDefault(&bossCoresExt, bossCoresExt),
	"bossItemDrawsExt":            extDefault(&bossItemDrawsExt, bossItemDrawsExt),
	"enhanceGainExt":              extDefault(&enhanceGainExt, enhanceGainExt),
	"enhanceReplyExt":             extDefault(&enhanceReplyExt, enhanceReplyExt),
	"framePointsExt":              extDefault(&framePointsExt, framePointsExt),
	"battleEventPTExt":            extDefault(&battleEventPTExt, battleEventPTExt),
	"frontierBubbleIngotsExt":     extDefault(&frontierBubbleIngotsExt, frontierBubbleIngotsExt),
	"townCollectOnUpgradeExt":     extDefault(&townCollectOnUpgradeExt, townCollectOnUpgradeExt),
	"townBubbleCoinsExt":          extDefault(&townBubbleCoinsExt, townBubbleCoinsExt),
	"guildMissionDoneExt":         extDefault(&guildMissionDoneExt, guildMissionDoneExt),
	"handbookPageRewardsExt":      extDefault(&handbookPageRewardsExt, handbookPageRewardsExt),
	"handbookTaskRewardsExt":      extDefault(&handbookTaskRewardsExt, handbookTaskRewardsExt),
	"mallStaffAttrsExt":           extDefault(&mallStaffAttrsExt, mallStaffAttrsExt),
	"passPtEveryPurchaseExt":      extDefault(&passPtEveryPurchaseExt, passPtEveryPurchaseExt),
	"randomSkinPoolExt":           extDefault(&randomSkinPoolExt, randomSkinPoolExt),
	"activityStateExt":            extDefault(&activityStateExt, activityStateExt),
	"pageStopTimeExt":             extDefault(&pageStopTimeExt, pageStopTimeExt),
	"pageTaskClaimedExt":          extDefault(&pageTaskClaimedExt, pageTaskClaimedExt),
	"chargeExt":                   extDefault(&chargeExt, chargeExt),
	"giftSoldOutOfTimeExt":        extDefault(&giftSoldOutOfTimeExt, giftSoldOutOfTimeExt),
	"loadExtrasExt":               extDefault(&loadExtrasExt, loadExtrasExt),
	"serverStartExt":              extDefault(&serverStartExt, serverStartExt),
	"loginExt":                    extDefault(&loginExt, loginExt),
	"chatCommandExt":              extDefault(&chatCommandExt, chatCommandExt),
	"loginResourcesExt":           extDefault(&loginResourcesExt, loginResourcesExt),
	"storiesSeenExt":              extDefault(&storiesSeenExt, storiesSeenExt),
	"manualStepDoneExt":           extDefault(&manualStepDoneExt, manualStepDoneExt),
	"taskStarsCountExt":           extDefault(&taskStarsCountExt, taskStarsCountExt),
	"taskLimitBreaksCountExt":     extDefault(&taskLimitBreaksCountExt, taskLimitBreaksCountExt),
	"randomDailyPerDayExt":        extDefault(&randomDailyPerDayExt, randomDailyPerDayExt),
	"redPacketExtrasExt":          extDefault(&redPacketExtrasExt, redPacketExtrasExt),
	"buildRatesExt":               extDefault(&buildRatesExt, buildRatesExt),
	"lessonBooksReadExt":          extDefault(&lessonBooksReadExt, lessonBooksReadExt),
	"singleEventsPerDayExt":       extDefault(&singleEventsPerDayExt, singleEventsPerDayExt),
	"dailiesClaimedExt":           extDefault(&dailiesClaimedExt, dailiesClaimedExt),
	"catchupActivityUnitsExt":     extDefault(&catchupActivityUnitsExt, catchupActivityUnitsExt),
	"noWorldReinforcementsExt":    extDefault(&noWorldReinforcementsExt, noWorldReinforcementsExt),
	"noWorldTrapsExt":             extDefault(&noWorldTrapsExt, noWorldTrapsExt),
	"zumaDropsExt":                extDefault(&zumaDropsExt, zumaDropsExt),
	"bannerFeaturedExt":           extDefault(&bannerFeaturedExt, bannerFeaturedExt),
	"mapEventsExt":                extDefault(&mapEventsExt, mapEventsExt),
	"newShipLockExt":              extDefault(&newShipLockExt, newShipLockExt),
	"chargeListExt":               extDefault(&chargeListExt, chargeListExt),
}

// official leaves, while the test lasts, every extension point at its
// default value: the engine alone, with nothing registered on top.
func official(t *testing.T) {
	t.Helper()
	for _, change := range extDefaults {
		t.Cleanup(change())
	}
}

// TestEngine_Ext_AllWithItsDefault: each extension point motor_ext.go
// declares is in extDefaults, and there is none extra.
func TestEngine_Ext_AllWithItsDefault(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "motor_ext.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			for _, name := range spec.(*ast.ValueSpec).Names {
				declared[name.Name] = true
			}
		}
	}
	if len(declared) == 0 {
		t.Fatal("motor_ext.go declares no extension point")
	}
	var missing, extra []string
	for name := range declared {
		if _, ok := extDefaults[name]; !ok {
			missing = append(missing, name)
		}
	}
	for name := range extDefaults {
		if !declared[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("extDefaults: missing %v, extra %v", missing, extra)
	}
}
