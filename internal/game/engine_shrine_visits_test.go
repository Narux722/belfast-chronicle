package game

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Shrine_EveryPageHasItsPrize: the seven wishes give the invitation of their
// year in every shrine page, and a page whose prize isn't known isn't taken as claimed.
func TestEngine_Shrine_EveryPageHasItsPrize(t *testing.T) {
	official(t)
	pages := 0
	for id, config := range activityConfigs {
		if config.Type != activityTypeShrine {
			continue
		}
		pages++
		if prize := shrinePrizes[id]; prize == 0 || !itemExists(prize) {
			t.Errorf("the shrine %d gives the item %d", id, prize)
		}
	}
	for _, prize := range shrinePrizes {
		if !itemExists(prize) {
			t.Errorf("the client has no item %d", prize)
		}
	}
	if pages == 0 {
		t.Fatal("no shrine page")
	}
	const page = 30300
	config := openFrom(t, page, activityTypeShrine, 8)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	inTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		state.Data2 = shrineDays
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	prize := shrinePrizes[page]
	delete(shrinePrizes, page)
	restore := func() { shrinePrizes[page] = prize }
	t.Cleanup(restore)
	claim := &protobuf.CS_11202{ActivityId: proto.Uint32(page), Cmd: proto.Uint32(1)}
	if reply := operate(t, game, c.ID, claim); reply.GetResult() == 0 || stateOf(t, game, c.ID, config).Data1 != 0 {
		t.Errorf("without a known prize: result %d, taken %d", reply.GetResult(), stateOf(t, game, c.ID, config).Data1)
	}
	restore()
	if reply := operate(t, game, c.ID, claim); reply.GetResult() != 0 || len(reply.GetAwardList()) != 1 || reply.GetAwardList()[0].GetId() != prize {
		t.Errorf("the prize: %v", reply)
	}
}

// TestEngine_Shrine_VisitsComeFromPlaying: the first shrines give a visit for each game
// of their hub played (two, where the row says so) and none by the day; one whose visits
// came by the day keeps the ones of the games it had played.
func TestEngine_Shrine_VisitsComeFromPlaying(t *testing.T) {
	official(t)
	checked := 0
	for id, shrine := range miniGames {
		if !shrineByPlaying(shrine) {
			if shrine.Type == miniGameTypeShrineShips && shrine.shrineWishes == 0 {
				t.Errorf("the shipgirls' shrine %d gives no card", id)
			}
			continue
		}
		checked++
		game := newGame(t)
		c := newTestCommander(t, game.DB, time.Now())
		hub, visits := miniGameHub[shrine.HubID], shrine.shrineVisits()
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGold, 10000) })
		left := func(now time.Time) uint32 {
			t.Helper()
			var data *protobuf.MINIGAMEDATA
			inTx(t, game, c.ID, func(tx *Tx) (err error) {
				data, err = miniGameSpecialOp(tx, shrine, true, []uint32{id, miniGameRequestFetch}, now)
				return err
			})
			return data.GetDatas()[0]
		}
		wish := func() error {
			_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) error {
				_, err := miniGameSpecialOp(tx, shrine, true, []uint32{id, miniGameRequestSave, shrine.shrineBuffs[0]}, time.Now())
				return err
			})
			return err
		}
		if got := left(time.Now()); got != 0 {
			t.Errorf("shrine %d: %d visits without playing", id, got)
		}
		if err := wish(); !errors.Is(err, errRefused) {
			t.Errorf("shrine %d: a wish without visits: %v", id, err)
		}
		inTx(t, game, c.ID, func(tx *Tx) error { return tx.addShrineVisits(hub, false) })
		if got := left(time.Now().AddDate(0, 0, 1)); got != visits {
			t.Errorf("shrine %d: %d visits the day after a game, want %d", id, got, visits)
		}
		if err := wish(); err != nil {
			t.Errorf("shrine %d: %v", id, err)
		}
		if got := left(time.Now()); got != visits-1 {
			t.Errorf("shrine %d: %d visits after a wish, want %d", id, got, visits-1)
		}
		// by the day, as before
		inTx(t, game, c.ID, func(tx *Tx) error {
			for used := range uint32(3) {
				if used == 0 {
					if err := tx.OpenMiniGameHub(tx.ctx, db.OpenMiniGameHubParams{CommanderID: c.ID, HubID: hub.ID}); err != nil {
						return err
					}
				}
				if _, err := tx.CompleteMiniGameStage(tx.ctx, db.CompleteMiniGameStageParams{CommanderID: c.ID, HubID: hub.ID, UsedCnt: used}); err != nil {
					return err
				}
			}
			return tx.SaveMiniGameData(tx.ctx, db.SaveMiniGameDataParams{CommanderID: c.ID, GameID: id, CountDay: 1})
		})
		for range 2 {
			if got := left(time.Now()); got != 3*visits {
				t.Errorf("shrine %d: %d visits after three games played before, want %d", id, got, 3*visits)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no shrine of the first ones")
	}
}
