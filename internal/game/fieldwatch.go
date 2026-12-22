package game

import (
	"context"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// The resource fields' ticks pushed to a playing client. The
// client doesn't fill the oil field and the merchant itself: it shows what
// the server's resources say (Player goldField / oilField) [client:
// model/vo/resourcefield/goldresourcefield.lua,
// view/main/commission/commissioninfolayer.lua], and the official
// server pushes SC_11004 at every 20-minute tick of the fields, on a clock
// from the commander's registration, with the lecture hall's SC_22013
// [capture (upstream): resourcefields.go tick, classTick]. Without the pushes
// the game showed the fields as they were at login until a harvest.

// fieldWatch pushes a client's field ticks while it plays.
type fieldWatch struct {
	mu     sync.Mutex
	timer  *time.Timer
	closed bool
}

// fieldWatches are the clients whose field ticks are pushed, by client.
var fieldWatches sync.Map

// watchFields pushes the fields' ticks to the client until its connection
// closes. A client already watched (CS_11001 again on a reconnect) is left
// as it is.
func (game *Game) watchFields(client *connection.Client, registeredAt int64) {
	watch := &fieldWatch{}
	if _, known := fieldWatches.LoadOrStore(client, watch); known {
		return
	}
	game.scheduleFieldTick(client, watch, registeredAt, time.Now())
	client.OnClose(func() {
		fieldWatches.Delete(client)
		watch.mu.Lock()
		defer watch.mu.Unlock()
		watch.closed = true
		if watch.timer != nil {
			watch.timer.Stop()
		}
	})
}

// nextFieldTick is the first tick of the fields' clock after now: every
// classTick from registration.
func nextFieldTick(registeredAt int64, now time.Time) time.Time {
	elapsed := max(now.Unix()-registeredAt, 0)
	return time.Unix(registeredAt+(elapsed/classTick+1)*classTick, 0)
}

// scheduleFieldTick pushes the first tick after from, then the next ones.
func (game *Game) scheduleFieldTick(client *connection.Client, watch *fieldWatch, registeredAt int64, from time.Time) {
	tick := nextFieldTick(registeredAt, from)
	watch.mu.Lock()
	defer watch.mu.Unlock()
	if watch.closed {
		return
	}
	// a second past the tick, so the settlement counts it
	watch.timer = time.AfterFunc(time.Until(tick)+time.Second, func() {
		err := client.Run(func(client *connection.Client) error { return game.pushFieldTick(client) })
		if err == nil {
			game.scheduleFieldTick(client, watch, registeredAt, tick)
		}
	})
}

// pushFieldTick settles the commander's fields and pushes its resources
// (SC_11004, every resource: Player:updateResources zeroes the ones it
// doesn't list) and what the settlement pushed (the lecture hall's
// SC_22013). What else only grows with time comes along: the main
// secretary's affinity, told in SC_12019, and the ships' morale, which the
// client raises by itself. Before, a long session gave neither until the
// next login.
func (game *Game) pushFieldTick(client *connection.Client) error {
	ctx := context.Background()
	var resources []*protobuf.RESOURCE
	tx, progress, err := game.commit(ctx, client.CommanderID, func(tx *Tx) error {
		commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
		if err != nil {
			return err
		}
		if err := tx.settleResourceFields(commander, time.Now()); err != nil {
			return err
		}
		// the main secretary's affinity of the time gone by (affinity.go)
		if err := tx.secretaryAffinity(time.Now()); err != nil {
			return err
		}
		// and the ships' morale, which the client raises itself (shipmorale.go)
		if err := tx.recoverMorale(commander, time.Now()); err != nil {
			return err
		}
		rows, err := tx.ListResources(tx.ctx, tx.commanderID)
		if err != nil {
			return err
		}
		resources = resourceList(rows)
		return nil
	})
	if err != nil {
		return err
	}
	if err := client.Push(&protobuf.SC_11004{ResourceList: resources}); err != nil {
		return err
	}
	for _, push := range append(append(progress, tx.pushes...), tx.pushesAfterReply...) {
		if err := client.Push(push); err != nil {
			return err
		}
	}
	return nil
}
