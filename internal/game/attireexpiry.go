package game

import (
	"context"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// Timed frames. An avatar or chat frame whose row has time_second (the
// Returnee's and the Leader's, 30 days) is owned until its end: SC_11003
// lists it with that time, the client drops it when it comes and takes it
// off if it was worn (AttireProxy's timer). Getting it again while it lasts
// adds time_second to its end; once over, it starts again from now
// (AttireProxy:addAttireFrame).
//
// The end is kept in the commander's task counters, under sub types of
// their own with the frame as target, as the battle record's are
// (battlerecord.go): the frames' table has no column for it. A timed frame
// stored without an end (given before the ends were kept, or by the
// back-office) is owned for good.
// [client 9.3.397: model/proxy/attireproxy.lua, item_data_frame and
// item_data_chat time_second]

const (
	attireSubIconFrameEnd = 1<<31 | 1<<16 | (0x100 + iota) // an avatar frame's end, unix seconds
	attireSubChatFrameEnd                                  // a chat frame's
)

// frameLifetimes are the seconds a timed frame lasts, by drop type and id.
var frameLifetimes = sync.OnceValue(func() map[[2]uint32]uint32 {
	lifetimes := map[[2]uint32]uint32{}
	for _, table := range []struct {
		kind uint32
		name string
	}{{dropTypeIconFrame, "item_data_frame"}, {dropTypeChatFrame, "item_data_chat"}} {
		rows, err := gamedata.Table[struct {
			TimeSecond uint32 `json:"time_second"`
		}](table.name)
		if err != nil {
			continue
		}
		for id, row := range rows {
			if row.TimeSecond > 0 {
				lifetimes[[2]uint32{table.kind, id}] = row.TimeSecond
			}
		}
	}
	return lifetimes
})

// attireEndSub is the counter a frame's end is kept in.
func attireEndSub(kind uint32) uint32 {
	if kind == dropTypeChatFrame {
		return attireSubChatFrameEnd
	}
	return attireSubIconFrameEnd
}

// timedFrameEnd is when a frame the commander has ends (0: never), and
// whether it still lasts at now. A frame that isn't timed costs no query.
func timedFrameEnd(ctx context.Context, queries *db.Queries, commanderID, kind, id uint32, now time.Time) (uint32, bool, error) {
	if frameLifetimes()[[2]uint32{kind, id}] == 0 {
		return 0, true, nil
	}
	end, err := taskCounter(ctx, queries, commanderID, attireEndSub(kind), id)
	if err != nil {
		return 0, false, err
	}
	return end, end == 0 || int64(end) > now.Unix(), nil
}

// extendTimedFrame sets the end of a timed frame the commander was just
// given: time_second after its end when it still lasts, after now otherwise.
// had tells whether the commander had it stored: one stored without an end
// stays for good.
func (tx *Tx) extendTimedFrame(kind, id uint32, had bool, now time.Time) error {
	life := frameLifetimes()[[2]uint32{kind, id}]
	if life == 0 {
		return nil
	}
	end, err := taskCounter(tx.ctx, tx.Queries, tx.commanderID, attireEndSub(kind), id)
	if err != nil {
		return err
	}
	if had && end == 0 {
		return nil
	}
	start := uint32(now.Unix())
	if end > start {
		start = end
	}
	return tx.SetTaskCounter(tx.ctx, db.SetTaskCounterParams{CommanderID: tx.commanderID, SubType: attireEndSub(kind), Target: id, Value: start + life})
}

// liveAppearance is the commander's appearance with a worn frame that ended
// taken off.
func liveAppearance(ctx context.Context, queries *db.Queries, commanderID uint32, look db.CommanderAppearance, now time.Time) (db.CommanderAppearance, error) {
	if _, live, err := timedFrameEnd(ctx, queries, commanderID, dropTypeIconFrame, look.IconFrame, now); err != nil {
		return look, err
	} else if !live {
		look.IconFrame = defaultAppearance
	}
	if _, live, err := timedFrameEnd(ctx, queries, commanderID, dropTypeChatFrame, look.ChatFrame, now); err != nil {
		return look, err
	} else if !live {
		look.ChatFrame = defaultAppearance
	}
	return look, nil
}
