package game

// motor: what the missions of Operation Siren's story, and of its research
// facilities, pay.
//
// Handing one in gives nothing (drop 0, handleWorldSubmitTask): its reward is a
// drop of the event that closes it, a server table the client only names
// (1003105 to 1003505 by chapter, 1004001 to 1004012 by facility). What the
// table holds is what the mission shows (show): 100 to 1,500 Operation Supply
// Coins by chapter, Special Item Tokens and repair packs. The CN and JP wikis
// list the same mission by mission, and in recordings of the official game the
// coins went up by just that at the end of each one.
//
// The event that closes a mission is the one that accepts the next one or
// fires the trigger it waits for (complete_condition 4 and 8), and its reward
// is the last drop it has (2-6's and 3-5's drop their boss's first). Every
// mission has one but "Chapter 1-1 Set Sail", which the CN wiki lists without a
// reward.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// worldPaidMissions are the missions with a reward and the drop that brings it.
var worldPaidMissions = sync.OnceValue(func() map[uint32]uint32 {
	closing := map[[2]uint32]uint32{} // the drop of the event that accepts a mission or fires a trigger
	for _, id := range slices.Sorted(maps.Keys(worldEvents)) {
		rewards := eventEffects(id, worldEffectDrop, worldEffectDropTreasure)
		if len(rewards) == 0 {
			continue
		}
		drop := paramUints(effectParams(rewards[len(rewards)-1]))
		if len(drop) == 0 {
			continue
		}
		for _, effect := range eventEffects(id, worldEffectAcceptTask) {
			if task := paramUints(effectParams(effect)); len(task) > 0 {
				closing[[2]uint32{worldTaskAccepted, task[0]}] = drop[0]
			}
		}
		for _, trigger := range eventTriggers(id) {
			closing[[2]uint32{worldTaskTrigger, trigger}] = drop[0]
		}
	}
	paid := map[uint32]uint32{}
	for id, config := range worldTasks {
		if config.Drop != 0 || len(config.Show) == 0 {
			continue
		}
		for _, param := range config.CompleteParameter {
			if drop := closing[[2]uint32{config.CompleteCondition, param}]; drop != 0 {
				paid[id] = drop
			}
		}
	}
	return paid
})

// worldMissionDrops are those rewards by the drop.
var worldMissionDrops = sync.OnceValue(func() map[uint32][][]uint32 {
	drops := map[uint32][][]uint32{}
	for id, drop := range worldPaidMissions() {
		drops[drop] = worldTasks[id].Show
	}
	return drops
})

// What the fleets and nodes of the story's maps give, 1003<chapter><kind>, no table
// nor wiki has. They are coins, in recordings of the official game: a "Pawn"
// fleet (01) 21 to 38 in chapters 1 and 2, 115 to 206 in 4 and 210 to 295 in 5; a
// large fleet (02) 71 to 79 in 1, 121 to 130 in 2, 712 to 744 in 4 and 1,063 to
// 1,363 in 5. Chapter 3's are between the others; a node (03) gives a "Pawn"
// fleet's, as one of chapter 5 did, and the boss of the chapter (04) a large
// fleet's, as chapter 1's.
var (
	worldStoryFleetCoins = [...]uint32{28, 32, 85, 145, 250}
	worldStoryLargeCoins = [...]uint32{75, 125, 400, 730, 1200}
)

// worldStoryCoins is the least and the most coins of such a drop, 0 for the
// others.
func worldStoryCoins(drop uint32) (lo, hi uint32) {
	chapter, kind := (drop-1003000)/100, drop%100
	if drop < 1003100 || chapter > uint32(len(worldStoryFleetCoins)) {
		return 0, 0
	}
	coins := worldStoryFleetCoins[chapter-1]
	switch kind {
	case 1, 3:
	case 2, 4:
		coins = worldStoryLargeCoins[chapter-1]
	default:
		return 0, 0
	}
	return coins * 85 / 100, coins * 115 / 100
}

// From 15 December 2026 until this server, those drops gave a handful of coins,
// and nothing else made up for it. Before that day the mission itself paid when
// it was handed in.
var worldMissionsUnpaidSince = uint32(time.Date(2026, time.December, 15, 23, 0, 0, 0, time.UTC).Unix())

// payMissionArrears gives a world made by one of those servers the rewards of
// the missions it closed without them, once, with a mail that says so. It tells
// whether it changed the world.
func (tx *Tx) payMissionArrears(state *worldState) (bool, error) {
	if state.MissionsPaid || !state.activated() {
		return false, nil
	}
	state.MissionsPaid = true
	var drops []*protobuf.DROPINFO
	missions := 0
	for i := range state.Tasks {
		task := &state.Tasks[i]
		if worldPaidMissions()[task.ID] == 0 {
			continue
		}
		config := worldTasks[task.ID]
		if task.SubmitTime == 0 && state.taskProgress(task) < config.CompleteParameterNum || task.SubmitTime != 0 && task.SubmitTime < worldMissionsUnpaidSince {
			continue
		}
		missions++
		for _, drop := range configDrops(config.Show) {
			drops = mergeDrop(drops, drop.GetType(), drop.GetId(), drop.GetNumber())
		}
	}
	if missions == 0 {
		return true, nil
	}
	logger.WithFields("World", logger.FieldValue("commander", tx.commanderID), logger.FieldValue("missions", missions)).Info("Operation Siren: the rewards these missions didn't give, given")
	mail := Mail{
		Title:  "Operation Siren mission rewards",
		Sender: "Command",
	}
	var items []string
	for _, drop := range drops {
		if drop.GetType() == dropTypeWorldItem {
			state.addItem(drop.GetId(), int64(drop.GetNumber()))
			items = append(items, fmt.Sprintf("%s x%d", worldItems[drop.GetId()].Name, drop.GetNumber()))
		} else if mailStorable(drop.GetType(), drop.GetId()) { // the client only counts it once claimed
			mail.Attachments = append(mail.Attachments, drop)
		}
	}
	mail.Content = fmt.Sprintf("Some Operation Siren missions you completed (%d) had not given their rewards. They are now in the operation's storage: %s.", missions, strings.Join(items, ", "))
	return true, tx.SendMail(mail)
}
