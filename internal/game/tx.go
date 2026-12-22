package game

import (
	"context"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/live"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// Tx is a request's unit of work: its queries run in one transaction, and
// what they cause besides storage is collected on it. The inventory
// primitives (SpendResource, AddItem, AddShip, grantDrops...) record the task
// events and pushes they cause themselves; a handler only adds the events
// about the action itself (a build, a win...).
type Tx struct {
	*db.Queries
	ctx         context.Context
	commanderID uint32

	events   []TaskEvent
	after    []func() error
	pushes   []proto.Message      // SC_17002 archive updates... in the order they happened
	newShips []*protobuf.SHIPINFO // ships obtained outside of a reply, pushed in SC_12042

	// motor: pushes sent after the reply (pushAfterReply), when the client
	// changes the same state itself on reading the reply: the server's value
	// has to land last
	pushesAfterReply []proto.Message

	// newShipsAfterReply sends the SC_12042 after the reply instead of
	// before it (the battle result, as captured).
	newShipsAfterReply bool

	mailSent bool // SendMail queued the SC_30001 push

	techPoints bool // techPointsChanged: count the Fleet Technology points again
	questState bool // motor: questStateChanged: work the derived tasks out again

	archiveChanged bool // motor: an archive entry was added or raised: count its medals again (trophycounts.go)

	ownIsland *islandState // the commander's island once Tx.island loaded it
}

// tx runs fn in a transaction (see commit). When it commits, the task
// progress pushes (SC_20002, SC_20102, SC_20103, SC_20202) are queued on the
// client, then the other pushes, then the new ships (SC_12042), all ahead of
// the reply. Nothing is queued when it fails.
func (game *Game) tx(ctx context.Context, client *connection.Client, fn func(tx *Tx) error) error {
	tx, progress, err := game.commit(ctx, client.CommanderID, fn)
	if err != nil {
		return err
	}
	for _, push := range append(progress, tx.pushes...) {
		if err := client.Push(push); err != nil {
			return err
		}
	}
	for _, push := range tx.pushesAfterReply { // motor: see Tx.pushesAfterReply
		if err := client.PushAfterReply(push); err != nil {
			return err
		}
	}
	if len(tx.newShips) == 0 {
		return nil
	}
	// BayProxy adds them
	newShips := &protobuf.SC_12042{ShipList: tx.newShips}
	if tx.newShipsAfterReply {
		return client.PushAfterReply(newShips)
	}
	return client.Push(newShips)
}

// commit runs fn on the commander's state in a transaction, without a
// client to push to. Once fn succeeds the Fleet Technology points and the
// task events it recorded are applied in the same transaction, then its
// afterEvents functions run and the island it loaded is saved. When it
// commits, the back-office is told the commander changed. It returns the
// unit of work and the task progress pushes, for the caller to send.
func (game *Game) commit(ctx context.Context, commanderID uint32, fn func(tx *Tx) error) (*Tx, []proto.Message, error) {
	var tx *Tx
	var progress []proto.Message
	err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		tx = newTx(ctx, queries, commanderID)
		if err := fn(tx); err != nil {
			return err
		}
		if err := tx.recordTechPoints(); err != nil {
			return err
		}
		var err error
		if progress, err = game.applyTaskEvents(ctx, queries, commanderID, tx.events); err != nil {
			return err
		}
		for _, fn := range tx.after {
			if err := fn(); err != nil {
				return err
			}
		}
		// motor: pushAfterReply and the progress worked out after the events
		// motor: the research catch-up tasks worked out from the
		// commander's state (teccatchup.go)
		// motor: the dock read once for the three of them (commanderships.go)
		ships := newCommanderShips(ctx, queries, commanderID)
		changed := len(tx.events) > 0 || tx.questState
		catchup, err := tecCatchupAfterEvents(ctx, queries, commanderID, changed, ships)
		if err != nil {
			return err
		}
		progress = append(progress, catchup...)
		// motor: the tasks whose progress is a state, worked out again
		// (derivedquests.go)
		derived, err := derivedQuestsAfterEvents(ctx, queries, commanderID, changed, ships)
		if err != nil {
			return err
		}
		progress = append(progress, derived...)
		// motor: the META ships' Tactical Research missions (metatasks.go)
		meta, err := metaTasksAfterEvents(ctx, queries, commanderID, tx.events, ships)
		if err != nil {
			return err
		}
		progress = append(progress, meta...)
		// motor: the research ships' victories, the type 3 skin projection (phantomwins.go)
		if err := countPhantomWins(ctx, queries, commanderID, tx.events); err != nil {
			return err
		}
		// motor: the medals counted from what the commander does (trophycounts.go)
		medals, err := trophiesAfterEvents(ctx, queries, commanderID, tx.events, tx.archiveChanged)
		if err != nil {
			return err
		}
		progress = append(progress, medals...)
		// motor: the avatar frames' tasks (avatarframetasks.go)
		frames, err := tx.frameTasksAfterEvents()
		if err != nil {
			return err
		}
		progress = append(progress, frames...)
		return tx.saveOwnIsland()
	})
	if err != nil {
		return nil, nil, err
	}
	game.Live.Publish(live.Event{Kind: live.Commander, ID: commanderID})
	return tx, progress, nil
}

// AdminWrite runs fn on a commander's state for the back-office: the
// client keeps its own copy of what fn changes, so a commander playing is
// kicked first (it sees the change at its next login), then fn runs as a
// request's would (see commit). It tells whether the commander was kicked.
func (game *Game) AdminWrite(ctx context.Context, commanderID uint32, fn func(tx *Tx) error) (bool, error) {
	kicked, err := game.Kick(commanderID)
	if err != nil {
		return kicked, err
	}
	// motor: an edit knows the ships an event lends the commander, logged in
	// since the server started or not (npcloans.go)
	if err := rememberNpcLoans(ctx, game.DB.Queries, commanderID); err != nil {
		return kicked, err
	}
	_, _, err = game.commit(ctx, commanderID, fn)
	return kicked, err
}

// newTx is a unit of work on queries for commanderID; what it records is only
// applied when it runs through Game.commit.
func newTx(ctx context.Context, queries *db.Queries, commanderID uint32) *Tx {
	return &Tx{Queries: queries, ctx: ctx, commanderID: commanderID}
}

// event records what the commander did, for the tasks that count it.
func (tx *Tx) event(events ...TaskEvent) {
	tx.events = append(tx.events, events...)
}

// afterEvents runs fn in the transaction once the task events are applied,
// for what must not count them.
func (tx *Tx) afterEvents(fn func() error) {
	tx.after = append(tx.after, fn)
}

// push queues a message to send ahead of the reply once tx commits.
func (tx *Tx) push(msg proto.Message) {
	tx.pushes = append(tx.pushes, msg)
}

// motor: pushAfterReply and the progress worked out after the events

// pushAfterReply queues a message to send after the reply once tx commits
// (local, see Tx.pushesAfterReply). Without a reply (commit alone) it goes
// with the other pushes.
func (tx *Tx) pushAfterReply(msg proto.Message) {
	tx.pushesAfterReply = append(tx.pushesAfterReply, msg)
}
