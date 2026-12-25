//go:build !core

package game

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Monopoly_FirstBoards: the boards of 2019 to 2021 have an event for each cell and
// what it gives; the gifts of the first one go round once the seven of the New Year are
// given, and the second one's are the Red Envelopes of its days.
func TestLocal_Monopoly_FirstBoards(t *testing.T) {
	tables, err := monopolyTables()
	if err != nil {
		t.Fatal(err)
	}
	for board := uint32(1); board <= 4; board++ {
		for _, icon := range []string{"icon_1", "icon_2", "icon_3", "icon_5", "icon_6"} {
			for range 60 {
				id := localMonopolyEvent(board, icon)
				event, known := tables.events[id]
				if !known {
					t.Fatalf("board %d, cell %s: no event %d", board, icon, id)
				}
				if event.Drop != 0 && len(localMonopolyDrops(event.Drop)) == 0 {
					t.Errorf("board %d, cell %s: the event %d gives nothing (%d)", board, icon, id, event.Drop)
				}
			}
		}
	}

	const newYear, spring, envelopes = 30071, 30309, 30315
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	gift := func(board, given uint32) []*protobuf.DROPINFO {
		t.Helper()
		config := openBoard(t, board)
		var drops []*protobuf.DROPINFO
		inTx(t, game, c.ID, func(tx *Tx) error {
			state := boardOf(t, game, c.ID, config)
			state.awards[0], state.awards[1] = given+1, given
			if err := tx.saveMonopoly(config, state); err != nil {
				return err
			}
			_, got, err := tx.operateMonopoly(config, 4, 0, time.Now())
			drops = got
			return err
		})
		return drops
	}
	for given, want := range map[uint32]*protobuf.DROPINFO{0: dropInfo(1, 1, 777), 6: dropInfo(1, 1, 1388), 8: dropInfo(1, 14, 5), 11: dropInfo(2, 20001, 1), 13: dropInfo(1, 14, 5)} {
		if got := gift(newYear, given); len(got) == 0 || !proto.Equal(got[0], want) {
			t.Errorf("the gift after %d gives %v, want %v", given, got, want)
		}
	}
	openTestActivity(t, envelopes, activityConfigs[envelopes].Type)
	if got := gift(spring, 0); len(got) != 1 || got[0].GetType() != dropTypeVItem || got[0].GetId() != openRedPacketItem(time.Now()) {
		t.Errorf("five rolls of 2020 give %v, want a Red Envelope", got)
	}
}

// TestLocal_LinksOfEvent_Draw: an event with a draw in place of a shop has it among its
// links: the button to the shop of Winter's Crown led to another event's.
func TestLocal_LinksOfEvent_Draw(t *testing.T) {
	const page, draw = "30081", 30087
	if !withRotationActive(t, rotationWith(t, draw)) {
		return
	}
	if got, _ := ClientDerived(time.Now())["activity_template"][page]["local_event"].(map[string]uint32); got["lottery"] != draw || got["shop"] != 0 {
		t.Errorf("%s: local_event %v, want the draw %d and no shop", page, got, draw)
	}
}

// TestLocal_Events_Bamboo: the page of The Cutest Companions! turns the bamboo into the
// points of the line chosen, up to what it lacks, and nothing else into them.
func TestLocal_Events_Bamboo(t *testing.T) {
	const line, bamboo, last = 914, 190, 6000
	if !withRotationActive(t, rotationWith(t, line)) {
		return
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	hold := func(resource, amount uint32) {
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(resource, amount) })
	}
	turn := func(resource uint32) *protobuf.SC_11203 {
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(line), Cmd: proto.Uint32(5), Arg1: proto.Uint32(resource)})
	}
	if turn(bamboo).GetResult() == 0 {
		t.Error("turned no bamboo")
	}
	hold(bamboo, 700)
	if r := turn(bamboo); r.GetResult() != 0 || len(r.GetNumber()) != 1 || r.GetNumber()[0] != 700 {
		t.Errorf("700 of bamboo: %v", r)
	}
	hold(bamboo, 6000)
	if r := turn(bamboo); r.GetResult() != 0 || len(r.GetNumber()) != 1 || r.GetNumber()[0] != last-700 {
		t.Errorf("6000 more: %v", r)
	}
	if got := stateOf(t, game, c.ID, activityConfigs[line]).Data1; got != last {
		t.Errorf("the line has %d points, want %d", got, last)
	}
	inTx(t, game, c.ID, func(tx *Tx) error {
		if left, err := tx.resourceAmount(bamboo); err != nil || left != 700 {
			t.Errorf("%d of bamboo left, %v, want 700", left, err)
		}
		return nil
	})
	if turn(bamboo).GetResult() == 0 || turn(ResourceGold).GetResult() == 0 {
		t.Error("a full line took more, or took gold")
	}
}

// eventItemsNotGiven are items of an event that nothing gives and nothing asks for.
var eventItemsNotGiven = map[uint32]string{
	59816: "Jigsaw D-4: the puzzle has fifteen pieces, and its board leaves that place empty",
	59605: "Mikasa Ship Model: the prize of the four repairs is the furniture of that name (17); no screen names the item",
}

// TestLocal_Rotation_EveryEventItemIsGiven: what an event of 2018 to 2021 asks for or plays
// with (the pieces of a puzzle, the dice of a board, the cards of a game, the envelopes)
// comes from something its rotation opens. Much of it is in no table of the client, which
// can only show it.
func TestLocal_Rotation_EveryEventItemIsGiven(t *testing.T) {
	items, err := gamedata.Table[struct {
		LinkID uint32 `json:"link_id"`
		Kind   uint32 `json:"virtual_type"`
		Name   string `json:"name"`
	}]("item_virtual_data_statistics")
	if err != nil {
		t.Fatal(err)
	}
	const (
		kindCounter  = 8 // the plays of a mini-game, which its page counts
		kindMaterial = 24
		kindFirework = 25
		kindTicket   = 101 // of the Stellar Prize Draw, which is no event
	)
	currencies, err := gamedata.Table[struct {
		Item uint32 `json:"itemid"`
	}]("player_resource")
	if err != nil {
		t.Fatal(err)
	}
	faces := map[uint32]bool{} // the ones that only show a currency
	for _, currency := range currencies {
		faces[currency.Item] = true
	}
	for _, rotation := range []string{"r01", "r02", "r03", "r04"} {
		t.Run(rotation, func(t *testing.T) {
			openRotation(t, rotation)
			now := time.Now()
			given := map[uint32]bool{}
			give := func(drops [][]uint32) {
				for _, drop := range drops {
					if len(drop) >= 2 && (drop[0] == dropTypeVItem || drop[0] == dropTypeItem) {
						given[drop[1]] = true
					}
				}
			}
			for _, config := range openActivities(now) {
				ids := gamedata.IDs(config.ConfigData)
				for _, id := range ids {
					give(taskConfigs[id].awards)
				}
				give(eventPages().pts[config.ConfigID].DropClient)
				switch config.Type {
				case activityTypeMiniGameHub:
					for _, drops := range miniGameStageDrops().hubs[config.ConfigID] {
						give(drops)
					}
					for id, game := range miniGames {
						if game.HubID == config.ConfigID {
							for _, drops := range miniGameStageDrops().games[id] {
								give(drops)
							}
						}
					}
				case activityTypeColoring:
					for _, id := range ids {
						give(coloringAwards[id].Drops)
					}
				case activityTypeNianBeast:
					give(nianAttackPrizes[config.ID])
				case activityTypeCardPairs, activityTypeLinkLink, activityTypeLotteryAward:
					for _, id := range ids {
						give(dailyGamePrizes[id])
					}
				case activityTypeBlackWhite:
					for _, drops := range blackWhitePrizes {
						give(drops)
					}
				case activityTypeMonopoly: // an envelope for each prize of its rolls
					if envelope := openRedPacketItem(now); envelope != 0 {
						given[envelope] = true
					}
				}
			}
			for _, goods := range eventPages().goods {
				if _, open := openActivity(goods.Activity, now); open {
					give([][]uint32{{goods.CommodityType, goods.CommodityID}})
				}
			}
			for activity, row := range puzzleClueRows() {
				if _, open := openActivity(activity, now); open {
					for _, clue := range row.Clues {
						given[clue.Piece] = true
					}
				}
			}
			for id, item := range items {
				if _, open := openActivity(item.LinkID, now); !open || item.LinkID == 0 || given[id] || faces[id] || slices.Contains([]uint32{kindCounter, kindMaterial, kindFirework, kindTicket}, item.Kind) {
					continue
				}
				if eventItemsNotGiven[id] == "" {
					t.Errorf("%d (%s), of %d: nothing gives it", id, item.Name, item.LinkID)
				}
			}
		})
	}
}

// TestLocal_Rotation_EveryPrizeExists: what the log-ins, the missions, the points, the shops and
// the mini-games of an event give is something today's client has. The ones that took
// another event's row gave what the client no longer knows, and the page didn't open.
func TestLocal_Rotation_EveryPrizeExists(t *testing.T) {
	tables := map[uint32]string{
		dropTypeItem: "item_data_statistics", dropTypeEquip: "equip_data_statistics", dropTypeShip: "ship_data_statistics",
		dropTypeFurniture: "furniture_data_template", dropTypeSkin: "ship_skin_template", dropTypeVItem: "item_virtual_data_statistics",
		dropTypeIconFrame: "item_data_frame", dropTypeChatFrame: "item_data_chat", dropTypeSpWeapon: "spweapon_data_statistics",
	}
	for _, rotation := range rotationIDs(t) {
		t.Run(rotation, func(t *testing.T) {
			if !withRotationActive(t, rotation) {
				return
			}
			known := map[uint32]map[uint32]json.RawMessage{}
			for kind, name := range tables {
				rows, err := gamedata.Table[json.RawMessage](name)
				if err != nil {
					t.Fatal(err)
				}
				known[kind] = rows
			}
			// an item that isn't in its table is one of the virtual ones [client: model/vo/item.lua getConfigData]
			for id, row := range known[dropTypeVItem] {
				known[dropTypeItem][id] = row
			}
			check := func(activity uint32, from string, drops [][]uint32) {
				for _, drop := range drops {
					if len(drop) < 2 || known[drop[0]] == nil {
						continue
					}
					if _, has := known[drop[0]][drop[1]]; !has {
						t.Errorf("%d, %s: %v is in no table of the client", activity, from, drop)
					}
				}
			}
			for _, config := range openActivities(time.Now()) {
				switch {
				case config.Type == activityType7DaysLogin:
					for day, drops := range loginDays(config) {
						check(config.ID, fmt.Sprintf("day %d", day+1), drops)
					}
				case config.Type == activityTypeMiniGameHub:
					check(config.ID, "the last prize", miniGameHub[config.ConfigID].ultimate)
				case rotationTaskTypes[config.Type]:
					for _, id := range checkIDs(config.ConfigData) {
						check(config.ID, fmt.Sprintf("mission %d", id), taskConfigs[id].awards)
					}
				case config.Type == activityTypePTBuff:
					check(config.ID, "points", eventPages().pts[config.ConfigID].DropClient)
				}
			}
			for id, goods := range eventPages().goods {
				// (an article without an item is one to choose from a list)
				if _, open := openActivity(goods.Activity, time.Now()); open && goods.CommodityID != 0 {
					check(goods.Activity, fmt.Sprintf("article %d", id), [][]uint32{{goods.CommodityType, goods.CommodityID}})
				}
			}
		})
	}
}

// TestLocal_Rotation_NoEmptyTabs: what a rotation opens and marks as shown has a page, its
// own or one of an event's core: without it, Events has a tab that opens nothing
// [ActivityMainScene:instanceActivityPage, loadActivityPanel].
func TestLocal_Rotation_NoEmptyTabs(t *testing.T) {
	rows, err := gamedata.Table[struct {
		IsShow   int             `json:"is_show"`
		PageInfo json.RawMessage `json:"page_info"`
		PageCore json.RawMessage `json:"page_core"`
	}]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	for _, rotation := range config.Rotations {
		for _, event := range rotation.Events {
			for _, id := range event.Activities {
				row := rows[id]
				var page struct {
					Class string `json:"class_name"`
				}
				var core string
				if row.IsShow <= 0 || json.Unmarshal(row.PageInfo, &page) == nil && page.Class != "" || json.Unmarshal(row.PageCore, &core) == nil && core != "" {
					continue
				}
				t.Errorf("%s, %s: the activity %d is shown and has no page", rotation.ID, event.Name, id)
			}
		}
	}
}

// TestLocal_DeletedEvents_StagePlaces: the client counts the place of a stage from the
// centre of its map [MapBuilderNormal:UpdateMapItem]. The rows of old clients counted it
// from the bottom left corner: with them some stage of each map is higher than any of
// the client's own, under the bar of the top or off the screen. Their texts are the ones
// of the release, too.
func TestLocal_DeletedEvents_StagePlaces(t *testing.T) {
	rows, err := gamedata.Table[struct {
		Name     string          `json:"name"`
		Profiles string          `json:"profiles"`
		X        json.RawMessage `json:"pos_x"` // a number, or its text
		Y        json.RawMessage `json:"pos_y"`
	}]("chapter_template")
	if err != nil {
		t.Fatal(err)
	}
	for id, row := range rows {
		x, _ := strconv.ParseFloat(strings.Trim(string(row.X), `"`), 64)
		y, _ := strconv.ParseFloat(strings.Trim(string(row.Y), `"`), 64)
		if x > 0.7 || x < -0.5 || y > 0.2 || y < -0.5 {
			t.Errorf("the stage %d (%s) is off its map: %v, %v", id, row.Name, x, y)
		}
		for _, letter := range row.Name + row.Profiles {
			if unicode.In(letter, unicode.Han, unicode.Hiragana, unicode.Katakana) {
				t.Errorf("the stage %d (%s) has a text that isn't in English", id, row.Name)
				break
			}
		}
	}
}
