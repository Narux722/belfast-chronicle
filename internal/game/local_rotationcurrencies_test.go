//go:build !core

package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_RetiredCurrencies_GivenAtLogin: what was claimed in a currency nothing
// reads comes as the one the game counts, once, and the points page of its event
// counts it.
func TestLocal_RetiredCurrencies_GivenAtLogin(t *testing.T) {
	settings, err := gamedata.Gameset()
	if err != nil {
		t.Fatal(err)
	}
	ticket := settings["skin_ticket"]
	const page = 30254 // Divergent Chessboard's points
	for _, test := range []struct {
		rotation string
		held     map[uint32]uint32
		want     map[uint32]uint32
		points   uint32
	}{
		// Aquilifer's Ballade paid 272, and other missions of r07 278 before
		{"r07", map[uint32]uint32{272: 2, 278: 5, ticket: 1}, map[uint32]uint32{ticket: 8, 272: 0, 278: 0}, 0},
		// Confluence of Nothingness paid 352 by its item
		{"r09", map[uint32]uint32{352: 3}, map[uint32]uint32{ticket: 3, 352: 0}, 0},
		// Divergent Chessboard's rerun paid 950, and its first run is the one that stays;
		// Visitors Dyed in Red's missions paid its Ema as another server's, 3106
		{"r01", map[uint32]uint32{110: 5400, 950: 100, 3106: 200, 106: 10}, map[uint32]uint32{110: 5500, 950: 0, 106: 210, 3106: 0}, 0},
		// the points of an event this rotation doesn't open stay as they are
		{"r07", map[uint32]uint32{110: 5400}, map[uint32]uint32{110: 5400, 950: 0}, 0},
	} {
		t.Run(test.rotation, func(t *testing.T) {
			openRotation(t, test.rotation)
			withValue(t, &rotationHeld, heldCurrencies(rotationEntry(t, test.rotation)))
			game := newGame(t)
			c := newTestCommander(t, game.DB, time.Now())
			for id, amount := range test.held {
				if err := game.DB.AddResource(t.Context(), db.AddResourceParams{CommanderID: c.ID, ResourceID: id, Amount: amount}); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				if err := game.localOnLogin(t.Context(), c.ID, nil, false); err != nil {
					t.Fatal(err)
				}
				have := resources(t, game, c.ID)
				for id, amount := range test.want {
					if have[id] != amount {
						t.Errorf("%d of %d, want %d", have[id], id, amount)
					}
				}
				rows := rowsOf(t, game.DB, "commander_activities", "activity_id", page)
				points := int64(0)
				if len(rows) == 1 {
					points = slotInt(rows[0]["data1"])
				}
				if points != int64(test.points) {
					t.Errorf("the points page counts %d, want %d", points, test.points)
				}
			}
		})
	}
}

// TestLocal_LeftCurrencies: what is left of a run no rotation opens is spent in the one
// that stays. The points of the second run of Rising of the Ship Heroes! (399) come as
// the first one's (281), once and without counting for its page, and buy in its shop;
// the UR vouchers of the first run of Turmoil in the Ninja Castle, kept as the item
// that shows them, as the ones its missions pay now. While a rotation opens the run
// they stay as they are.
func TestLocal_LeftCurrencies(t *testing.T) {
	const page, shop, outfit, vouchers = 4545, 4543, 1877, 65682
	config, r07 := rotationEntry(t, "r07")
	openRotation(t, "r07")
	withValue(t, &rotationHeld, heldCurrencies(config, r07))
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	if err := game.DB.AddResource(t.Context(), db.AddResourceParams{CommanderID: c.ID, ResourceID: 399, Amount: 7050}); err != nil {
		t.Fatal(err)
	}
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddVirtualItem(vouchers, 105) })
	for range 2 {
		inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.convertMysteryItems(); return err }) // the engine's part of the login
		if err := game.localOnLogin(t.Context(), c.ID, nil, false); err != nil {
			t.Fatal(err)
		}
		if have := resources(t, game, c.ID); have[281] != 7050 || have[399] != 0 {
			t.Errorf("%d of 281 and %d of 399, want 7050 and none", have[281], have[399])
		}
		items, err := game.DB.AdminListVirtualItems(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		have := map[uint32]uint32{}
		for _, row := range items {
			have[row.ItemID] = row.Amount
		}
		if have[221015] != 105 || have[vouchers] != 0 {
			t.Errorf("%d UR vouchers of the open shop and %d of the old ones, want 105 and none", have[221015], have[vouchers])
		}
	}
	if rows := rowsOf(t, game.DB, "commander_activities", "activity_id", page); len(rows) != 0 && slotInt(rows[0]["data1"]) != 0 {
		t.Errorf("the points page counts them: %v", rows)
	}
	buy := operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(shop), Cmd: proto.Uint32(1), Arg1: proto.Uint32(outfit), Arg2: proto.Uint32(1)})
	if have := resources(t, game, c.ID); buy.GetResult() != 0 || have[281] != 5050 {
		t.Errorf("a gear skin for 2000: result %d and %d points left, want 5050", buy.GetResult(), have[281])
	}

	// a file that still opens the second run
	config.Rotations = slices.Clone(config.Rotations)
	config.Rotations = append(config.Rotations, gamedata.RotationEntry{ID: "zz", Events: []gamedata.RotationEvent{{Name: "again", Activities: []uint32{5244, 5245, 5247, 5248}}}})
	if _, moved := heldCurrencies(config, r07)[399]; moved {
		t.Error("the points of a run a rotation opens are taken away")
	}
}

// TestLocal_Rotation_EveryCurrencyIsRead: in every rotation, each currency that a
// mission, a points page, a login page, a shop, a mini-game or a battle gives is
// charged or counted by something the rotation opens, or is one of every day. The ones
// that aren't resources are in TestLocal_Rotation_VirtualPrizesCount.
func TestLocal_Rotation_EveryCurrencyIsRead(t *testing.T) {
	settings, err := gamedata.Gameset()
	if err != nil {
		t.Fatal(err)
	}
	points, err := gamedata.Table[struct {
		Currency uint32     `json:"pt"`
		Drops    [][]uint32 `json:"drop_client"`
	}]("activity_event_pt")
	if err != nil {
		t.Fatal(err)
	}
	logins, err := gamedata.Table[struct {
		Drops [][]uint32 `json:"front_drops"`
	}]("activity_7_day_sign")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	paidByMissions := 0
	for _, id := range rotationIDs(t) {
		t.Run(id, func(t *testing.T) {
			openRotation(t, id)
			_, rotation := rotationEntry(t, id)
			retired, err := gamedata.RetiredCurrencies(rotation)
			if err != nil {
				t.Fatal(err)
			}
			read := map[uint32]bool{settings["skin_ticket"]: true}
			// an event whose window to spend them in is still missing says so in the file
			var waiting []struct {
				Activities []uint32 `json:"activities"`
			}
			_ = json.Unmarshal(rotation.Pending, &waiting)
			for _, event := range waiting {
				for _, id := range event.Activities {
					if config := activityConfigs[id]; config.Type == activityTypeLottery {
						for _, pool := range lotteryPoolIDs(config) {
							read[lotteryPools()[pool].ResourceType] = true
						}
					}
				}
			}
			given := map[uint32][]uint32{} // by whom
			give := func(from uint32, drops ...*protobuf.DROPINFO) {
				for _, drop := range drops {
					kind, id := placeholderDrop(drop.GetType(), drop.GetId())
					if kind == dropTypeResource && id >= 100 && !slices.Contains(given[id], from) {
						given[id] = append(given[id], from)
					}
				}
			}
			list := func(from uint32, drops [][]uint32) {
				for _, drop := range drops {
					if len(drop) >= 3 {
						give(from, dropInfo(drop[0], drop[1], drop[2]))
					}
				}
			}
			for _, config := range openActivities(now) {
				var client struct {
					Points uint32 `json:"pt_id"` // the page that shows it: Ryza's requests are stronger with it
				}
				_ = json.Unmarshal(activityClients()[config.ID], &client)
				read[client.Points] = true
				var turned ptConversion
				_ = json.Unmarshal(activityClients()[config.ID], &turned)
				read[turned.Resource] = true // a page turns it into points (ptconvert.go)
				switch config.Type {
				case activityTypeEventShop, activityTypeShopProgress:
				default:
					for _, task := range checkIDs(config.ConfigData) {
						for _, award := range taskConfigs[task].awards {
							if len(award) < 3 {
								continue
							}
							kind, currency := placeholderDrop(award[0], award[1])
							if to := retired[currency]; kind == dropTypeResource && to != 0 {
								currency = to // the active rotation's rules do it (internal/gamedata)
								paidByMissions++
							}
							give(config.ID, dropInfo(kind, currency, award[2]))
						}
					}
				}
				switch config.Type {
				case activityTypePTBuff, activityTypePTBuffMark2, activityTypePizzaPT:
					list(config.ID, points[config.ConfigID].Drops)
					read[points[config.ConfigID].Currency] = true
				case activityType7DaysLogin:
					list(config.ID, logins[config.ConfigID].Drops)
				case activityTypeBossBattleMark2: // a raid boss: its tickets and what its battles count
					boss := actBossConfigs()[config.ConfigID]
					read[boss.Ticket], read[boss.DamageResource] = true, true
					for stage := range activityBossDropRows() {
						if slices.Contains(boss.NormalStages, stage) || stage == boss.ExExpedition {
							give(config.ID, actBossDrops(actBossStage{config: boss}, stage, scoreS, true)...)
						}
					}
				case activityTypeMiniGameHub:
					if hub, ok := miniGameHub[config.ConfigID]; ok {
						for stage := range uint32(max(int(hub.RewardNeed), 7)) {
							if drops, ok := miniGameServerStage(hub, stage); ok {
								give(config.ID, drops...)
							}
						}
					}
				}
				switch config.Type {
				case activityTypeLottery: // what a draw of each pool costs
					for _, pool := range lotteryPoolIDs(config) {
						read[lotteryPools()[pool].ResourceType] = true
					}
				case activityTypePuzzleConnect: // what each piece of the jigsaw takes
					for _, id := range checkIDs(config.ConfigData) {
						if need := puzzleConnectRequests()[id].Need; len(need) >= 2 && need[0] == dropTypeResource {
							read[need[1]] = true
						}
					}
				case activityTypeBuildingBuff, activityTypeBuildingBuff2: // and each level of a building
					for _, id := range checkIDs(config.ConfigData) {
						for _, costs := range buildingConfigs()[id].Material {
							for _, cost := range costs {
								if len(cost) < 2 {
									continue
								}
								for resource, item := range materialResources() {
									if item == cost[1] {
										read[resource] = true
									}
								}
							}
						}
					}
				}
				for _, goods := range newServerShopGoods[config.Type] {
					read[goods.ResourceType] = true
				}
			}
			for _, goods := range eventPages().goods {
				if _, open := openActivity(goods.Activity, now); open {
					list(goods.Activity, [][]uint32{{goods.CommodityType, goods.CommodityID, goods.Num}})
					if goods.ResourceCategory == dropTypeResource {
						read[goods.ResourceType] = true
					}
				}
			}
			for _, template := range chapterTemplates {
				for _, expedition := range template.bosses {
					give(template.id, eventPTBattleDrops(template, expedition, true, now)...)
				}
			}
			for expedition := range eventPTTables() {
				give(expedition, eventPTTableDrops(expedition, 1, now)...)
			}
			for currency, from := range given {
				if !read[currency] {
					t.Errorf("%v give the resource %d, which nothing this rotation opens charges or counts", from, currency)
				}
			}
			t.Logf("%d currencies given, %d read", len(given), len(read))
		})
	}
	if paidByMissions < 50 {
		t.Errorf("only %d missions paid a currency nothing reads: the test proves little", paidByMissions)
	}
}

// TestLocal_Rotation_ItemOfTwoCurrencies: the Ema of Visitors Dyed in Red (r01) are an
// item two currencies have: its missions pay the one its shop charges.
func TestLocal_Rotation_ItemOfTwoCurrencies(t *testing.T) {
	if !withRotationActive(t, "r01") {
		return
	}
	const mission, ema = 10079, 106
	for _, award := range taskConfigs[mission].awards {
		if len(award) != 3 || award[0] != dropTypeResource || award[1] != ema {
			t.Errorf("the mission pays %v, and the shop charges %d", award, ema)
		}
	}
	charged := false
	for _, row := range eventPages().goods {
		charged = charged || row.Activity == 30013 && row.ResourceType == ema
	}
	if !charged {
		t.Error("the shop doesn't charge them")
	}
}
