package game

import (
	"context"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// Commemorative furniture. A row of furniture_data_template with
// is_get_time_note (the events' medals and trophies) keeps the day it was
// got, which the yearly summaries show: FURNITUREINFO's get_time. A piece
// without it reads as one the commander never got. The client writes it by
// itself when a drop gives the first one, and takes the server's at the login.
//
// The time is kept in the commander's task counters, under a sub type of its
// own with the furniture as target, as the timed frames' ends are
// (attireexpiry.go): the furniture's table has no column for it. One given
// before the times were kept has none.
// [client: model/vo/drop.lua DROP_TYPE_FURNITURE; model/vo/dorm/dorm.lua
// AddFurniture; model/vo/newbackyard/furniture.lua isRecordTime, getDate;
// view/activity/summary/summarypage4.lua]

const furnitureSubGot = 1<<31 | 1<<16 | 0x110 // when a piece was got, unix seconds

// noteFurnitureTime keeps when the first of a commemorative piece was got.
// It goes before the piece is added.
func (tx *Tx) noteFurnitureTime(id uint32, now time.Time) error {
	if furnitures[id].GetTimeNote != 1 {
		return nil
	}
	owned, err := tx.ListFurniture(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	for _, row := range owned {
		if row.FurnitureID == id && row.Count > 0 {
			return nil
		}
	}
	return tx.SetTaskCounter(tx.ctx, db.SetTaskCounterParams{CommanderID: tx.commanderID, SubType: furnitureSubGot, Target: id, Value: uint32(now.Unix())})
}

// furnitureTime is when a piece was got: 0 for one that doesn't keep it, which
// costs no query.
func furnitureTime(ctx context.Context, queries *db.Queries, commanderID, id uint32) (uint32, error) {
	if furnitures[id].GetTimeNote != 1 {
		return 0, nil
	}
	return taskCounter(ctx, queries, commanderID, furnitureSubGot, id)
}
