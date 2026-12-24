//go:build !core

package game

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Rotation_NoMissionTakenForNothing: a mission that names a drop list of the
// official server gives something: one with nothing to give is claimed all the same, and
// its prize is lost (the invitation of Operation Vacation!).
func TestLocal_Rotation_NoMissionTakenForNothing(t *testing.T) {
	rows, err := gamedata.Table[struct {
		Award uint32 `json:"award"`
	}]("task_data_template")
	if err != nil {
		t.Fatal(err)
	}
	missions := 0
	for id, rotation := range openedByRotations(t) {
		config := activityConfigs[id]
		if !rotationTaskTypes[config.Type] {
			continue
		}
		for _, task := range checkIDs(config.ConfigData) {
			if rows[task].Award == 0 || taskConfigs[task].SubType == taskSubVitems { // the villa's fleets bring its own things (holidayvilla.go)
				continue
			}
			missions++
			if len(configDrops(taskConfigs[task].awards)) == 0 {
				t.Errorf("%s, activity %d: the mission %d names the drop %d and gives nothing", rotation, id, task, rows[task].Award)
			}
		}
	}
	if missions < 1000 {
		t.Errorf("only %d missions looked at", missions)
	}
}

// gathered is what the open activities give once each, by kind and id: their missions,
// log-ins, points, coloring books, mini-games, puzzles, boards and onsens. What a day
// gives again counts once.
func gathered(t *testing.T, now time.Time) map[[2]uint32]uint32 {
	t.Helper()
	logins, err := gamedata.Table[struct {
		Drops [][]uint32 `json:"front_drops"`
	}]("activity_7_day_sign")
	if err != nil {
		t.Fatal(err)
	}
	given := map[[2]uint32]uint32{}
	give := func(times uint32, drops ...*protobuf.DROPINFO) {
		for _, drop := range drops {
			given[[2]uint32{drop.GetType(), drop.GetId()}] += times * drop.GetNumber()
		}
	}
	done := map[uint32]bool{}
	for _, config := range openActivities(now) {
		if rotationTaskTypes[config.Type] {
			for _, task := range checkIDs(config.ConfigData) {
				if !done[task] {
					done[task] = true
					give(1, configDrops(taskConfigs[task].awards)...)
				}
			}
		}
		switch config.Type {
		case activityType7DaysLogin:
			give(1, configDrops(logins[config.ConfigID].Drops)...)
		case activityTypePTBuff, activityTypePTBuffMark2:
			give(1, configDrops(eventPages().pts[config.ConfigID].DropClient)...)
		case activityTypeColoring:
			var pairs [][]uint32
			if err := json.Unmarshal(config.ConfigData, &pairs); err != nil {
				t.Fatal(config.ID, err)
			}
			for _, pair := range pairs {
				give(1, coloringAwards[argAt(pair, 1)].draw()...)
			}
		case activityTypeMiniGameHub:
			hub := miniGameHub[config.ConfigID]
			for round := range hub.RewardNeed {
				give(1, miniGameRound(hub, nil, round)...)
			}
			final, _ := miniGameFinal(hub)
			give(1, configDrops(final)...)
		case activityTypePuzzle:
			if tables, err := puzzleData(); err == nil {
				give(uint32(len(tables.rows[config.ID].pieces())), configDrops(puzzleClueRows()[config.ID].Placed)...)
			}
		case activityTypeHotSpring:
			if rules := hotSpringRulesOf(config); rules.gives != 0 {
				give(rules.openable, dropInfo(dropTypeResource, rules.gives, 1))
			}
		case activityTypeWorldInPicture: // a chest, an envelope of the resort open
			_, board := worldPictureGridOf(config)
			for item, resort := range redPacketItems() {
				if _, open := openActivity(resort, now); open {
					give(uint32(len(board.Box)), dropInfo(dropTypeVItem, item, 1))
				}
			}
		case activityTypeMonopoly: // the envelope of every few rolls (monopoly.go)
			tables, err := monopolyTables()
			if err != nil {
				t.Fatal(err)
			}
			row := tables.configs[config.ConfigID]
			if len(row.DropTimes) == 0 || row.RewardTime == 0 || len(gamedata.IDs(row.Reward)) > 0 {
				continue
			}
			for item, resort := range redPacketItems() {
				if _, open := openActivity(resort, now); open {
					give(row.DropTimes[0]/row.RewardTime, dropInfo(dropTypeVItem, item, 1))
				}
			}
		}
	}
	return given
}

// TestLocal_Rotation_LastPrizeIsReached: what the activities of a rotation give is enough
// for the last prize of what counts it: the envelopes of a Manjuu Resort, the pigments of a
// coloring book, the vouchers of a souvenir shop; and something gives the passes a raid
// boss's EX battle takes. The resort of 2024 stopped at 24 envelopes of 25, and nothing
// gave the onsen's vouchers.
func TestLocal_Rotation_LastPrizeIsReached(t *testing.T) {
	resorts, books, shops, bosses := 0, 0, 0, 0
	for _, rotation := range rotationIDs(t) {
		t.Run(rotation, func(t *testing.T) {
			openRotation(t, rotation)
			now := time.Now()
			given := gathered(t, now)
			for _, config := range openActivities(now) {
				switch config.Type {
				case activityTypeRedPackets:
					if redPacketSkins[config.ID][1] == 0 {
						continue
					}
					resorts++
					envelopes := uint32(0)
					for item, resort := range redPacketItems() { // another year's go to the one open
						if to, ok := runningOfType(resort, activityTypeRedPackets, now); ok && to.ID == config.ID {
							envelopes += given[[2]uint32{dropTypeVItem, item}]
						}
					}
					if envelopes < redPacketTotal {
						t.Errorf("%d: %d Red Envelopes, and its last outfit takes %d", config.ID, envelopes, redPacketTotal)
					}
				case activityTypeColoring:
					books++
					var pairs [][]uint32
					if err := json.Unmarshal(config.ConfigData, &pairs); err != nil {
						t.Fatal(config.ID, err)
					}
					needed := map[uint32]uint32{}
					for _, pair := range pairs {
						picture := coloringGroups[argAt(pair, 0)]
						if picture.customised() {
							continue
						}
						for _, cell := range picture.Cells {
							needed[picture.ColorIDList[cell[2]-1]]++
						}
					}
					for pigment, cells := range needed {
						if got := given[[2]uint32{dropTypeVItem, pigment}]; got < cells {
							t.Errorf("%d: its pictures take %d of the pigment %d and the missions give %d", config.ID, cells, pigment, got)
						}
					}
				case activityTypeShopProgress:
					shops++
					price := map[[2]uint32]uint32{}
					for _, id := range gamedata.IDs(config.ConfigData) {
						goods := eventPages().goods[id]
						price[[2]uint32{goods.ResourceCategory, goods.ResourceType}] += goods.ResourceNum * goods.NumLimit
					}
					for currency, whole := range price {
						if given[currency] < whole {
							t.Errorf("%d: the whole shop takes %d of %v and the rotation gives %d", config.ID, whole, currency, given[currency])
						}
					}
				case activityTypeBossBattleMark2:
					boss := actBossConfigs()[config.ConfigID]
					if boss.Ticket == 0 || boss.ExExpedition == 0 {
						continue
					}
					bosses++
					if given[[2]uint32{dropTypeResource, boss.Ticket}] == 0 {
						t.Errorf("%d: nothing gives the pass %d of its EX battle", config.ID, boss.Ticket)
					}
				}
			}
		})
	}
	if resorts < 5 || books < 12 || shops < 2 || bosses < 9 {
		t.Errorf("only %d resorts, %d coloring books, %d souvenir shops and %d raid bosses", resorts, books, shops, bosses)
	}
}

// TestLocal_MiniGames_ScreenShowsTheRounds: a mini-game's screen lists what its rounds
// give also when the client's row has another run's list, and the rest of the row stays.
func TestLocal_MiniGames_ScreenShowsTheRounds(t *testing.T) {
	shown := map[string]map[string]any{}
	clientMiniGameRounds(func(table, key, field string, value any) {
		if table != "mini_game" || field != "simple_config_data" {
			t.Errorf("%s[%s].%s", table, key, field)
		}
		shown[key] = value.(map[string]any)
	})
	looked := 0
	for id, game := range miniGames {
		rounds, ofHub := miniGameStageDrops().hubs[game.HubID]
		if !ofHub || len(game.stages) == 0 {
			continue
		}
		looked++
		list := game.stages
		if row, changed := shown[strconv.FormatUint(uint64(id), 10)]; changed {
			var had map[string]json.RawMessage
			if err := json.Unmarshal(game.SimpleConfigData, &had); err != nil {
				t.Fatal(id, err)
			}
			for key := range had {
				if _, kept := row[key]; !kept {
					t.Errorf("game %d: the row lost %q", id, key)
				}
			}
			if named, ok := row["drop_ids"].([][]uint32); ok {
				list = named
			} else {
				list = row["drop"].([][]uint32)
			}
		}
		for n, drops := range rounds {
			if n >= len(list) || !slices.Equal(list[n], drops[0]) {
				t.Errorf("game %d, round %d: the screen shows %v and it gives %v", id, n+1, list, drops)
				break
			}
		}
	}
	if looked < 3 || shown["66"] == nil {
		t.Errorf("%d games looked at, %d changed", looked, len(shown))
	}
}

// TestLocal_MiniGames_ScreensOfThe2021Runs: with the rotation of 2021, whose rules bind
// Juju Wrangler to its first hub, its screen shows the prizes of that run, and Manjuu
// Salvaging Crew's too.
func TestLocal_MiniGames_ScreensOfThe2021Runs(t *testing.T) {
	if !withRotationActive(t, "r05") {
		return
	}
	rows := ClientDerived(time.Now())["mini_game"]
	for game, want := range map[string][]uint32{"28": {dropTypeItem, 59798, 1}, "30": {dropTypeResource, ResourceGold, 300}} {
		row, _ := rows[game]["simple_config_data"].(map[string]any)
		list, ok := row["drop"].([][]uint32)
		if !ok {
			list, ok = row["drop_ids"].([][]uint32)
		}
		if !ok || len(list) != 7 || !slices.Equal(list[1], want) {
			t.Errorf("game %s: the screen gets %v, want %v on the second day", game, row, want)
		}
	}
}

// TestLocal_Monopoly_FurnitureOfTheRace: the fourth lap of the races of 2020 and 2022
// gives their car.
func TestLocal_Monopoly_FurnitureOfTheRace(t *testing.T) {
	for board, car := range map[uint32]uint32{3: 66122, 7: 233} {
		for lap := uint32(1); lap <= 5; lap++ {
			want := uint32(0)
			if lap == 4 {
				want = 1
			}
			if got := givenOf(localMonopolyStart(board, lap), dropTypeFurniture, car); got != want {
				t.Errorf("board %d, lap %d: %d of the car %d, want %d", board, lap, got, car, want)
			}
		}
	}
}
