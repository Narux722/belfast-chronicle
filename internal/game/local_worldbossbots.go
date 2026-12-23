//go:build !core

package game

// Other commanders' META Showdown bosses, played by bots (local, 2026-12-05,
// since the world bosses don't appear on their own).
//
// In the official game the META Showdown list fills by itself with the bosses
// other players summon and share: each comes as SC_34507 (WorldProxy: the
// boss goes to the cache, WorldBossTipMgr writes it in the chat), and the
// commander joins them with the day's assists (joint_boss_ap_max 3, back to 3
// each day: WorldBossProxy.increasePt) for Sync Points at the end of each
// battle. This server has no other players (worldboss.go), so the list stays
// empty. Here bots summon them:
//   - up to bot_bosses.count bosses of the current season stand at a time; a
//     new one comes every refresh_minutes once one is gone; each lives
//     joint_boss_bonus_time seconds and its owner and other bots wear it down
//     by hp_loss_percent_per_hour of its hp an hour. The ones of the time
//     nobody was playing come at once, up to count: what a commander with
//     friends and a guild that play would find. Never more than the client
//     lists (gameset boss_cnt_limit);
//   - the client asks for no list: the bosses standing are told at the login
//     and the ones that come later while the commander plays, as the official
//     server tells of a request for support (botBossesLoop);
//   - after a battle, or on leaving it, the client takes the boss off its
//     list and closes its line in the chat (WorldBossBattleQuitCommand), until
//     it is told of it again: a bot asks for support once, so it isn't. No
//     source tells whether the official server lets a commander fight the same
//     boss twice when its owner asks again: here nothing refuses it;
//   - they come as "world" bosses (WorldBoss.BOSS_TYPE_WORLD): the friends'
//     and guild's lists ask CS_33503, which this server doesn't have;
//   - a battle against one spends one of the day's assists (result 6, the
//     client's "world_max_challenge_cnt", without any left) and pays its
//     Sync Points at once: 30 + 3 x (level - 1) at most, 75 at level 15 (EN
//     wiki, META Showdown: Boss Levels & Sync Point Gain), from 84 % of it
//     with a small share of the hp to all of it from 75 % on (JP wiki:
//     63 / 67-71 / 75 at level 15), times sync_pt_multiplier like the own
//     boss's (world_boss.json).
//
// data/<region>/server/world_boss.json, "bot_bosses":
//
//	{"enabled": true, "count": 4, "refresh_minutes": 30, "level_min": 8,
//	 "level_max": 15, "hp_percent_min": 40, "hp_percent_max": 100,
//	 "hp_loss_percent_per_hour": 4}

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type worldBossBotBossesConfig struct {
	Enabled              bool    `json:"enabled"`
	Count                int     `json:"count"`
	RefreshMinutes       int64   `json:"refresh_minutes"`
	LevelMin             uint32  `json:"level_min"`
	LevelMax             uint32  `json:"level_max"`
	HPPercentMin         int     `json:"hp_percent_min"`
	HPPercentMax         int     `json:"hp_percent_max"`
	HPLossPercentPerHour float64 `json:"hp_loss_percent_per_hour"`
	// how many of them are of bot members of the commander's guild, shared
	// with the guild (with the census; 0 none): they come as the guild's
	GuildCount int `json:"guild_count"`
}

const (
	worldBossBotBossesKey  = "local_world_boss_bot_bosses"
	worldBossBotBossBase   = worldBossBotBase + 700_000 // a bot boss's id, its owner's too
	worldBossBotHelperBase = worldBossBotBase + 800_000 // the other bots in its ranking
	worldBossTypeGuild     = 2                          // WorldBoss.BOSS_TYPE_GUILD
	worldBossTypeWorld     = 3                          // WorldBoss.BOSS_TYPE_WORLD
	worldBossNoAssists     = 6                          // world_max_challenge_cnt
)

var errNoAssists error = refusal{"no assists left today", worldBossNoAssists}

// botBoss is a bot's boss.
type botBoss struct {
	ID         uint32             `json:"id"`
	Owner      string             `json:"owner"`
	FleetIndex int                `json:"fleet_index"`
	Template   uint32             `json:"template"`
	Level      uint32             `json:"level"`
	HP         uint32             `json:"hp"`
	MaxHP      uint32             `json:"max_hp"`
	Last       int64              `json:"last"`             // when it leaves
	Updated    int64              `json:"updated"`          // the bots' last attack
	Damage     uint32             `json:"damage"`           // the commander's
	Fought     bool               `json:"fought,omitempty"` // the commander had its battle
	Ranks      []worldBossBotRank `json:"ranks"`            // the bots', the owner first
	// its owner when it is a bot member of the commander's guild: its member
	// id and commander level (0: a bot of the world, under the boss's own id)
	OwnerID    uint32 `json:"owner_id,omitempty"`
	OwnerLevel uint32 `json:"owner_level,omitempty"`
}

// botBossState is a commander's bot bosses and the day's assists.
type botBossState struct {
	Day     int64     `json:"day"`
	Assists uint32    `json:"assists"`
	Next    int64     `json:"next"`
	Seq     uint32    `json:"seq"`
	Bosses  []botBoss `json:"bosses"`
}

// worldBossGameset is joint_boss_ap_max and joint_boss_bonus_time.
var worldBossGameset = sync.OnceValues(func() (uint32, int64) {
	gameset, err := gamedata.Gameset()
	if err != nil {
		return 3, 86400
	}
	assists, life := gameset["joint_boss_ap_max"], gameset["joint_boss_bonus_time"]
	if assists == 0 {
		assists = 3
	}
	if life == 0 {
		life = 86400
	}
	return assists, int64(life)
})

// worldBossListed is gameset boss_cnt_limit: how many of others' bosses the
// client lists, in all and of the world, the guild and the friends
// (WorldBossProxy:BalanceMaxBossCnt drops the ones past it).
var worldBossListed = sync.OnceValue(func() [4]int {
	limits := [4]int{30, 10, 10, 10}
	var described []int
	if err := gamedata.GamesetDescription("boss_cnt_limit", &described); err == nil {
		copy(limits[:], described)
	}
	return limits
})

func botBossesOn() bool {
	return worldBossPlus.Enabled && worldBossPlus.BotBosses.Enabled && worldBossPlus.BotBosses.Count > 0
}

func isBotBoss(id uint32) bool {
	return id >= worldBossBotBossBase && id < worldBossBotHelperBase
}

func loadBotBossStates(ctx context.Context, queries *db.Queries) (map[uint32]*botBossState, error) {
	raw, err := queries.GetLocalSetting(ctx, worldBossBotBossesKey)
	if errors.Is(err, sql.ErrNoRows) || len(raw) == 0 {
		return map[uint32]*botBossState{}, nil
	}
	if err != nil {
		return nil, err
	}
	var all map[uint32]*botBossState
	if json.Unmarshal(raw, &all) != nil || all == nil {
		return map[uint32]*botBossState{}, nil
	}
	return all, nil
}

// updateBotBosses runs fn on the commander's bot bosses as of now (the day's
// assists back, the bots' attacks, the gone ones out, the new ones in) and
// saves them.
func updateBotBosses(ctx context.Context, queries *db.Queries, commanderID uint32, now time.Time, fn func(*botBossState) error) error {
	all, err := loadBotBossStates(ctx, queries)
	if err != nil {
		return err
	}
	state := all[commanderID]
	if state == nil {
		state = &botBossState{}
		all[commanderID] = state
	}
	state.refresh(now)
	if fn != nil {
		if err := fn(state); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return queries.SetLocalSetting(ctx, worldBossBotBossesKey, raw)
}

func (state *botBossState) refresh(now time.Time) {
	config := worldBossPlus.BotBosses
	if day := startOfDay(now).Unix(); state.Day != day {
		state.Day, state.Assists = day, 0
	}
	unix := now.Unix()
	season := currentWorldBoss(now)
	kept := state.Bosses[:0]
	for _, boss := range state.Bosses {
		boss.wearDown(unix, config.HPLossPercentPerHour)
		if boss.HP > 0 && boss.Last > unix && boss.Template == season {
			kept = append(kept, boss)
		}
	}
	state.Bosses = kept
	if season == 0 || len(worldBossBotPool()) == 0 {
		return
	}
	// the guild's first, then the world's: each kind up to its count, and the
	// client's
	count := min(config.Count, worldBossListed()[1])
	guild := 0
	for _, boss := range state.Bosses {
		if boss.OwnerID != 0 {
			guild++
		}
	}
	wanted := 0
	if len(worldBossGuildBots()) > 0 {
		wanted = min(max(config.GuildCount, 0), worldBossListed()[2])
	}
	every := max(config.RefreshMinutes, 1) * 60
	for (guild < wanted || len(state.Bosses)-guild < count) && unix >= state.Next {
		state.Seq++
		boss := newBotBoss(state.Seq, season, unix, guild < wanted)
		if boss.OwnerID != 0 {
			guild++
		}
		state.Bosses = append(state.Bosses, boss)
		if state.Next != 0 {
			state.Next += every // from when it was due: a long absence fills the list
		}
	}
	if state.Next == 0 {
		state.Next = unix + every
	}
	state.Next = max(state.Next, unix) // with the list full, no turns pile up
}

// newBotBoss is a bot's boss of the season, some way into its life: of a bot
// member of the commander's guild (ofGuild, when there is one), else of a bot
// of the world.
func newBotBoss(seq, template uint32, now int64, ofGuild bool) botBoss {
	config := worldBossPlus.BotBosses
	_, life := worldBossGameset()
	pool := worldBossBotPool()
	if members := worldBossGuildBots(); ofGuild && len(members) > 0 {
		pool = members
	} else {
		ofGuild = false
	}
	owner := pool[rand.IntN(len(pool))]
	low, high := max(config.LevelMin, 1), max(config.LevelMax, config.LevelMin, 1)
	level := min(low+rand.Uint32N(high-low+1), 15)
	maxHP := max(worldBossLevel(template, level).HP, 1)
	percent := min(max(config.HPPercentMin, 1), 100)
	if top := min(max(config.HPPercentMax, percent), 100); top > percent {
		percent += rand.IntN(top - percent + 1)
	}
	hp := max(uint32(uint64(maxHP)*uint64(percent)/100), 1)
	id := worldBossBotBossBase + seq%100_000
	boss := botBoss{
		ID: id, Owner: owner.name, FleetIndex: owner.fleetIndex, Template: template, Level: level,
		HP: maxHP, MaxHP: maxHP, Last: now + life*int64(50+rand.IntN(51))/100, Updated: now,
	}
	rankID := id
	if ofGuild {
		boss.OwnerID, boss.OwnerLevel, rankID = owner.id, owner.level, owner.id
	}
	boss.Ranks = []worldBossBotRank{{ID: rankID, Name: owner.name, FleetIndex: owner.fleetIndex}} // its owner, first
	if lost := maxHP - hp; lost > 0 {
		boss.hit(lost)
	}
	return boss
}

// wearDown is the bots' attacks since the last time.
func (boss *botBoss) wearDown(now int64, percentPerHour float64) {
	if percentPerHour <= 0 || now <= boss.Updated {
		return
	}
	lost := uint32(math.Min(float64(boss.MaxHP)*percentPerHour/100*float64(now-boss.Updated)/3600, float64(boss.HP)))
	boss.Updated = now
	if lost > 0 {
		boss.hit(lost)
	}
}

// hit takes damage off the boss, shared by its owner and up to 3 other bots.
func (boss *botBoss) hit(damage uint32) {
	damage = min(damage, boss.HP)
	boss.HP -= damage
	if len(boss.Ranks) == 0 {
		boss.Ranks = append(boss.Ranks, worldBossBotRank{ID: cmp.Or(boss.OwnerID, boss.ID), Name: boss.Owner, FleetIndex: boss.FleetIndex})
	}
	if len(boss.Ranks) < 4 && rand.IntN(2) == 0 {
		pool := worldBossBotPool()
		helper := pool[rand.IntN(len(pool))]
		boss.Ranks = append(boss.Ranks, worldBossBotRank{
			ID: worldBossBotHelperBase + (boss.ID-worldBossBotBossBase)*10 + uint32(len(boss.Ranks)), Name: helper.name, FleetIndex: helper.fleetIndex,
		})
	}
	share := damage / uint32(len(boss.Ranks))
	for i := range boss.Ranks {
		boss.Ranks[i].Damage += share
	}
	boss.Ranks[0].Damage += damage - share*uint32(len(boss.Ranks))
}

func (state *botBossState) boss(id uint32) *botBoss {
	for i := range state.Bosses {
		if state.Bosses[i].ID == id {
			return &state.Bosses[i]
		}
	}
	return nil
}

func (boss *botBoss) info() *protobuf.WORLDBOSS_INFO_P34 {
	ranks := uint32(len(boss.Ranks))
	if boss.Damage > 0 {
		ranks++
	}
	return &protobuf.WORLDBOSS_INFO_P34{
		Id: proto.Uint32(boss.ID), TemplateId: proto.Uint32(boss.Template), Lv: proto.Uint32(boss.Level),
		Hp: proto.Uint32(boss.HP), Owner: proto.Uint32(cmp.Or(boss.OwnerID, boss.ID)), LastTime: proto.Uint32(uint32(boss.Last)),
		KillTime: proto.Uint32(0), FightCount: proto.Uint32(ranks), RankCount: proto.Uint32(ranks),
	}
}

func (boss *botBoss) owner() *protobuf.USERSIMPLEINFO {
	display := &protobuf.DISPLAYINFO{
		Icon: proto.Uint32(0), Skin: proto.Uint32(0), IconFrame: proto.Uint32(0), ChatFrame: proto.Uint32(0),
		IconTheme: proto.Uint32(0), MarryFlag: proto.Uint32(0), TransformFlag: proto.Uint32(0),
	}
	if fleet := worldBossBotFormation(worldBossBotRank{ID: boss.ID, FleetIndex: boss.FleetIndex}); len(fleet) > 0 {
		display.Icon = proto.Uint32(fleet[0].GetTemplateId())
	}
	return &protobuf.USERSIMPLEINFO{Id: proto.Uint32(cmp.Or(boss.OwnerID, boss.ID)), Name: proto.String(boss.Owner), Lv: proto.Uint32(cmp.Or(boss.OwnerLevel, 120)), Display: display}
}

// kind is the boss as the game files it: the guild's when a member of the
// commander's guild owns it, else the world's.
func (boss *botBoss) kind() uint32 {
	if boss.OwnerID != 0 {
		return worldBossTypeGuild
	}
	return worldBossTypeWorld
}

// helpingDamage is the least a battle against another commander's boss takes
// off it: the settlement "adds guaranteed damage" [CN notes of 2020-12-29].
//
// Inferred: that gameset world_boss_joindamage (200) is in ten thousandths of
// the boss's hp, 2 %; as points of damage it would be nothing.
func helpingDamage(maxHP uint32) uint32 {
	values, err := gamedata.Gameset()
	if err != nil {
		return 0
	}
	return uint32(uint64(maxHP) * uint64(values["world_boss_joindamage"]) / 10000)
}

// assistSyncPt is what a battle against another's boss of this level pays,
// by the share of its hp the battle took.
func assistSyncPt(level, damage, maxHP uint32) uint32 {
	top := 30 + 3*(max(level, 1)-1)
	if level >= 15 {
		top = 75
	}
	share := 0.0
	if maxHP > 0 {
		share = math.Min(float64(damage)/float64(maxHP)/0.75, 1)
	}
	pt := math.Round(float64(top) * (0.84 + 0.16*share))
	if worldBossPlus.SyncPtMultiplier > 1 {
		pt = math.Round(pt * worldBossPlus.SyncPtMultiplier)
	}
	return uint32(pt)
}

// localBotBossAssists is SC_34502.fight_count: the assists spent today
// (handleWorldBoss's hook; 0 with the layer off or the state unreadable,
// logged).
func localBotBossAssists(ctx context.Context, queries *db.Queries, commanderID uint32) uint32 {
	if !botBossesOn() {
		return 0
	}
	spent := uint32(0)
	if err := updateBotBosses(ctx, queries, commanderID, serverNow(), func(state *botBossState) error {
		spent = state.Assists
		return nil
	}); err != nil {
		logger.WithFields("WorldBossPlus", logger.FieldValue("commander", commanderID)).Warn("bot bosses unreadable: " + err.Error())
	}
	return spent
}

// botBossesEvery is how often a commander playing is told of the bot bosses
// that came since.
const botBossesEvery = 5 * time.Minute

// botBossesTold are the bot bosses each commander's game was told of since it
// loaded the META Showdown: of a login, by commander.
var botBossesTold = struct {
	mu   sync.Mutex
	byID map[uint32]map[uint32]bool
}{byID: map[uint32]map[uint32]bool{}}

// botBossesLoop tells the commanders playing of the bot bosses that come
// meanwhile, while the server runs. Before, they showed at the next login.
func (game *Game) botBossesLoop() {
	if !botBossesOn() {
		return
	}
	ticker := time.NewTicker(botBossesEvery)
	defer ticker.Stop()
	for range ticker.C {
		for _, id := range game.onlineCommanders() {
			client := game.onlineClient(id)
			if client == nil {
				continue
			}
			// closed or busy: the next tick, or its login, tells them
			_ = client.Run(func(client *connection.Client) error {
				if err := game.tellBotBosses(context.Background(), client, false); err != nil {
					logger.WithFields("WorldBossPlus", logger.FieldValue("commander", client.CommanderID)).Warn("bot bosses not told: " + err.Error())
				}
				return nil
			})
		}
	}
}

// localPushBotBosses announces the bot bosses standing after SC_34502
// (handleWorldBoss's hook), as other players' come: SC_34507, "world".
func localPushBotBosses(game *Game, ctx context.Context, client *connection.Client, err error) error {
	if err != nil || !botBossesOn() {
		return err
	}
	return game.tellBotBosses(ctx, client, true)
}

// tellBotBosses pushes the bot bosses the commander can still fight, all of
// them (the game just loaded the META Showdown) or the ones not told yet, if
// it did load it.
func (game *Game) tellBotBosses(ctx context.Context, client *connection.Client, all bool) error {
	botBossesTold.mu.Lock()
	defer botBossesTold.mu.Unlock()
	told := botBossesTold.byID[client.CommanderID]
	if all {
		told = map[uint32]bool{}
		botBossesTold.byID[client.CommanderID] = told
	}
	if told == nil {
		return nil
	}
	var pushes []*protobuf.SC_34507
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		pushes = nil
		return updateBotBosses(ctx, queries, client.CommanderID, serverNow(), func(state *botBossState) error {
			for i := range state.Bosses {
				if boss := &state.Bosses[i]; !boss.Fought && !told[boss.ID] {
					pushes = append(pushes, &protobuf.SC_34507{BossInfo: boss.info(), UserInfo: boss.owner(), Type: proto.Uint32(boss.kind())})
				}
			}
			return nil
		})
	}); err != nil {
		return err
	}
	for _, push := range pushes {
		if err := client.PushAfterReply(push); err != nil {
			return err
		}
		told[push.GetBossInfo().GetId()] = true
	}
	return nil
}

// localBotBossCheck answers CS_34515 for a bot boss (handled false for any
// other id).
func localBotBossCheck(ctx context.Context, queries *db.Queries, client *connection.Client, id uint32) (bool, error) {
	if !isBotBoss(id) {
		return false, nil
	}
	alive := false
	if botBossesOn() {
		if err := updateBotBosses(ctx, queries, client.CommanderID, serverNow(), func(state *botBossState) error {
			alive = state.boss(id) != nil
			return nil
		}); err != nil {
			return true, err
		}
	}
	if !alive {
		return true, client.Send(&protobuf.SC_34516{Result: result(worldBossNone)})
	}
	return true, client.Send(&protobuf.SC_34516{Result: result(nil)})
}

// localBotBossSimples adds the bot bosses asked for to SC_34518 (gone ones
// at 0 hp, as a killed boss).
func localBotBossSimples(ctx context.Context, queries *db.Queries, commanderID uint32, ids []uint32, list *[]*protobuf.WORLDBOSS_SIMPLE) error {
	if !botBossesOn() || !slices.ContainsFunc(ids, isBotBoss) {
		return nil
	}
	return updateBotBosses(ctx, queries, commanderID, serverNow(), func(state *botBossState) error {
		for _, id := range ids {
			if !isBotBoss(id) {
				continue
			}
			simple := &protobuf.WORLDBOSS_SIMPLE{Id: proto.Uint32(id), Hp: proto.Uint32(0), RankCount: proto.Uint32(0)}
			if boss := state.boss(id); boss != nil {
				info := boss.info()
				simple.Hp, simple.RankCount = info.Hp, info.RankCount
			}
			*list = append(*list, simple)
		}
		return nil
	})
}

// localBotBossRank answers CS_34505 for a bot boss: its bots and the
// commander's damage.
func (game *Game) localBotBossRank(ctx context.Context, client *connection.Client, id uint32) (bool, error) {
	if !isBotBoss(id) {
		return false, nil
	}
	reply := &protobuf.SC_34506{}
	var mine uint32
	var ranks []worldBossBotRank
	if botBossesOn() {
		if err := updateBotBosses(ctx, game.DB.Queries, client.CommanderID, serverNow(), func(state *botBossState) error {
			if boss := state.boss(id); boss != nil {
				mine, ranks = boss.Damage, slices.Clone(boss.Ranks)
			}
			return nil
		}); err != nil {
			return true, err
		}
	}
	for _, rank := range ranks {
		reply.RankList = append(reply.RankList, &protobuf.WORLDBOSS_RANK_P34{Id: proto.Uint32(rank.ID), Name: proto.String(rank.Name), Damage: proto.Uint32(rank.Damage)})
	}
	if mine > 0 {
		commander, err := game.DB.GetCommander(ctx, client.CommanderID)
		if err != nil {
			return true, err
		}
		reply.RankList = append(reply.RankList, &protobuf.WORLDBOSS_RANK_P34{Id: proto.Uint32(commander.ID), Name: proto.String(commander.Name), Damage: proto.Uint32(mine)})
	}
	slices.SortFunc(reply.RankList, func(a, b *protobuf.WORLDBOSS_RANK_P34) int { return int(b.GetDamage()) - int(a.GetDamage()) })
	return true, client.Send(reply)
}

// localBotBossFormation answers CS_34519 for a bot of a bot boss's ranking.
func localBotBossFormation(ctx context.Context, queries *db.Queries, client *connection.Client, req *protobuf.CS_34519) (bool, error) {
	if !isBotBoss(req.GetBossId()) || req.GetUserId() == client.CommanderID {
		return false, nil
	}
	var found *worldBossBotRank
	if botBossesOn() {
		if err := updateBotBosses(ctx, queries, client.CommanderID, serverNow(), func(state *botBossState) error {
			if boss := state.boss(req.GetBossId()); boss != nil {
				for _, rank := range boss.Ranks {
					if rank.ID == req.GetUserId() {
						found = &rank
					}
				}
			}
			return nil
		}); err != nil {
			return true, err
		}
	}
	if found == nil {
		return true, client.Send(&protobuf.SC_34520{Result: result(errRefused)})
	}
	return true, client.Send(&protobuf.SC_34520{Result: result(nil), ShipList: worldBossBotFormation(*found)})
}

// localBeginBotBoss starts a battle against a bot boss (beginWorldBoss's
// hook): the commander's ships, the boss standing, an assist left (spent
// here, as the client's reducePt).
func (game *Game) localBeginBotBoss(client *connection.Client, req *protobuf.CS_40001) (bool, error) {
	if !isBotBoss(req.GetData()) {
		return false, nil
	}
	ctx := context.Background()
	err := game.tx(ctx, client, func(tx *Tx) error {
		owned, err := ownsShips(ctx, tx.Queries, client.CommanderID, req.GetShipIdList())
		if err != nil {
			return err
		}
		if !owned || len(req.GetShipIdList()) == 0 {
			return errRefused
		}
		if !botBossesOn() {
			return worldBossNone
		}
		assists, _ := worldBossGameset()
		return updateBotBosses(ctx, tx.Queries, client.CommanderID, serverNow(), func(state *botBossState) error {
			boss := state.boss(req.GetData())
			if boss == nil {
				return worldBossNone
			}
			if state.Assists >= assists {
				return errNoAssists
			}
			state.Assists++
			boss.Fought = true
			return nil
		})
	})
	if refused(err) {
		return true, client.Send(&protobuf.SC_40002{Result: refusedBegin(client, req, err)})
	}
	if err != nil {
		return true, err
	}
	return true, client.Send(&protobuf.SC_40002{Result: result(nil), Key: proto.Uint32(rand.Uint32N(10000))})
}

// localFinishBotBoss settles a battle against a bot boss (finishWorldBoss's
// hook): its damage off the boss's hp and the assist's Sync Points in
// drop_info, then SC_34508 with the hp left.
func (game *Game) localFinishBotBoss(client *connection.Client, req *protobuf.CS_40003) (bool, error) {
	if !isBotBoss(req.GetData()) {
		return false, nil
	}
	ctx := context.Background()
	now := serverNow()
	statShips := make([]uint32, len(req.GetStatistics()))
	for i, stat := range req.GetStatistics() {
		statShips[i] = stat.GetShipId()
	}
	byID, err := shipsByID(ctx, game.DB.Queries, client.CommanderID, statShips)
	if err != nil {
		return true, err
	}
	var hp uint32
	var drops []*protobuf.DROPINFO
	var metaSkillUpdates []*protobuf.SKILL_INFO
	err = game.tx(ctx, client, func(tx *Tx) error {
		return localAfterMetaBattle(tx, &metaSkillUpdates, statShips, now, updateBotBosses(ctx, tx.Queries, client.CommanderID, now, func(state *botBossState) error {
			boss := state.boss(req.GetData())
			if boss == nil || !botBossesOn() {
				return errRefused
			}
			tx.event(TaskEvent{SubType: metaSubShowdown, Count: 1}) // a META Showdown battle (metatasks.go)
			tx.event(manualEvent(taskSubManualMetaSupport, 0, 1))   // the Manual's "support another commander's META boss" (manualsteps.go)
			enemy := worldBossLevel(boss.Template, boss.Level).EnemyID
			var damage, highest uint32
			found := false
			for _, info := range req.GetEnemyInfo() {
				highest = max(highest, info.GetDamageTaken())
				if info.GetEnemyId() == enemy {
					damage, found = info.GetDamageTaken(), true
				}
			}
			if !found {
				damage = highest
			}
			// the client keeps the best battle against any boss, others' too,
			// for the Dossier auto-deploy of its own (BattleGateWorldBoss.Exit,
			// WorldBossProxy:UpdateHighestDamage): the battles it takes and
			// their oil come from it on both sides
			if err := tx.updateWorldBoss(now, func(own *worldBoss) error {
				own.AutoFightMaxDamage = max(own.AutoFightMaxDamage, highest)
				return nil
			}); err != nil {
				return err
			}
			damage = min(max(damage, helpingDamage(boss.MaxHP)), boss.HP)
			boss.HP -= damage
			boss.Damage += damage
			hp = boss.HP
			meta := worldBossTemplates[boss.Template].MetaID
			drops = []*protobuf.DROPINFO{dropInfo(dropTypeMetaPt, meta, assistSyncPt(boss.Level, damage, boss.MaxHP))}
			return tx.grantDrops(drops)
		}))
	})
	if refused(err) {
		return true, client.Send(&protobuf.SC_40004{Result: refusedEnd(client, req, err)})
	}
	if err != nil {
		return true, err
	}
	if err := client.Send(&protobuf.SC_40004{Result: result(nil), DropInfo: drops, Mvp: proto.Uint32(battleMVP(req.GetStatistics(), byID))}); err != nil {
		return true, err
	}
	if err := localPushMetaSkills(client, metaSkillUpdates); err != nil {
		return true, err
	}
	return true, client.PushAfterReply(&protobuf.SC_34508{BossId: proto.Uint32(req.GetData()), Hp: proto.Uint32(hp)})
}

// The layer comes in through the engine's extension points.
func init() {
	otherBossAssistsExt = localBotBossAssists
	otherBossesPushExt = localPushBotBosses
	otherBossRankExt = (*Game).localBotBossRank
	otherBossCheckExt = localBotBossCheck
	otherBossListExt = localBotBossSimples
	otherBossBeginExt = (*Game).localBeginBotBoss
	otherBossFinishExt = (*Game).localFinishBotBoss
}
