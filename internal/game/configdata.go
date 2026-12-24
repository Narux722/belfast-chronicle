package game

// motor: the notice of a server folder of an earlier version uses fmt and logger
import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// loadGameData reads every config table the handlers use, once at startup:
// as is (gamedata.Load) or into what the handlers index (ships, construction,
// the campaign, tasks...).
func loadGameData() error {
	// motor: the load keeps each table it reads; the large ones go when it
	// is over (gamedata/memo.go)
	defer gamedata.Trim()
	if missing := gamedata.MissingServerContent(); len(missing) > 0 { // motor: a server folder of an earlier version (gamedata/serverdata.go)
		logger.WithFields("Data").Warn(fmt.Sprintf("%s lacks %s, which this version brings: the folder is of an earlier one. Stages, pages and rewards that need them will be incomplete. Replace the whole data folder with this version's and put back only your own files.",
			filepath.Dir(gamedata.ServerFilePath(missing[0])), strings.Join(missing, ", "))) // motor: idem
	} // motor: idem
	return loadExtrasExt(gamedata.LoadAll( // motor: an extension point (motor_ext.go)
		loadShipData,
		gamedata.Load("equip_upgrade_data", &equipTransforms),
		loadBuildExchange,
		loadSkinData,
		loadEquipSkinData,
		loadChapterData,
		loadChapterAutoData,
		loadExperienceData,
		loadSignInData,
		loadTaskData,
		loadDailyMissions, // motor: the daily missions handed out again each day (dailyreset.go)
		loadJuusData,
		loadLimitChallengeData,
		loadWorldBossData,
		loadArenaShop,
		loadArenaRanks,
		loadCommissionData,
		loadMedalShop,
		loadShopData,
		loadItemData,
		loadSpWeaponData,
		loadEducateData,
		loadNewEducateData,
		loadApartmentData,
		loadIslandLifeData,
		loadNewCommander,
		loadStarterFurniture,
		loadDormData,
		loadMailData,
		loadDiscussionData,
		loadCollectionData,
		loadMetaTacticsData,
		loadSkillClassData,
		loadFleetTechData,
		loadResearchData,
		loadCryptolaliaData,
		loadLoveLetterData,
		loadMonthShops,
		loadResourceFields,
		loadMeowfficerData,
		loadMeowfficerManageData,
		loadMeowfficerTalentData,
		loadMeowfficerBattleData,
		loadDailyLevels,
		loadChallengeData,
		loadDockyardData,
		loadTransformData,
		loadGuildData,
		loadWorldData,
		loadWorldOpData,
		loadWorldPortData,
		loadWorldItemData,
		loadWorldTaskData,
		loadWorldSirenData,
		loadPhantomQuestData,
		loadBlueprintData,
		loadRemasterData,
		loadPermanentData,
		loadRerunData,
		loadRefluxData,
		loadColoringData,
		loadDailyGames, // motor: the prizes of the games of one a day (dailygames.go)
		loadNewServerShopData,
		loadAppreciationData,
		loadCgIllustrationData, // motor: the CG illustrations of clients from 9.4.85 on (cgillustrations.go)
		loadStartIntimacies,    // motor: the ships obtained above 50.00 affinity (shipintimacy.go)
		loadAttireData,
		loadVoteData,
		gamedata.Load("survey_data_template", &surveys),
		loadExchangeCodes,
		loadGameRoomData,
		loadMiniGameData,
		loadAtelierData,
		loadCityRebuildData,
		loadFeastData,
		loadActivityBossData,
		loadIslandData,
		loadAuctionData,
		loadPlayRoomData,
		loadApartmentInsData,
	))
}
