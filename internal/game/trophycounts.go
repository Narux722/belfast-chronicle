package game

import (
	"context"
	"maps"
	"slices"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The medals counted from what the commander does. A medal_template
// target_type is the sub type of what a task would count:
//
//	1022  Naval Service Medal: "Obtain 2,000 victories", the sorties won of
//	      the profile (battlerecord.go)
//	91    Naval Devotion Medal: "Complete 100 Daily Missions", the daily
//	      missions claimed
//	141   Seaborne Explorer Medal: "Acquire 1 SR ship from a Story or Event
//	      Map", the ships of rarity target_id a stage dropped
//	1019  Rose Vows Award: "Achieve 100+ Affinity with 10 ships", the ships
//	      whose affinity reached target_id
//	131   the event albums' medals: "Collect 8 stickers in Depths of the
//	      Astrarium", the stickers held of the album target_id (its mission
//	      pays the medal's item, which the client takes for had once this
//	      medal can be claimed: Task.OwnSpAward)
//
// and the faction medals' sub-medals: 1042 ships at a level, 1043 total
// affinity, 1041 EXP earned in battle.
//
// The client only shows the progress the server sends; the rules are the
// wikis':
//
//   - a medal that asks for a level or an affinity takes each ship's best
//     and counts a ship once however many the commander has; a retrofit is
//     the same ship, and retiring one takes nothing away: the archives'
//     entries (wiki CN: 勋章收藏室, "只取该角色的最高进度", "退役操作不影响
//     已达成进度"; wiki JP: 栄典勲章, 注意事項);
//   - the victories are the fleet's sorties won, the count the commander
//     had already (wiki CN: "舰队出征累积胜利", "本勋章继承原有进度");
//   - only the permanent daily missions count, not an event's (wiki CN:
//     "只计算常驻每日任务，不计算活动日常");
//   - the ships are the ones the stages drop (wiki CN: "从关卡中累积掉落";
//     wiki JP: "通常・イベント海域でSSR艦船");
//   - a faction medal's EXP is earned tier by tier, only once the tier
//     before is claimed (wiki CN: "只有当指挥官领取了上一级的阵营勋章后，才
//     会开始下一级经验的累积"; wiki JP: "200万カウントは勲章獲得後に一旦
//     リセット").
//
// medal_template.count_inherit is a server's field: no client script reads
// it, and what it means is not written anywhere. Its values agree with these
// rules where it is set (a daily missions or stage ships tier names the next
// one, which takes its count) and it is 0 for the faction EXP sub-medals,
// but 0 too for the victories and the affinity medals, which keep their
// count: the rules above are the wikis', not that field's.
//
// [client 9.3.397: medal_template condition, target_type, target_id; model/vo/trophy.lua]

// medal_template.target_type of the medals counted here
const (
	medalTargetDailyTasks = 91
	medalTargetStageShips = 141
	medalTargetAffinity   = 1019
	medalTargetSortieWins = 1022
	medalTargetStickers   = taskSubStickers
)

// TaskSubStageShip is a ship a stage dropped, target its rarity.
const TaskSubStageShip = 141

// countedMedal is a medal's first tier, the metric its tiers show, with the
// number its target_id is (a rarity, an affinity).
type countedMedal struct {
	id, targetType, target uint32
}

// countedMedals are the medals of the target types above.
var countedMedals = sync.OnceValue(func() []countedMedal {
	var medals []countedMedal
	for _, id := range slices.Sorted(maps.Keys(medalTemplates)) {
		medal := medalTemplates[id]
		if medal.Start != 0 {
			continue
		}
		switch medal.TargetType {
		case medalTargetDailyTasks, medalTargetStageShips, medalTargetAffinity, medalTargetSortieWins, medalTargetStickers:
			counted := countedMedal{id: id, targetType: medal.TargetType}
			if target := gamedata.IDs(medal.TargetID); len(target) > 0 {
				counted.target = target[0]
			}
			medals = append(medals, counted)
		}
	}
	return medals
})

// dailyMissions are the permanent daily missions (Task.TYPE_ROUTINE).
var dailyMissions = sync.OnceValue(func() []uint32 {
	var ids []uint32
	for id, config := range taskConfigs {
		if config.Type == taskTypeRoutine {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
})

// nationExpMedals are, by nationality, the EXP sub-medals of a faction
// medal's tiers in order, each with the tier it belongs to.
var nationExpMedals = sync.OnceValue(func() map[uint32][][2]uint32 {
	chains := map[uint32][][2]uint32{}
	for _, id := range slices.Sorted(maps.Keys(medalTemplates)) {
		if medalTemplates[id].Start != 0 || medalTemplates[id].TargetType != medalTargetSubMedals {
			continue
		}
		seen := map[uint32]bool{}
		for tier := id; tier != 0 && !seen[tier]; tier = medalTemplates[tier].Next {
			seen[tier] = true
			for _, sub := range trophySubMedals(tier) {
				config := medalTemplates[sub]
				if target := gamedata.IDs(config.TargetID); config.TargetType == medalTargetNationExp && len(target) > 0 {
					chains[target[0]] = append(chains[target[0]], [2]uint32{tier, sub})
				}
			}
		}
	}
	return chains
})

// groupNationalities are the nationalities of the archives' groups, as the
// archives file them (ship_data_group nationality): a group's ships don't
// all share one (a collab or event variant filed under the ship it is).
var groupNationalities = sync.OnceValue(func() map[uint32]uint32 {
	nationalities := map[uint32]uint32{}
	rows, err := gamedata.Table[struct {
		GroupType   uint32 `json:"group_type"`
		Nationality uint32 `json:"nationality"`
	}]("ship_data_group")
	if err != nil {
		return nationalities
	}
	for _, row := range rows {
		nationalities[row.GroupType] = row.Nationality
	}
	return nationalities
})

// stageShipEvents are the events of the ships among a stage's drops.
func stageShipEvents(lists ...[]*protobuf.DROPINFO) []TaskEvent {
	var events []TaskEvent
	for _, drops := range lists {
		for _, drop := range drops {
			if drop.GetType() == dropTypeShip {
				events = append(events, TaskEvent{SubType: TaskSubStageShip, Target: shipTemplateOf(drop.GetId()).Rarity, Count: max(drop.GetNumber(), 1)})
			}
		}
	}
	return events
}

// storeTrophies stores the metrics of values that changed and returns one
// SC_17002 with every tier the client knows that shows one of them, in the
// order SC_17001 lists them. The medals are read once more for it, however
// many changed.
func storeTrophies(ctx context.Context, queries *db.Queries, commanderID uint32, stored, values map[uint32]uint32) ([]proto.Message, error) {
	changed := map[uint32]bool{}
	for _, metric := range slices.Sorted(maps.Keys(values)) {
		if metric == 0 || values[metric] == stored[metric] {
			continue
		}
		if err := queries.SetTrophy(ctx, db.SetTrophyParams{CommanderID: commanderID, TrophyID: metric, Progress: values[metric]}); err != nil {
			return nil, err
		}
		changed[metric] = true
	}
	if len(changed) == 0 {
		return nil, nil
	}
	state, err := loadTrophyState(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	push := &protobuf.SC_17002{}
	for _, info := range state.unlocked() {
		metric := trophyMetrics[info.GetId()]
		if metric == 0 {
			metric = info.GetId()
		}
		if changed[metric] {
			push.ProgressList = append(push.ProgressList, info)
		}
	}
	if len(push.ProgressList) == 0 {
		return nil, nil
	}
	return []proto.Message{push}, nil
}

// raiseArchive is raiseShipGroup in a request: an entry that rises may move the
// medals counted from the archives, and the tasks worked out from the ships
// (questStateChanged).
func (tx *Tx) raiseArchive(ship db.Ship) (bool, error) {
	raised, err := raiseShipGroup(tx.ctx, tx.Queries, ship)
	if raised {
		tx.archiveChanged = true
		tx.questStateChanged()
	}
	return raised, err
}

// counterTrophies are the medals read from the commander's task counters:
// the sorties won, the daily missions claimed and the ships the stages
// dropped.
func counterTrophies(ctx context.Context, queries *db.Queries, commanderID uint32, wins, claims, drops bool) (map[uint32]uint32, error) {
	values := map[uint32]uint32{}
	if !wins && !claims && !drops {
		return values, nil
	}
	counters, err := listTaskCounters(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	for _, medal := range countedMedals() {
		switch {
		case medal.targetType == medalTargetSortieWins && wins:
			values[medal.id] = counters[taskCounterKey{recordSubSortieWin, 0}]
		case medal.targetType == medalTargetDailyTasks && claims:
			total := uint32(0)
			for _, id := range dailyMissions() {
				total += counters[taskCounterKey{TaskSubClaimTask, id}]
			}
			values[medal.id] = total
		case medal.targetType == medalTargetStageShips && drops:
			values[medal.id] = counters[taskCounterKey{TaskSubStageShip, medal.target}]
		}
	}
	return values, nil
}

// stickerTrophies are the event albums' medals: the stickers held of each.
func stickerTrophies(ctx context.Context, queries *db.Queries, commanderID uint32) (map[uint32]uint32, error) {
	rows, err := queries.AdminListVirtualItems(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	held := map[uint32]uint32{}
	for _, row := range rows {
		if group := stickerGroups()[row.ItemID]; group != 0 && row.Amount > 0 {
			held[group]++
		}
	}
	values := map[uint32]uint32{}
	for _, medal := range countedMedals() {
		if medal.targetType == medalTargetStickers && held[medal.target] > 0 {
			values[medal.id] = held[medal.target]
		}
	}
	return values, nil
}

// countSticker counts a sticker just kept for its album's medal.
func (tx *Tx) countSticker(item uint32) error {
	if stickerGroups()[item] == 0 {
		return nil
	}
	values, err := stickerTrophies(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	state, err := loadTrophyState(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return err
	}
	pushes, err := storeTrophies(tx.ctx, tx.Queries, tx.commanderID, state.progress, values)
	for _, push := range pushes {
		tx.push(push)
	}
	return err
}

// collectionTrophies are the medals read from the archives: the ships whose
// best affinity reached a medal's and, by nationality, the ships at the
// faction medal's level and their affinity added up.
func collectionTrophies(ctx context.Context, queries *db.Queries, commanderID uint32) (map[uint32]uint32, error) {
	groups, err := queries.ListShipGroups(ctx, commanderID)
	if err != nil {
		return nil, err
	}
	values := map[uint32]uint32{}
	for _, medal := range countedMedals() {
		if medal.targetType == medalTargetAffinity {
			values[medal.id] = 0
		}
	}
	for _, nation := range nationTrophies {
		values[nation.level120], values[nation.intimacy] = 0, 0
	}
	for _, group := range groups {
		for _, medal := range countedMedals() {
			if medal.targetType == medalTargetAffinity && group.IntimacyMax >= medal.target {
				values[medal.id]++
			}
		}
		nationality := groupNationalities()[group.GroupID]
		for _, nation := range nationTrophies {
			if nation.nationality != nationality {
				continue
			}
			if group.LvMax >= nation.level {
				values[nation.level120]++
			}
			values[nation.intimacy] += group.IntimacyMax
		}
	}
	delete(values, 0)
	return values, nil
}

// refreshTrophies works out again every medal counted here but the faction
// medals' EXP (which only battles add to), stores those that changed and
// returns their SC_17002. The login runs it before the medals are sent: a
// medal that takes up what the commander had starts from there.
func refreshTrophies(ctx context.Context, queries *db.Queries, commanderID uint32) ([]proto.Message, error) {
	values, err := counterTrophies(ctx, queries, commanderID, true, true, true)
	if err != nil {
		return nil, err
	}
	collection, err := collectionTrophies(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	maps.Copy(values, collection)
	stickers, err := stickerTrophies(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	maps.Copy(values, stickers)
	state, err := loadTrophyState(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	return storeTrophies(ctx, queries, commanderID, state.progress, values)
}

// trophiesAfterEvents updates the medals the events of a request count for:
// a sortie won, a daily mission claimed, a ship a stage dropped, and after a
// battle the EXP its ships earned for their faction's medal and what the
// archives hold now. The archives change outside of a battle too (a new ship,
// a gift, EXP Data Packs, the dorm), and the client only shows the progress
// it is sent.
func trophiesAfterEvents(ctx context.Context, queries *db.Queries, commanderID uint32, events []TaskEvent, archives bool) ([]proto.Message, error) {
	var wins, claims, drops bool
	exp := map[uint32]uint32{}
	for _, event := range events {
		switch event.SubType {
		case recordSubSortieWin:
			wins = true
		case TaskSubClaimTask:
			claims = true
		case TaskSubStageShip:
			drops = true
		case TaskSubSortieExp:
			archives = true
			if event.Nation != 0 {
				exp[event.Nation] += event.Count
			}
		}
	}
	if !wins && !claims && !drops && !archives {
		return nil, nil
	}
	values, err := counterTrophies(ctx, queries, commanderID, wins, claims, drops)
	if err != nil {
		return nil, err
	}
	state, err := loadTrophyState(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	// the EXP goes to the sub-medal of the faction medal's tier being won:
	// the first one not claimed
	for nationality, gained := range exp {
		for _, tier := range nationExpMedals()[nationality] {
			if state.claimed[tier[0]] == 0 {
				values[tier[1]] = state.progress[tier[1]] + gained
				break
			}
		}
	}
	if archives {
		collection, err := collectionTrophies(ctx, queries, commanderID)
		if err != nil {
			return nil, err
		}
		maps.Copy(values, collection)
	}
	return storeTrophies(ctx, queries, commanderID, state.progress, values)
}
