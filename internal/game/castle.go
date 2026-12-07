package game

// motor: the castle investigation (activity type 106, CASTLE): 5055,
// "A Bump in the Rainy Night" (2023-11), with its dice.
//
// What the client fixes [cliente: view/activity/castlemainscene.lua,
// subpages/castleptpage.lua; controller/command/activity/
// castleactivitycommand.lua; gametip roll_gametip; model/vo/drop.lua
// (virtual_type 99, which the client doesn't add)]:
//   - config_data is {the first story, a drop, the chapters {{a}, {c, b}}}:
//     the stories in order are a, b, c of each chapter (b the game over: the
//     second of each three, CastlePtPage lists them). data1 is the furthest
//     story unlocked: the scene opens every story up to it; data2 the dice;
//   - CS_11202 cmd 3 (arg1 the first story, once the scene finds it unread)
//     gives the first die: the scene shows it itself (8, 59496, 1);
//   - cmd 1 rolls: number is {the roll, data1 as it becomes}. 50 or less is a
//     success (the client takes a die then), more a failure (5 or less and 95
//     or more only change the banner). "When your roll succeeds, you unlock 2
//     new searchable areas, while if it fails, you only unlock 1... If you get
//     a game over... this will not count as a Die Roll": a success opens the
//     chapter's three stories (a is in a room open already), a failure up to
//     its game over, and the die stays;
//   - cmd 2 (arg1 a story) is asked before a story plays: number {data1};
//   - the dice are the virtual item of the activity (virtual_type 99, 59496):
//     the kills' page pays one per target as an item of that id, and the
//     client adds none itself, so the activity comes back (SC_11201).
//
// The roll is a d100 (the scene spins two ten-sided dice).

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeCastle = 106 // ACTIVITY_TYPE_CASTLE
	vitemTypeCastleDie = 99  // item_virtual_data_statistics.virtual_type
	castleRollSuccess  = 50  // CastleActivityCommand: number[1] <= 50
)

var (
	errCastleFirst = refusal{"not the castle's first story, or its die was given", resultFailed}
	errCastleRoll  = refusal{"no die left, or the castle is all open", resultFailed}
	errCastleStory = refusal{"not a story the castle has open", resultFailed}
)

// castleRules is config_data: the first story and the stories in the scene's
// order (a, b, c of each chapter).
type castleRules struct {
	first   uint32
	stories []uint32
}

func castleRulesOf(config activityConfig) castleRules {
	var data []json.RawMessage
	rules := castleRules{}
	if json.Unmarshal(config.ConfigData, &data) != nil || len(data) < 3 {
		return rules
	}
	_ = json.Unmarshal(data[0], &rules.first)
	var chapters [][][]uint32
	_ = json.Unmarshal(data[2], &chapters)
	for _, chapter := range chapters {
		if len(chapter) < 2 || len(chapter[0]) < 1 || len(chapter[1]) < 2 {
			continue
		}
		// CastleMainScene:InitData: iter[1][1], iter[2][2], iter[2][1]
		rules.stories = append(rules.stories, chapter[0][0], chapter[1][1], chapter[1][0])
	}
	return rules
}

// castleDice are the dice (virtual_type 99), by item: their castle.
var castleDice = sync.OnceValue(func() map[uint32]uint32 {
	rows, _ := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	dice := map[uint32]uint32{}
	for id, row := range rows {
		if row.VirtualType == vitemTypeCastleDie && activityConfigs[row.LinkID].Type == activityTypeCastle {
			dice[id] = row.LinkID
		}
	}
	return dice
})

// addCastleDice is a drop of a castle's die: its data2 while the castle runs
// (told to the client, which adds none itself), kept as any other virtual
// item otherwise.
func (tx *Tx) addCastleDice(id, count uint32, now time.Time) error {
	config, open := openActivity(castleDice()[id], now)
	if !open {
		return tx.AddVirtualItem(id, count)
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	state.Data2 += count
	if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
		return err
	}
	stop := uint32(0)
	if !config.Time.End.IsZero() {
		stop = uint32(config.Time.End.Unix())
	}
	tx.pushAfterReply(&protobuf.SC_11201{ActivityInfo: activityInfo(config, state, stop, nil)})
	return nil
}

// castleStart is data1 from the start: the first story of chapter 1, whose
// room is open before any roll (CastleMainScene:InitData lists the stories up
// to data1 as explorable; with 0 none is, the Castle000 guide points to a room
// without its mark and the first roll opened 3 rooms instead of "2 new
// searchable areas": auditoría estática B, M1).
func castleStart(rules castleRules, data1 uint32) uint32 {
	if data1 == 0 && len(rules.stories) > 0 {
		return rules.stories[0]
	}
	return data1
}

// castleInfo is the page's data1 from the start (castleStart).
func castleInfo(config activityConfig, info *protobuf.ACTIVITYINFO) {
	info.Data1 = proto.Uint32(castleStart(castleRulesOf(config), info.GetData1()))
}

// castleOperation is the castle's CS_11202.
func (game *Game) castleOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(ctx, client, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		rules := castleRulesOf(config)
		state.Data1 = castleStart(rules, state.Data1)
		at := slices.Index(rules.stories, state.Data1) + 1
		switch req.GetCmd() {
		case 3:
			if req.GetArg1() != rules.first {
				return errCastleFirst
			}
			if state.Data3 != 0 {
				// asked again (the game was closed during the intro): 0, without
				// another die (auditoría estática B, B1)
				return nil
			}
			state.Data3 = 1
			if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
				return err
			}
			for die, castle := range castleDice() {
				if castle == config.ID {
					return tx.addCastleDice(die, 1, time.Now())
				}
			}
			return nil
		case 1:
			if state.Data2 == 0 || at >= len(rules.stories) {
				return errCastleRoll
			}
			// the chapter the roll is for: the next one once a chapter is all
			// open, the same one after its game over
			chapter := (at + 2) / 3
			if at%3 == 0 {
				chapter = at/3 + 1
			}
			roll := uint32(rand.IntN(100) + 1)
			if roll <= castleRollSuccess {
				state.Data1 = rules.stories[chapter*3-1]
				state.Data2--
			} else {
				state.Data1 = rules.stories[chapter*3-2]
			}
			reply.Number = []uint32{roll, state.Data1}
			return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
		case 2:
			if story := slices.Index(rules.stories, req.GetArg1()) + 1; story == 0 || story > at {
				return errCastleStory
			}
			reply.Number = []uint32{state.Data1}
			return nil
		}
		return errActivityUnhandled
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
