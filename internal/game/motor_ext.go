package game

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// Extension points of the game server: what a build changes without touching
// the engine's code, each one with the official behavior as its default.

// The game's waits a build may shorten (timerExt), by kind.
const (
	timerBuild            = "build"              // construction (build.go)
	timerLesson           = "lesson"             // Tactical Class lessons (skillclasses.go)
	timerResearch         = "research"           // Research Academy projects and queue (technology.go)
	timerBlueprint        = "blueprint"          // research ships' (PR/DR) task delays (blueprintresearch.go)
	timerBlueprintCold    = "blueprint_cooldown" // the Dev. Dock's 24 h between two researches
	timerFleetTech        = "fleet_tech"         // Fleet Technology levels (fleettech.go)
	timerCommission       = "commission"         // commissions (commissions_run.go)
	timerMeowfficerBox    = "meowfficer_box"     // cat boxes (meowfficers.go)
	timerAcademyField     = "academy_field"      // oil field, merchant, lecture hall upgrades (shopping.go)
	timerHandover         = "handover"           // campaign Operational Handover sorties (chapterauto.go)
	timerWorldHandover    = "world_handover"     // Operation Siren delegated sectors (worldauto.go)
	timerWorldBossAuto    = "world_boss_auto"    // Dossier auto-deploy (worldbossbattle.go)
	timerGuildMission     = "guild_mission"      // guild operation missions (guildevents.go)
	timerIslandPlant      = "island_plant"       // island fields sown by hand (island_production_collect.go)
	timerIslandGather     = "island_gather"      // island gathering nodes growing back (island_production_collect.go)
	timerIslandDelegation = "island_delegation"  // island delegations and technologies (island_production_ship.go)
	timerIslandRestaurant = "island_restaurant"  // island restaurant openings (island_order_manage.go)
	timerIslandOrder      = "island_order"       // the next island order's arrival (island_order.go)
	timerIslandShipOrder  = "island_ship_order"  // island transport ships sailing (island_order_ship.go)
	timerPlayRoomBots     = "playroom_bots"      // the wait before bots fill a play room table (playroom.go)
)

// timerExt is how long a wait of a kind lasts, in seconds (default: as long
// as the client's tables say).
var timerExt = func(kind string, seconds int64) int64 { return seconds }

// waitTime64, waitTime and waitDuration are a wait through timerExt.
func waitTime64(kind string, seconds int64) int64 { return timerExt(kind, seconds) }

func waitTime(kind string, seconds uint32) uint32 {
	return uint32(timerExt(kind, int64(seconds)))
}

// waitDuration rounds a wait up to the second for timerExt; never longer than d.
func waitDuration(kind string, d time.Duration) time.Duration {
	if d <= time.Second {
		return d
	}
	seconds := int64((d + time.Second - 1) / time.Second)
	return min(time.Duration(timerExt(kind, seconds))*time.Second, d)
}

// quickFinishLateExt answers a Quick Finisher request whose builds had all
// finished already, given how many of its positions were builds (default:
// refused).
var quickFinishLateExt = func(picked int) error { return errRefused }

// startCommissionReplyExt sends CS_13003's reply (default: the reply alone).
var startCommissionReplyExt = func(game *Game, client *connection.Client, reply *protobuf.SC_13004, err error, req *protobuf.CS_13003) error {
	return client.Send(reply)
}

// fleetTechReplyExt sends CS_64001's reply (default: the reply alone).
var fleetTechReplyExt = func(game *Game, client *connection.Client, reply *protobuf.SC_64002, err error) error {
	return client.Send(reply)
}

// fleetTechRefusalExt may answer a refused CS_64003 itself, telling whether
// it did (default: no, the refusal is sent).
var fleetTechRefusalExt = func(game *Game, client *connection.Client, err error) (bool, error) {
	return false, nil
}

// guildOperationStartedExt runs after a commander's client got the answer to
// starting its guild's operation (default: nothing).
var guildOperationStartedExt = func(game *Game, client *connection.Client) {}

// guildDispatchedExt runs after a member's fleet went to a mission of the
// operation, in the same transaction (default: nothing).
var guildDispatchedExt = func(tx *Tx, state *guildOperationState, mission *db.GuildOperationMission, now time.Time) error {
	return nil
}

// guildBossUpExt runs when a member's client learns that the operation's boss
// is up, after its reply (default: nothing).
var guildBossUpExt = func(game *Game, client *connection.Client) {}

// guildMissionSpeedExt is a guild mission's work speed (default: as the
// fleets' efficiency gives it).
var guildMissionSpeedExt = func(event guildBaseEventConfig, speed float64) float64 { return speed }

// loginTimersExt runs on the commander's running timers at login, before
// the login packets read them (default: nothing).
var loginTimersExt = func(game *Game, ctx context.Context, commanderID uint32) error { return nil }

// shoppingReplyExt runs after CS_16001's reply was sent (default: nothing).
var shoppingReplyExt = func(game *Game, client *connection.Client, id uint32, err error) error { return nil }

// metaBattleExpExt gives the META ships of a won battle Tactical Research EXP,
// adding the skills it raised to updates (default: none).
var metaBattleExpExt = func(tx *Tx, updates *[]*protobuf.SKILL_INFO, ships []db.Ship) error {
	return nil
}

// pushMetaSkillsExt tells the client the META skills a battle raised, after
// the reply (default: nothing to tell).
var pushMetaSkillsExt = func(client *connection.Client, updates []*protobuf.SKILL_INFO) error {
	return nil
}

// metaSwitchesPerDayExt is how many times a day a META ship's Tactical
// Research skill can be changed (default: the official one).
var metaSwitchesPerDayExt = func() uint32 {
	return metaSwitchesPerDay
}

// metaBookExpExt is the EXP a META skill book gives (default: its own).
var metaBookExpExt = func(base uint32) uint32 {
	return base
}

// bossInfoExt is a META boss's info as the client gets it (default: as is).
var bossInfoExt = func(info *protobuf.WORLDBOSS_INFO_P34) *protobuf.WORLDBOSS_INFO_P34 {
	return info
}

// bossInfiniteSummonsExt tells whether summoning a META boss spends nothing
// (default: no).
var bossInfiniteSummonsExt = func() bool {
	return false
}

// fillSummonsExt may fill a commander's summon points before the boss is shown
// (default: nothing).
var fillSummonsExt = func(ctx context.Context, queries *db.Queries, boss *worldBoss) error {
	return nil
}

// selfBossInfoExt is the commander's own boss in the boss screen (default: its
// info).
var selfBossInfoExt = func(ctx context.Context, queries *db.Queries, boss *worldBoss) (*protobuf.WORLDBOSS_INFO_P34, error) {
	return boss.info(), nil
}

// summonsToSpendExt are the summon points a summon finds (default: the
// commander's).
var summonsToSpendExt = func(pt uint32, ticket worldBossTicket) uint32 {
	return pt
}

// clearBossRanksExt runs when a boss is summoned or ends (default: nothing).
var clearBossRanksExt = func(ctx context.Context, queries *db.Queries, commanderID uint32) error {
	return nil
}

// bossRankListExt is a boss's damage ranking (default: as the server keeps it).
var bossRankListExt = func(ctx context.Context, queries *db.Queries, commanderID uint32, list []*protobuf.WORLDBOSS_RANK_P34) ([]*protobuf.WORLDBOSS_RANK_P34, error) {
	return list, nil
}

// supportCooldownExt is how long a support request lasts, in seconds
// (default: joint_boss_world_time).
var supportCooldownExt = func() uint32 {
	return worldBossSupportTime
}

// bossSupportExt is what a support request brings: the boss as it is after it
// and an attack to tell (default: the boss, no attack).
var bossSupportExt = func(ctx context.Context, queries *db.Queries, boss *worldBoss) (*protobuf.WORLDBOSS_INFO_P34, *protobuf.SC_34508, error) {
	return boss.info(), nil, nil
}

// pushBossAttackExt tells the client an attack on its boss, after the reply
// (default: none to tell).
var pushBossAttackExt = func(client *connection.Client, attacked *protobuf.SC_34508, err error) error {
	return err
}

// bossSyncPtExt are the Sync Points a boss kill gives (default: the table's).
var bossSyncPtExt = func(level uint32) uint32 {
	return worldBossKillPt(level)
}

// rankCountsExt runs on the boss list before it is sent (default: nothing).
var rankCountsExt = func(ctx context.Context, queries *db.Queries, commanderID uint32, list []*protobuf.WORLDBOSS_SIMPLE) error {
	return nil
}

// bossFormationExt may answer a boss formation request itself, telling
// whether it did (default: no).
var bossFormationExt = func(game *Game, ctx context.Context, client *connection.Client, req *protobuf.CS_34519) (bool, error) {
	return false, nil
}

// bossFreeOilExt tells whether META boss battles spend no oil (default: no).
var bossFreeOilExt = func() bool {
	return false
}

// afterMetaBattleExt runs after a META boss battle's transaction work, with its
// error (default: the error as it is).
var afterMetaBattleExt = func(tx *Tx, updates *[]*protobuf.SKILL_INFO, ships []uint32, now time.Time, err error) error {
	return err
}

// autoBattleOilExt are a boss auto-battle's battles and oil (default: as the
// tables give them).
var autoBattleOilExt = func(battles, oil uint32) (uint32, uint32) {
	return battles, oil
}

// bossSeasonExt is the season's boss, given the open one (default: the open
// one).
var bossSeasonExt = func(now time.Time, open uint32) uint32 {
	return open
}

// guildExtraMembersExt is how many members a guild has besides its commanders
// (default: none).
var guildExtraMembersExt = func(guildID uint32) uint32 {
	return 0
}

// guildExtraMemberInfoExt are the members a guild lists besides its
// commanders (default: none).
var guildExtraMemberInfoExt = func(guildID uint32, now time.Time) []*protobuf.MEMBER_INFO {
	return nil
}

// guildClientSeenExt runs when a commander's client has its guild, sent by the
// server, or is about to: it is founding it (default: nothing).
var guildClientSeenExt = func(client *connection.Client) {

}

// guildFoundedExt runs after a commander's client got the answer to founding
// its guild (default: nothing).
var guildFoundedExt = func(game *Game, client *connection.Client) {

}

// guildChatExt may answer a guild chat request itself, telling whether it did
// (default: no).
var guildChatExt = func(game *Game, ctx context.Context, client *connection.Client, guildID, count uint32, reply *protobuf.SC_60101) (bool, error) {
	return false, nil
}

// guildSetDutyExt may answer a duty change itself, telling whether it did
// (default: no).
var guildSetDutyExt = func(game *Game, client *connection.Client, req *protobuf.CS_60012) (bool, error) {
	return false, nil
}

// guildFireExt may answer a member's removal itself, telling whether it did
// (default: no).
var guildFireExt = func(game *Game, client *connection.Client, req *protobuf.CS_60014) (bool, error) {
	return false, nil
}

// guildListExt may add guilds to the join page's list, which holds up to
// room more (default: none).
var guildListExt = func(list []*protobuf.GUILD_SIMPLE_INFO, room int) []*protobuf.GUILD_SIMPLE_INFO {
	return list
}

// guildSearchExt may add the guilds a search of the join page finds that are
// not in the database: id is the id searched for (0 when the search is by
// name), keyword the text (default: none).
var guildSearchExt = func(id uint32, keyword string) []*protobuf.GUILD_SIMPLE_INFO {
	return nil
}

// guildApplyExt may answer an application to a guild that is not in the
// database, telling whether it did (default: no).
var guildApplyExt = func(game *Game, client *connection.Client, req *protobuf.CS_60005) (bool, error) {
	return false, nil
}

// guildAssaultFleetsExt may add to the guild's assault ships those of members
// that are no commanders (default: none).
var guildAssaultFleetsExt = func(guildID uint32) []*protobuf.TEAM_CHUNK {
	return nil
}

// guildSupportShipExt is an assault ship of a member that is no commander, as
// the boss battle borrows it, nil when it isn't one (default: none).
var guildSupportShipExt = func(guildID, ownerID, shipID uint32) *protobuf.SHIPINFO {
	return nil
}

// guildRecommendedExt are the recommended ones among the assault ships of
// members that are no commanders (default: none).
var guildRecommendedExt = func(ctx context.Context, queries *db.Queries, guildID uint32) ([]*protobuf.TEAM_CELL, error) {
	return nil, nil
}

// guildRecommendExt may recommend such a ship, or stop recommending it,
// telling whether it is one (default: no).
var guildRecommendExt = func(tx *Tx, guildID, ownerID, shipID uint32, recommend bool) (bool, error) {
	return false, nil
}

// otherIslandExt is the island of a player who isn't a commander (default:
// none).
var otherIslandExt = func(tx *Tx, id uint32) (*islandState, error) { return nil, nil }

// saveOtherIslandExt stores what the asking commander changed in such an
// island, telling whether it did (default: no).
var saveOtherIslandExt = func(tx *Tx, state *islandState) (bool, error) { return false, nil }

// friendRequestExt may answer a friend request itself, telling whether it did
// (default: no).
var friendRequestExt = func(game *Game, client *connection.Client, req *protobuf.CS_50003) (bool, error) {
	return false, nil
}

// blockPlayerExt may put a player who isn't a commander on the asking
// commander's blacklist or take it off, telling whether it did (default: no).
var blockPlayerExt = func(tx *Tx, id uint32, blocked bool) (bool, error) { return false, nil }

// blacklistExt are the players who aren't commanders on a commander's
// blacklist (default: none).
var blacklistExt = func(ctx context.Context, queries *db.Queries, commanderID uint32) ([]*protobuf.PLAYER_INFO_P50, error) {
	return nil, nil
}

// otherPlayersExt are the players among ids who aren't commanders (default:
// none).
var otherPlayersExt = func(ids []uint32, now time.Time) []*protobuf.FRIEND_INFO { return nil }

// searchPlayerExt answers a player search (default: the official handler).
var searchPlayerExt = (*Game).handleSearchPlayer

// The shops whose refresh period a build may change, by name.
const (
	refreshStreet   = "street"
	refreshMerit    = "merit"
	refreshGuild    = "guild"
	refreshMedal    = "medal"
	refreshMiniGame = "minigame"
	refreshSiren    = "siren"
	refreshMonth    = "month"
	refreshOil      = "oil"
	refreshPacks    = "packs"
)

// shopPeriodEndExt may set when a shop's current stock ends, telling whether
// it did (default: no, the official period).
var shopPeriodEndExt = func(shop string, now time.Time) (time.Time, bool) {
	return time.Time{}, false
}

// shopPeriodStartExt may set when a shop's current stock began, telling
// whether it did (default: no, the official period).
var shopPeriodStartExt = func(shop string, now time.Time) (time.Time, bool) {
	return time.Time{}, false
}

// monthShopKeyExt may set the monthly shops' period key, telling whether it
// did (default: no, the calendar month).
var monthShopKeyExt = func(now time.Time) (uint32, bool) {
	return 0, false
}

// groupResetAtExt may set when a pack group's purchases start over, telling
// whether it did (default: no, the official period).
var groupResetAtExt = func(groupType uint32, now time.Time) (int64, bool) {
	return 0, false
}

// shopPurchasesExt may give the purchases that count for the shops' limits,
// telling whether it did (default: no, the official count).
var shopPurchasesExt = func(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (map[uint32]uint32, bool, error) {
	return nil, false, nil
}

// shopGroupPurchasesExt may give the purchases that count for the pack
// groups' limits, telling whether it did (default: no).
var shopGroupPurchasesExt = func(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time) (map[uint32]uint32, bool, error) {
	return nil, false, nil
}

// oilRowBuyableExt tells whether an oil row past the day's purchases can
// still be bought (default: no).
var oilRowBuyableExt = func(goods shopGoods, bought uint32) bool {
	return false
}

// portRotationExt is the Operation Siren port shops' stock period (default:
// the official one).
var portRotationExt = func(now, start, end time.Time) (time.Time, time.Time) {
	return start, end
}

// portBoughtExt are the port shop rows bought in the current stock (default:
// as stored).
var portBoughtExt = func(bought []uint32) []uint32 {
	return bought
}

// researchUnlimitedRefreshExt tells whether the Research Academy's projects
// can be refreshed more than once a day (default: no).
var researchUnlimitedRefreshExt = func() bool {
	return false
}

// researchConditionsDoneExt tells whether a project's condition task counts as
// done (default: no, it has to be done).
var researchConditionsDoneExt = func() bool {
	return false
}

// researchFocusOffersExt is how many of a refresh's offers come from the
// focused series (default: the official three).
var researchFocusOffersExt = func() int {
	return researchFocusOffers
}

// researchConsumeExt is what starting a project costs (default: its row's).
var researchConsumeExt = func(consume [][]uint32) [][]uint32 {
	return consume
}

// researchCatchupCapExt is a catch-up's cap (default: its row's).
var researchCatchupCapExt = func(base uint32) uint32 {
	return base
}

// researchCatchupUnitsExt are the catch-up units a project gives (default:
// one every two hours of it).
var researchCatchupUnitsExt = func(base uint32) uint32 {
	return base
}

// researchShuffleExt orders the candidate projects before the offers are
// taken from the front (default: a uniform shuffle).
var researchShuffleExt = func(ids []uint32) {
	rand.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
}

// researchDropsExt is what a finished project gives (default: its drops).
var researchDropsExt = func(config researchConfig, drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	return drops
}

// researchRefreshReplyExt sends CS_63007's reply (default: the reply alone).
var researchRefreshReplyExt = func(game *Game, client *connection.Client, reply *protobuf.SC_63008, err error) error {
	return client.Send(reply)
}

// blueprintNoCooldownExt tells whether the Dev. Dock lets a research start
// before its 24 hours since the last one (default: no).
var blueprintNoCooldownExt = func() bool {
	return false
}

// blueprintStartExt is when a starting research counts as started (default:
// the official start).
var blueprintStartExt = func(config blueprintConfig, start int64, now time.Time) int64 {
	return start
}

// blueprintStartedExt runs when a research starts, after the official
// cooldown is set (default: nothing more).
var blueprintStartedExt = func(tx *Tx, config blueprintConfig, start int64, state *db.CommanderBlueprintState, now time.Time) error {
	return nil
}

// blueprintStartReplyExt sends CS_63200's reply (default: the reply alone).
var blueprintStartReplyExt = func(game *Game, client *connection.Client, reply *protobuf.SC_63201, err error, now time.Time) error {
	return client.Send(reply)
}

// researchTaskProgressExt is a research ship task's progress (default: as
// counted).
var researchTaskProgressExt = func(id, progress uint32) uint32 {
	return progress
}

// blueprintTaskTriggeredExt is a research task the client triggered, as it
// is answered (default: as accepted).
var blueprintTaskTriggeredExt = func(tx *Tx, task *protobuf.TASK_ADD, now time.Time) (*protobuf.TASK_ADD, error) {
	return task, nil
}

// blueprintTasksAtLoginExt runs on the research tasks at login, after their
// progress is brought up to date (default: nothing).
var blueprintTasksAtLoginExt = func(ctx context.Context, queries *db.Queries, commanderID uint32) error {
	return nil
}

// archiveStarExt is the star an Archive entry shows for Fleet Tech (default:
// the owned ship's).
var archiveStarExt = func(group db.CommanderShipGroup, star uint32) uint32 {
	return star
}

// researchTaskClaimedExt may answer a claim of a research task itself,
// telling whether it did (default: no).
var researchTaskClaimedExt = func(client *connection.Client, id uint32, claim taskClaimed, claimable bool) (bool, error) {
	return false, nil
}

// dailyRaidDropsExt is what a Daily Raid battle gives (default: its drops).
var dailyRaidDropsExt = func(stage *dailyStage, drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	return drops
}

// dailyRaidsAllDailyExt tells whether every raid's attempts start again each
// day (default: no, each by its own period).
var dailyRaidsAllDailyExt = func() bool {
	return false
}

// dailyRaidsAllDaysExt tells whether every raid is open every day (default:
// no, by its weekdays).
var dailyRaidsAllDaysExt = func() bool {
	return false
}

// dailyRaidCountsExt are the raids' attempts the client gets (default: as
// counted).
var dailyRaidCountsExt = func(list []*protobuf.EXPEDITION_DAILY_COUNT, counts map[uint32]uint32) []*protobuf.EXPEDITION_DAILY_COUNT {
	return list
}

// dailyRaidLimitExt is a raid's attempts a period (default: its limit_time).
var dailyRaidLimitExt = func(level *dailyLevel) uint32 {
	return level.limit
}

// dailyRaidReplyExt sends a raid battle's or Quick Battle's reply (default:
// the reply alone).
var dailyRaidReplyExt = func(game *Game, client *connection.Client, reply proto.Message, now time.Time) error {
	return client.Send(reply)
}

// dailyQuickSystemExt tells whether a Quick Battle of a system other than
// SYSTEM_ROUTINE is taken (default: no, the client sends only that one).
var dailyQuickSystemExt = func(system uint32) bool {
	return false
}

// dailyQuickRewardsExt are a Quick Battle's rewards as the client gets them
// (default: one per attempt).
var dailyQuickRewardsExt = func(list []*protobuf.QUICK_REWARD) []*protobuf.QUICK_REWARD {
	return list
}

// monopolyRollStartExt is when a Monopoly board's rolls start counting
// (default: as stored).
var monopolyRollStartExt = func(board, start uint32, now time.Time) uint32 {
	return start
}

// monopolyUsedRollsExt are a Monopoly board's rolls used (default: as
// stored).
var monopolyUsedRollsExt = func(s monopolyState, config activityConfig, now time.Time) uint32 {
	return s.Data1List[monopolyUsedRolls]
}

// monopolyLapDropsExt is what passing a Monopoly board's start gives (default:
// nothing the client doesn't give itself).
var monopolyLapDropsExt = func(board, lap uint32) []*protobuf.DROPINFO {
	return nil
}

// monopolyCellEventExt is the event a Monopoly cell holds (default: none).
var monopolyCellEventExt = func(board uint32, icon string) uint32 {
	return 0
}

// monopolyRollExt may set a Monopoly roll, telling whether it did (default:
// no, the official roll).
var monopolyRollExt = func() (uint32, bool) {
	return 0, false
}

// monopolyDropsExt is what a Monopoly server drop id gives (default: nothing).
var monopolyDropsExt = func(drop uint32) []*protobuf.DROPINFO {
	return nil
}

// miniGameVoucherPageExt is the UR exchange page (activity type 115) whose
// vouchers a minigame hub's rounds give, 0 for none; listed is the page that
// names one of its games, 0 when none does (default: that page, while it's
// open).
var miniGameVoucherPageExt = func(hub miniGameHubConfig, listed uint32, now time.Time) uint32 {
	if _, open := openActivity(listed, now); !open {
		return 0
	}
	return listed
}

// streetStockExt is a commander's general shop stock at now after flashes
// manual refreshes, [shop_template id, discount] (default: the running street
// activities' goods and the official draw).
var streetStockExt = func(commanderID, flashes uint32, now time.Time) [][2]uint32 {
	return streetGoodsAt(commanderID, flashes, now)
}

// streetPurchaseLimitExt is how many times each general shop good can be
// bought between two refreshes (default: once).
var streetPurchaseLimitExt = func() uint32 {
	return 1
}

// rivalExtra is what a build adds to an exercise rival in the panel (default:
// nothing, every rival is a commander).
type rivalExtra struct {
	Bot      bool   `json:"bot,omitempty"`
	Tier     string `json:"tier,omitempty"`
	IconShip uint32 `json:"-"`
	IconSkin uint32 `json:"-"`
}

// rivalExtraExt is a rival's rivalExtra (default: empty).
var rivalExtraExt = func(id uint32) rivalExtra { return rivalExtra{} }

// standingNotCommanderExt tells whether an exercise standing is not a
// commander's, and so has no collection to rank (default: they all are).
var standingNotCommanderExt = func(id uint32) bool { return false }

// exerciseStandingsExt are the season's standings, best first (default: the
// commanders as stored).
var exerciseStandingsExt = func(rows []db.ListExerciseStandingsRow, err error) (exerciseStandings, error) {
	return exerciseStandings(rows), err
}

// exerciseTargetExt may give the rival info of a standing that is not a
// commander, telling whether it did (default: no).
var exerciseTargetExt = func(standings exerciseStandings, id uint32) (*protobuf.TARGETINFO, uint32, bool) {
	return nil, 0, false
}

// exerciseRivalPoolExt is how many standings around the commander the rivals
// are drawn from (default: twice the rivals).
var exerciseRivalPoolExt = func() int {
	return 2 * exerciseRivals
}

// exerciseDuelExt is the season score an exercise the commander just fought
// adds: state is its exercise state with the attempt spent, gain what the
// formula gives a win (0 for a defeat) (default: gain).
var exerciseDuelExt = func(tx *Tx, state db.CommanderExercise, win bool, gain uint32, now time.Time) (uint32, error) {
	return gain, nil
}

// exerciseInfoSentExt runs after a commander was sent its exercise season
// (default: nothing). The client asks for it once, at login.
var exerciseInfoSentExt = func(game *Game, client *connection.Client, sent *protobuf.SC_18002) {}

// exerciseArenaRankExt may give the ranking row of a standing that is not a
// commander, telling whether it did (default: no).
var exerciseArenaRankExt = func(row db.ListExerciseStandingsRow) (*protobuf.ARENARANK, bool) {
	return nil, false
}

// worldLootExt is an Operation Siren loot table as it is rolled (default: as
// the tables give it).
var worldLootExt = func(loot []worldLoot) []worldLoot {
	return loot
}

// worldBattleDropsExt is what an Operation Siren battle gives (default: its
// drops).
var worldBattleDropsExt = func(rng *rand.Rand, drops []*protobuf.DROPINFO, m *worldMap, enemy, difficulty uint32) []*protobuf.DROPINFO {
	return drops
}

// worldBossDropsExt is what an Operation Siren boss's phases give (default:
// their drops).
var worldBossDropsExt = func(rng *rand.Rand, phases []*protobuf.HPDROPINFO, difficulty uint32) []*protobuf.HPDROPINFO {
	return phases
}

// worldEventDropsExt is what an Operation Siren event gives (default: its
// drops).
var worldEventDropsExt = func(rng *rand.Rand, drops []*protobuf.DROPINFO, drop, difficulty uint32) []*protobuf.DROPINFO {
	return drops
}

// worldSearchDropsExt is what a salvage search gives (default: its drops).
var worldSearchDropsExt = func(rng *rand.Rand, drops []*protobuf.DROPINFO, nodes []uint32, difficulty uint32) []*protobuf.DROPINFO {
	return drops
}

// worldSectorDropsExt is what a delegated sector gives (default: its drops).
var worldSectorDropsExt = func(rng *rand.Rand, drops []*protobuf.DROPINFO, hazard uint32) []*protobuf.DROPINFO {
	return drops
}

// otherBossAssistsExt are the day's assists on other commanders' META bosses
// the boss screen shows (default: none: there are no other players here).
var otherBossAssistsExt = func(ctx context.Context, queries *db.Queries, commanderID uint32) uint32 {
	return 0
}

// otherBossesPushExt tells the client other commanders' bosses after the
// boss screen's reply (default: none to tell).
var otherBossesPushExt = func(game *Game, ctx context.Context, client *connection.Client, err error) error {
	return err
}

// otherBossRankExt may answer the ranking of another commander's boss,
// telling whether it did (default: no).
var otherBossRankExt = func(game *Game, ctx context.Context, client *connection.Client, id uint32) (bool, error) {
	return false, nil
}

// otherBossCheckExt may answer the check of another commander's boss,
// telling whether it did (default: no).
var otherBossCheckExt = func(ctx context.Context, queries *db.Queries, client *connection.Client, id uint32) (bool, error) {
	return false, nil
}

// otherBossListExt may add other commanders' bosses to the boss list
// (default: nothing).
var otherBossListExt = func(ctx context.Context, queries *db.Queries, commanderID uint32, ids []uint32, list *[]*protobuf.WORLDBOSS_SIMPLE) error {
	return nil
}

// otherBossBeginExt may begin a battle on another commander's boss, telling
// whether it did (default: no).
var otherBossBeginExt = func(game *Game, client *connection.Client, req *protobuf.CS_40001) (bool, error) {
	return false, nil
}

// otherBossFinishExt may finish a battle on another commander's boss,
// telling whether it did (default: no).
var otherBossFinishExt = func(game *Game, client *connection.Client, req *protobuf.CS_40003) (bool, error) {
	return false, nil
}

// dormLevelExt is a dorm level's row (default: the client's table).
var dormLevelExt = func(level uint32, row dormConfig) dormConfig {
	return row
}

// dormRulesExt are the dorm's gameset values (default: the client's).
var dormRulesExt = func(rules dormGameset) dormGameset {
	return rules
}

// dormRestTrainsExt tells whether ships on the rest floor train too
// (default: no, only the training floor).
var dormRestTrainsExt = func(floor uint32) bool {
	return false
}

// dormComfortExpExt is the comfort term of a training tick's EXP (default:
// the client's formula, as computed).
var dormComfortExpExt = func(levelExp, comfort uint32, scaled float64) float64 {
	return scaled
}

// dormExtensionExt is a dorm extension's goods and amount (default: as
// bought).
var dormExtensionExt = func(goods shopGoods, amount uint32) (shopGoods, uint32) {
	return goods, amount
}

// dormMealEffectExt is a dorm buff's EXP effect (default: its row's).
var dormMealEffectExt = func(id uint32, effect float64) float64 {
	return effect
}

// guildShopGoodsExt may give the guild shop's whole stock, telling whether it
// did (default: no, the official draw).
var guildShopGoodsExt = func() ([]uint32, bool) {
	return nil, false
}

// guildGoodsLimitExt is how many of a guild shop good can be bought (default:
// its purchase_limit).
var guildGoodsLimitExt = func(goods guildGoodsConfig) uint32 {
	return goods.PurchaseLimit
}

// guildBossDailyLimitExt is how many guild boss battles a member fights a day
// (default: the official count).
var guildBossDailyLimitExt = func() uint32 {
	return guildBossDailyCount
}

// guildBossShownCountExt is the day's guild boss battles the client is told
// (default: the ones fought).
var guildBossShownCountExt = func(done uint32) uint32 {
	return done
}

// guildShownJoinsExt is the month's operation joins the client is told
// (default: the ones made).
var guildShownJoinsExt = func(joins uint32) uint32 {
	return joins
}

// guildJoinsCapExt is how many guild operations a commander joins a month
// (default: the official cap).
var guildJoinsCapExt = func() uint32 {
	return guildJoinsPerMonth
}

// playerBattleExpExt is the commander EXP of a battle from its A-rank EXP,
// base, the cuts by level gap, and what else multiplies it, boost (default:
// the official one, playerBattleExpBase).
var playerBattleExpExt = func(enemyLevel, score uint32, base float64, commanderLevel uint32, gaps levelGaps, boost float64) uint32 {
	return playerBattleExpBase(enemyLevel, score, base, commanderLevel, gaps, boost)
}

// shipExpRateExt multiplies the EXP a battle gives the ships (default: 1).
var shipExpRateExt = func() float64 {
	return 1
}

// skillBookExpExt is the EXP a skill book gives a lesson (default: its own).
var skillBookExpExt = func(exp uint32) uint32 {
	return exp
}

// affinityGainExt is the affinity a ship gains, given the official gain
// (default: as is).
var affinityGainExt = func(gain uint32) uint32 {
	return gain
}

// companionTrustExt is what a boss gives a companion page, given the official
// amount, without the double of its ship (default: the official amount).
var companionTrustExt = func(activity uint32, template *chapterTemplate, expedition uint32, official uint32, now time.Time) uint32 {
	return official
}

// battleFragmentsExt are the page fragments a campaign boss adds (default:
// nothing).
var battleFragmentsExt = func(template *chapterTemplate, boss bool, now time.Time) []*protobuf.DROPINFO {
	return nil
}

// buildTimesExt may add construction times the official sources lack
// (default: nothing).
var buildTimesExt = func(times map[uint32]uint32) error {
	return nil
}

// handoverPastClientExt tells whether a handover sortie the client wouldn't
// count anymore is left out (default: no).
var handoverPastClientExt = func(ticket bool, counted *uint32, num uint32) bool {
	return false
}

// deployedSubmarinesExt are the submarines that count as deployed ships for
// the stars (default: none).
var deployedSubmarinesExt = func(fleets sortieFleets) uint32 {
	return 0
}

// clearingModeOpenExt tells whether a stage not cleared yet can be played in
// Clearing Mode (default: no, the official game wants it at 100 %).
var clearingModeOpenExt = func() bool { return false }

// oldEventBossLoopExt tells whether a stage is played in clearing mode for a
// boss of an old run (default: no).
var oldEventBossLoopExt = func(template *chapterTemplate, now time.Time) bool {
	return false
}

// oldEventBossForceLoopExt may set a sortie's clearing mode at its start
// (default: nothing).
var oldEventBossForceLoopExt = func(template *chapterTemplate, info *protobuf.CURRENTCHAPTERINFO, now time.Time) {

}

// refillWaveExt are the enemies a map brings once every wave is down and the
// boss is still due (default: none).
var refillWaveExt = func(session *chapterSession) []*protobuf.CHAPTERCELLINFO_P13 {
	return nil
}

// allStarsExt tells whether a won sortie meets every star (default: no, each
// by its rule).
var allStarsExt = func(rules [3][2]uint32, counters [3]*uint32) bool {
	return false
}

// collabClearsExt are a collab boss rush sector's clears that count (default:
// the wins).
var collabClearsExt = func(hp, clears uint32) uint32 {
	return clears
}

// coreCapLiftedExt tells whether the monthly Specialized Core cap is lifted
// (default: no).
var coreCapLiftedExt = func() bool {
	return false
}

// mapQuotaCountsExt are the daily stage quotas used the client gets
// (default: as counted, the Hard maps' at most elite_quota, as EliteCountPlus
// clamps its own).
var mapQuotaCountsExt = func(elite uint32, chapters []*protobuf.EXPEDITION_DAILY_COUNT) (uint32, []*protobuf.EXPEDITION_DAILY_COUNT) {
	return min(elite, eliteQuota()), chapters
}

// mapQuotasLiftedExt tells whether the daily stage quotas are lifted
// (default: no).
var mapQuotasLiftedExt = func() bool {
	return false
}

// pageShipKeptExt tells whether a page reward ship is skipped because the
// commander already keeps it (default: no).
var pageShipKeptExt = func(tx *Tx, templateID uint32) (bool, error) {
	return false, nil
}

// transportDrawnExt tells whether the game can show a Grand Capture's transport
// (default: no, client 9.4.85 stops at it: chaptercapture.go).
var transportDrawnExt = func() bool { return false }

// enemyShipChanceExt is how many times in 100 a battle without a sure ship drops
// one (default: chance, the engine's).
var enemyShipChanceExt = func(boss bool, chance uint32) uint32 {
	return chance
}

// enemyShipPickExt may pick which of a pool's ships drops, -1 to let the
// engine pick (default: -1).
var enemyShipPickExt = func(ships []dropRef, boss bool) int {
	return -1
}

// mapBoxExt is which box a map's box cell holds, 0 for none (default: none:
// which box comes out has no official source).
var mapBoxExt = func(cellList, stageList []uint32) uint32 {
	return 0
}

// mapBoxDropsExt is what a map box gives (default: nothing).
var mapBoxDropsExt = func(box uint32) []*protobuf.DROPINFO {
	return nil
}

// enemyAirStrikeDamageExt is the damage an enemy airstrike does to each ship
// afloat, in fullHP units (default: 5 %, the client's damage boxes'
// effect_id).
var enemyAirStrikeDamageExt = func() uint32 {
	return 5 * fullHP / 100
}

// missileDamageExt is the damage the missile strategy does to an enemy fleet,
// in fullHP units (default: 10 %, chapterstrikes.go).
var missileDamageExt = func() uint32 {
	return shipMissileDamage
}

// enemyItemDropsExt is a common enemy fleet's loot (default: its gold).
var enemyItemDropsExt = func(template *chapterTemplate, drops []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	return drops
}

// bossCoresExt are the Specialized Cores a map's boss gives, official ones
// (default: those).
var bossCoresExt = func(official uint32) uint32 {
	return official
}

// bossItemDrawsExt are a campaign boss's draws from a pool (default: the
// official count).
var bossItemDrawsExt = func(base int) int {
	return base
}

// enhanceGainExt is the Enhance EXP an attribute gets (default: the official,
// ShipModLayer.getModExpAdditions).
var enhanceGainExt = func(attr, official uint32, base, buff float64, ceiling uint32, materials int) uint32 {
	return official
}

// enhanceReplyExt runs after an Enhance's reply (default: nothing).
var enhanceReplyExt = func(ctx context.Context, queries *db.Queries, client *connection.Client, shipID uint32, materials int) error {
	return nil
}

// framePointsExt are an avatar frame's points as counted (default: as
// stored).
var framePointsExt = func(points, target uint32) uint32 {
	return points
}

// battleEventPTExt is the event PT a campaign or event battle gives, given
// the official drops (default: those).
var battleEventPTExt = func(template *chapterTemplate, expedition uint32, boss bool, now time.Time, official []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	return official
}

// frontierBubbleIngotsExt are the Ingots a frontier town's bubbles give
// (default: none).
var frontierBubbleIngotsExt = func(count uint32) uint32 {
	return 0
}

// townCollectOnUpgradeExt tells whether raising a town place collects its
// coins first (default: no).
var townCollectOnUpgradeExt = func() bool {
	return false
}

// townBubbleCoinsExt are the coins a town's bubbles give (default: none).
var townBubbleCoinsExt = func(town townConfig, count uint32) uint32 {
	return 0
}

// guildMissionDoneExt runs when the guild's weekly mission is done (default:
// nothing more).
var guildMissionDoneExt = func(tx *Tx, guildID uint32, logistics db.GuildLogistic, notices *guildNotices) error {
	return nil
}

// handbookPageRewardsExt is what a Handbook page's milestone gives (default:
// its drops).
var handbookPageRewardsExt = func(pageID, award uint32, vanilla []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	return vanilla
}

// handbookTaskRewardsExt is what a Handbook task gives (default: its drops).
var handbookTaskRewardsExt = func(taskID uint32, vanilla []*protobuf.DROPINFO) []*protobuf.DROPINFO {
	return vanilla
}

// mallStaffAttrsExt may roll a Mall staff member's attributes, telling
// whether it did (default: no).
var mallStaffAttrsExt = func(ranges [][]uint32) ([]uint32, bool) {
	return nil, false
}

// passPtEveryPurchaseExt tells whether every pass purchase gives its PT
// (default: no, only the one that unlocks it).
var passPtEveryPurchaseExt = func() bool {
	return false
}

// randomSkinPoolExt are the skins a Random Skin box draws from (default: its
// whole pool).
var randomSkinPoolExt = func(pool []randomSkinOption, owned map[uint32]bool) []randomSkinOption {
	return pool
}

// activityStateExt is an activity's state as the client gets it (default: as
// stored).
var activityStateExt = func(config activityConfig, state db.CommanderActivity) db.CommanderActivity {
	return state
}

// pageStopTimeExt is when an event page ends for the client (default: its
// window's end).
var pageStopTimeExt = func(ctx context.Context, queries *db.Queries, commanderID uint32, config activityConfig, state db.CommanderActivity, stopTime uint32, now time.Time) (uint32, error) {
	return stopTime, nil
}

// pageTaskClaimedExt runs when a page's task is claimed (default: nothing).
var pageTaskClaimedExt = func(tx *Tx, taskID uint32, now time.Time) error {
	return nil
}

// chargeExt may answer a real-money purchase itself, telling whether it did;
// its reply is never 0 (default: no, the purchase is refused).
var chargeExt = func(game *Game, client *connection.Client, req *protobuf.CS_11501) (bool, error) {
	return false, nil
}

// giftSoldOutOfTimeExt tells whether a gift pack sells outside its window
// (default: no).
var giftSoldOutOfTimeExt = func(id uint32) bool {
	return false
}

// loadExtrasExt loads what a build adds once the tables are loaded, given
// their error (default: nothing more).
var loadExtrasExt = func(tables error) error {
	return tables
}

// serverStartExt runs once the game server registered its handlers (default:
// nothing).
var serverStartExt = func(game *Game) {

}

// loginExt runs at a commander's login, before the login packets; back tells
// that its game only reconnected (default: nothing).
var loginExt = func(game *Game, ctx context.Context, commanderID uint32, ships []db.Ship, back bool) error {
	return nil
}

// chatCommandExt may answer a world chat message as a command, telling
// whether it did (default: no).
var chatCommandExt = func(game *Game, client *connection.Client, req *protobuf.CS_11100) (bool, error) {
	return false, nil
}

// loginResourcesExt runs on a commander's resources at login (default:
// nothing).
var loginResourcesExt = func(game *Game, ctx context.Context, commanderID uint32) error {
	return nil
}

// storiesSeenExt are the stories the client gets as seen (default: the ones
// seen).
var storiesSeenExt = func(stories []uint32) []uint32 {
	return stories
}

// manualStepDoneExt tells whether a Manual step counts as done anyway
// (default: no).
var manualStepDoneExt = func(config taskConfig) bool {
	return false
}

// taskStarsCountExt may count the campaign stars a task sees, telling
// whether it did (default: no, as the client counts them).
var taskStarsCountExt = func(chapters map[uint32]db.ChapterProgress) (uint32, bool) {
	return 0, false
}

// taskLimitBreaksCountExt may count the limit breaks a task sees, telling
// whether it did (default: no).
var taskLimitBreaksCountExt = func(ships []db.Ship) (uint32, bool) {
	return 0, false
}

// randomDailyPerDayExt is how many random daily missions a day (default:
// the official count).
var randomDailyPerDayExt = func(official int) int {
	return official
}

// redPacketExtrasExt is what a red packet adds (default: nothing).
var redPacketExtrasExt = func() []*protobuf.DROPINFO {
	return nil
}

// buildRatesExt is a construction pool as it is drawn (default: its rates).
var buildRatesExt = func(pool buildPool) buildPool {
	return pool
}

// lessonBooksReadExt runs on the item table when it is read (default:
// nothing).
var lessonBooksReadExt = func(items map[uint32]itemConfig) {

}

// singleEventsPerDayExt is how many daily requests the single events' map
// has (default: the official number).
var singleEventsPerDayExt = func(official int) int {
	return official
}

// dailiesClaimedExt runs after a task claim's reply (default: nothing).
var dailiesClaimedExt = func(game *Game, client *connection.Client) error {
	return nil
}

// catchupActivityUnitsExt are the PR catch-up activity's blueprints a
// project gives (default: none, no source gives the amount).
var catchupActivityUnitsExt = func(config researchConfig) uint32 {
	return 0
}

// noWorldReinforcementsExt tells whether Obscured zones send no
// reinforcements (default: no).
var noWorldReinforcementsExt = func() bool {
	return false
}

// noWorldTrapsExt tells whether Operation Siren has no traps (default: no).
var noWorldTrapsExt = func() bool {
	return false
}

// zumaDropsExt is what a Zuma stage gives, given the official drops, nil when no
// source has them (default: those).
var zumaDropsExt = func(id uint32, official [][]uint32) [][]uint32 {
	return official
}

// bannerFeaturedExt may set the featured ships of a limited banner without a
// rate_tip of its own, telling whether it did (default: no, the pool's).
var bannerFeaturedExt = func(activity uint32, tipRates map[uint32]float64, lines []rateTipShip, named func(rateTipShip) (uint32, bool)) (json.RawMessage, bool) {
	return nil, false
}

// mapEventsExt are the open activities the client gets (default: all of
// them).
var mapEventsExt = func(ctx context.Context, queries *db.Queries, configs []activityConfig) ([]activityConfig, error) {
	return configs, nil
}

// newShipLockExt may lock a new ship, telling whether it did (default: no,
// only the client's setting).
var newShipLockExt = func(ctx context.Context, queries *db.Queries, ship *db.Ship) (bool, error) {
	return false, nil
}

// chargeListExt adds to the purchases list the client gets (default:
// nothing).
var chargeListExt = func(ctx context.Context, queries *db.Queries, commanderID uint32, reply *protobuf.SC_16105, now time.Time) error {
	return nil
}

// juusPostExt tells whether a commander has a Juustagram post, has telling
// whether it was pushed to them, and whether one they have without it comes
// read already (default: the ones pushed, as the official server: a new
// commander starts with none).
var juusPostExt = func(id uint32, has bool) (shown, read bool) { return has, false }

// juusTopicExt tells whether an unlocked Juus chat topic is listed (default:
// all).
var juusTopicExt = func(topic uint32) bool { return true }

// juusPictureExt is the address a Juustagram picture is sent with, small for
// the one of the official accounts' list (default: its own).
var juusPictureExt = func(url string, small bool) string { return url }

// juusTextsExt changes the client's Juustagram texts, by key, when they load
// (default: none).
var juusTextsExt = func(texts map[string]string) {}

// keptCurrencyExt is the currency given for one that was kept as the virtual item
// that shows it (convertMysteryItems; default: its own).
var keptCurrencyExt = func(item uint32) uint32 { return item }
