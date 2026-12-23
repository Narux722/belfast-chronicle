package game

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protocol"
)

// emptied is a handler run with a request that has nothing in it.
type emptied struct {
	packet int
	run    func(client *connection.Client) error
}

func emptyRequest[Req any, PReq interface {
	*Req
	proto.Message
}](fn func(client *connection.Client, req PReq) error) emptied {
	packet, err := protocol.ClientPacketID(PReq(new(Req)))
	if err != nil {
		panic(err)
	}
	return emptied{packet, func(client *connection.Client) error { return fn(client, PReq(new(Req))) }}
}

// listRequests are the handlers of the requests made of lists alone, which
// the client can send empty.
func listRequests(game *Game) []emptied {
	return []emptied{
		emptyRequest(game.handleTracking),
		emptyRequest(game.handleChangeSecretaries),
		emptyRequest(game.handleStoryList),
		emptyRequest(game.handleJuusPosts),
		emptyRequest(game.handleJuusTopicsRead),
		emptyRequest(game.handleJuusActivateTopics),
		emptyRequest(game.handleRetireShips),
		emptyRequest(game.handleChangeRandomFlagships),
		emptyRequest(game.handleGetPhantomQuestProgress),
		emptyRequest(game.handleLoveLetterLevelReward),
		emptyRequest(game.handleRealizeLoveLetterGift),
		emptyRequest(game.handleStartWorldChapterAuto),
		emptyRequest(game.handleDestroyEquipments),
		emptyRequest(game.handleSellItems),
		emptyRequest(game.handleQuickExchangeBlueprint),
		emptyRequest(game.handleExerciseFleet),
		emptyRequest(game.handleThemePreviews),
		emptyRequest(game.handleUpdateTaskProgress),
		emptyRequest(game.handleSubmitTasks),
		emptyRequest(game.handleSubmitWeeklyTasks),
		emptyRequest(game.handleUpdateActivityTaskProgress),
		emptyRequest(game.handleIslandOpenFlags),
		emptyRequest(game.handleIslandShopBuy),
		emptyRequest(game.handleIslandTaskAccept),
		emptyRequest(game.handleIslandTaskSubmitAll),
		emptyRequest(game.handleIslandAchievementAward),
		emptyRequest(game.handleIslandAchievementRecords),
		emptyRequest(game.handleIslandExchange),
		emptyRequest(game.handleIslandSignInInvite),
		emptyRequest(game.handleIslandGiftTags),
		emptyRequest(game.handleIslandSettingFlags),
		emptyRequest(game.handleIslandCardAchievements),
		emptyRequest(game.handleIslandBookUnlock),
		emptyRequest(game.handleIslandBookPoints),
		emptyRequest(game.handleIslandTicketRemoveExpired),
		emptyRequest(game.handleIslandCommanderDressRead),
		emptyRequest(game.handleIslandShipDressRead),
		emptyRequest(game.handleLimitChallengeAward),
		emptyRequest(game.handleEducatePlans),
		emptyRequest(game.handleApartmentEvents),
		emptyRequest(game.handleMailTitles),
		emptyRequest(game.handleWorldShipRepair),
		emptyRequest(game.handleWorldFleetRedeploy),
		emptyRequest(game.handleWorldTriggerDailyTask),
		emptyRequest(game.handleWorldAchieve),
		emptyRequest(game.handleMetaPTData),
		emptyRequest(game.handleCacheBossHP),
		emptyRequest(game.handleBatchGetPlayers),
		emptyRequest(game.handleGuildUpdateAssaultFleet),
		emptyRequest(game.handleGuildBossFleets),
		emptyRequest(game.handleSubmitGuildReports),
		emptyRequest(game.handleGuildNodeAnimation),
		emptyRequest(game.handleMetaTacticsInfo),
		emptyRequest(game.handleSetFleetTechAttrs),
	}
}

// unansweredLists are the ones no handler takes: the client doesn't send them.
var unansweredLists = []int{26105, 33405, 34503}

// wholeListTables are what an empty request does change, by packet: its list
// replaces the one there was, and the client leaves its own empty on result 0.
var wholeListTables = map[int][]string{
	11720: {"commander_juus_topics"},                                       // every chat topic read (InstagramChatProxy:SetAllTopicsReaded)
	12404: {"commander_love_letter_gifts", "commander_love_letter_medals"}, // no gift recorded (LoveLetterProxy:UpdateRealizeGift)
	21338: {"commander_islands"},                                           // no achievement on the island's card
	64009: {"fleet_tech_attrs"},                                            // every bonus at its maximum
}

// TestEngine_EmptyRequests: a request with an empty list, from a commander who
// has what it is about, answers without an error and takes nothing: no row
// goes or changes but the list the request replaces (wholeListTables), and
// asking again changes nothing more.
func TestEngine_EmptyRequests(t *testing.T) {
	game := newGame(t)
	requests := listRequests(game)
	var known []int
	for _, request := range requests {
		known = append(known, request.packet)
	}
	known = append(known, unansweredLists...)
	slices.Sort(known)
	var lists []int
	for id := 10000; id < 100000; id++ {
		if msg := protocol.ClientMessage(id); msg != nil && proto.CheckInitialized(msg.ProtoReflect().New().Interface()) == nil {
			lists = append(lists, id)
		}
	}
	if !slices.Equal(known, lists) {
		t.Fatalf("the requests made of lists alone are %v, the test knows %v", lists, known)
	}

	c := newTestCommander(t, game.DB, time.Now())
	withLists(t, game, c.ID)
	left := maps.Clone(wholeListTables)
	for _, request := range requests {
		before := databaseRows(t, game.DB)
		for _, turn := range []string{"once", "again"} {
			client := fakeClient(c.ID)
			if err := request.run(client); err != nil {
				t.Errorf("CS_%d, %s: %v", request.packet, turn, err)
			}
			after := databaseRows(t, game.DB)
			for table, rows := range before {
				gone := 0
				for row, count := range rows {
					gone += max(count-after[table][row], 0)
				}
				switch {
				case gone == 0:
				case turn == "once" && slices.Contains(wholeListTables[request.packet], table):
					delete(left, request.packet)
				default:
					t.Errorf("CS_%d, %s: %d rows of %s went or changed", request.packet, turn, gone, table)
				}
			}
			if turn == "again" && !reflect.DeepEqual(before, after) {
				t.Errorf("CS_%d, again: something new was kept", request.packet)
			}
			before = after
		}
	}
	if len(left) != 0 {
		t.Errorf("the test has no list for %v to replace", left)
	}
}

// withLists gives a commander what the requests are about: secretaries, a
// defense fleet, ships in the random pool, gear, items, a recorded gift, a
// chat topic, Fleet Technology bonuses, an island with its card and a sortie
// in Operation Siren.
func withLists(t *testing.T, game *Game, commanderID uint32) {
	t.Helper()
	worldOfTest(t, game, commanderID, 0)
	inTx(t, game, commanderID, func(tx *Tx) error {
		ctx := tx.ctx
		var ships []uint32
		for _, template := range []uint32{201011, 205011} {
			info, err := tx.AddShip(template)
			if err != nil {
				return err
			}
			ships = append(ships, info.GetId())
			if err := tx.SetShipRandomFlag(ctx, db.SetShipRandomFlagParams{RandomFlag: true, ID: info.GetId(), CommanderID: commanderID}); err != nil {
				return err
			}
		}
		if err := tx.AddEquipment(3660, 1); err != nil {
			return err
		}
		if err := tx.AddItem(chapterAutoExpBook, 10); err != nil {
			return err
		}
		now := time.Now()
		exercise, err := loadExercise(ctx, tx.Queries, commanderID, now)
		if err != nil {
			return err
		}
		exercise.Vanguard, exercise.Main = ships[:1], ships[1:]
		if err := saveExercise(ctx, tx.Queries, exercise); err != nil {
			return err
		}
		key := slices.SortedFunc(maps.Keys(loveGiftOwners), func(a, b loveGiftKey) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) })[0]
		year := slices.Min(slices.Collect(maps.Keys(loveGiftOwners[key])))
		gift := db.AddLoveLetterGiftParams{CommanderID: commanderID, ItemID: key.item, GroupID: key.group, Year: year}
		if err := tx.AddLoveLetterGift(ctx, gift); err != nil {
			return err
		}
		owner := loveGiftOwners[key][year]
		if err := tx.SetLoveLetterMedal(ctx, db.SetLoveLetterMedalParams{CommanderID: commanderID, GroupID: owner, Exp: loverCharacters[owner].ExpUp, Level: 1}); err != nil {
			return err
		}
		topic := slices.Min(slices.Collect(maps.Keys(juusTopicConfigs)))
		if _, err := tx.ActivateJuusTopic(ctx, db.ActivateJuusTopicParams{CommanderID: commanderID, TopicID: topic, OpTime: uint32(now.Unix())}); err != nil {
			return err
		}
		if err := tx.AddFleetTechAttr(ctx, db.AddFleetTechAttrParams{CommanderID: commanderID, ShipType: 1, AttrType: 1, SetValue: 0}); err != nil {
			return err
		}
		island, err := tx.island()
		if err != nil {
			return err
		}
		islandShipsDaily(island, serverNow()) // the day's mark, set by whatever comes first
		social, err := island.social()
		if err != nil {
			return err
		}
		social.Groups = []uint32{1}
		return island.setSocial(social)
	})
}

// databaseRows are the rows of every table, each with how many like it there
// are.
func databaseRows(t *testing.T, store *db.Store) map[string]map[string]int {
	t.Helper()
	conn := (*sql.DB)(reflect.ValueOf(store).Elem().FieldByName("conn").UnsafePointer())
	query := func(statement string) [][]any {
		rows, err := conn.QueryContext(context.Background(), statement)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var all [][]any
		for rows.Next() {
			row, into := make([]any, len(columns)), make([]any, len(columns))
			for i := range row {
				into[i] = &row[i]
			}
			if err := rows.Scan(into...); err != nil {
				t.Fatal(err)
			}
			all = append(all, row)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return all
	}
	found := map[string]map[string]int{}
	for _, table := range query("SELECT name FROM sqlite_master WHERE type = 'table'") {
		name := fmt.Sprint(table[0])
		found[name] = map[string]int{}
		for _, row := range query(`SELECT * FROM "` + name + `"`) {
			found[name][fmt.Sprintf("%v", row)]++
		}
	}
	return found
}
