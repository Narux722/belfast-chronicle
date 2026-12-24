package game

// motor: the Nian Beast of the Lunar New Year (activity type 32, HITMONSTERNIAN): Fu
// Shun's Great Adventure of 2019 (30065) and 2020 (30306).
//
// What the client fixes [client: view/activity/subpages/beatmonsternian/;
// controller/command/activity/activitybeatmonsterniancommand.lua;
// model/vo/activity/beatmonternianactivity.lua; activity_event_nianshou]:
//   - config_id is the beast: its HP, what a hit takes (min_harm to max_harm) and the
//     attacks, daily_count for each day that has come and first_extra_count more;
//   - data2 is the attacks made, data3 the HP taken, data1 1 once it falls;
//   - CS_11202 cmd 1 is an attack: number is the HP taken in all. With the beast down the
//     page plays on its own, without asking.
//
// The prizes are the wiki's [wiki EN: Lunar New Year 2019 § Fu Shun Chapter; Spring
// Festival § Fu Shun's Great Adventure]: Fu Shun when it falls, and for every 5 attacks a
// die of the board game, 9 in all, and in 2020 a Red Envelope too.

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeNianBeast = 32 // ACTIVITY_TYPE_HITMONSTERNIAN
	nianShip              = 501021
	nianPrizeEvery        = 5 // attacks for a prize
	nianPrizes            = 9 // "a total of 9 dice"
)

// nianAttackPrizes are what every fifth attack gives, by activity.
var nianAttackPrizes = map[uint32][][]uint32{
	30065: {{dropTypeVItem, 59763, 1}},
	30306: {{dropTypeVItem, 59763, 1}, {dropTypeVItem, 60021, 1}},
}

var (
	errNianDown    = refusal{"the beast is down", resultFailed}
	errNianAttacks = refusal{"no attacks left today", resultFailed}
	errNianConfig  = refusal{"no activity_event_nianshou row", resultFailed}
)

type nianBeast struct {
	HP         uint32 `json:"hp"`
	MinHarm    uint32 `json:"min_harm"`
	MaxHarm    uint32 `json:"max_harm"`
	Daily      uint32 `json:"daily_count"`
	FirstExtra uint32 `json:"first_extra_count"`
}

var nianBeasts = sync.OnceValue(func() map[uint32]nianBeast {
	rows, _ := gamedata.Table[nianBeast]("activity_event_nianshou")
	return rows
})

// nianHit is the HP an attack takes, the made-th one, from a beast with left HP.
//
// Inferred: the beast stands until the attack that gives the last die, as the nine are
// promised to everyone and it can fall five attacks sooner with the table's harm alone.
func nianHit(beast nianBeast, left, made uint32) uint32 {
	harm := beast.MinHarm + rand.Uint32N(beast.MaxHarm-min(beast.MinHarm, beast.MaxHarm)+1)
	if last := uint32(nianPrizeEvery * nianPrizes); made < last {
		if keep := (last - made) * beast.MinHarm; left > keep {
			harm = min(harm, left-keep)
		} else {
			harm = min(harm, beast.MinHarm)
		}
	}
	return min(harm, left)
}

// nianBeastOperation is an attack.
func (game *Game) nianBeastOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	reply := &protobuf.SC_11203{Result: result(nil)}
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		if req.GetCmd() != 1 {
			return errActivityUnhandled
		}
		beast, known := nianBeasts()[config.ConfigID]
		if !known || beast.HP == 0 || beast.MinHarm == 0 {
			return errNianConfig
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		if state.Data3 >= beast.HP {
			return errNianDown
		}
		if state.Data2 >= uint32(max(activityDayIndex(config, time.Now()), 1))*beast.Daily+beast.FirstExtra {
			return errNianAttacks
		}
		state.Data2++
		state.Data3 += nianHit(beast, beast.HP-state.Data3, state.Data2)
		var drops []*protobuf.DROPINFO
		if state.Data2%nianPrizeEvery == 0 && state.Data2 <= nianPrizeEvery*nianPrizes {
			drops = configDrops(nianAttackPrizes[config.ID])
		}
		if state.Data3 >= beast.HP {
			state.Data1 = 1
			drops = mergeDrop(drops, dropTypeShip, nianShip, 1)
		}
		if err := tx.SaveActivity(tx.ctx, db.SaveActivityParams(state)); err != nil {
			return err
		}
		if err := tx.grantDrops(drops); err != nil {
			return err
		}
		reply.Number, reply.AwardList = []uint32{state.Data3}, drops
		return nil
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(reply)
}
