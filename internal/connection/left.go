package connection

import (
	"crypto/sha256"
	"encoding/binary"
	"time"

	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protocol"
)

// A connection can break between the server doing a request and the game
// reading its answer. The game keeps the request and sends it again on its next
// connection, ahead of anything else [client: mgr/connectionmgr.lua Reconnect,
// support/network/sendwindow.lua], but not always under the same number. What
// waits 6 seconds without an answer goes back to its number, and the next to
// be sent takes it:
//
//   - when the game gave the connection up itself, at the fifth late answer
//     it counts, it enters (CS_10022) and sends the request with the number it
//     had;
//   - otherwise it asks for its data first (CS_11001), with the request's
//     number if it had gone back to it. No other request had an answer since:
//     this one is pending, and stays so on whichever connection it comes;
//   - if the connection broke before those 6 seconds, CS_11001 has the number
//     after the request's, just as when it was answered and nothing is pending.
//
// CS_11001 waits its own 6 seconds and goes back as well, so the request comes
// with the number after CS_11001's or with the same one.
//
// Only what is certain counts as the same request: the first two, and the third
// when the answer never left the server. Otherwise it is done, as a new one: a
// player who builds the same thing twice gets both. If it is refused then, it
// was the same one.

const (
	csServerLogin = 10022
	csLoadPlayer  = 11001

	leftSize = 64 << 10  // the most that is kept of what went out for a request
	leftKept = time.Hour // for how long

	// leftMaybe is how long after a request's answer a game may come back
	// without its number telling whether it had it: the 6 seconds it waits up
	// to five times before it gives a connection up, and some more. A new
	// request the same as that one and refused within them, right after a cut,
	// gets the answer of the first: the game hardly ever sends what it knows
	// would be refused.
	leftMaybe = 40 * time.Second
)

// leftWait is how long the next connection waits at a time for a request still
// running.
var leftWait = 5 * time.Second

// Left is the last request of a connection that closed, for the one that
// follows it. Nothing of what the request carried is kept.
type Left struct {
	ready chan struct{} // closed once the request is over and the rest is set

	number  int               // 0: there is nothing to answer again
	digest  [sha256.Size]byte // of the message and its content
	sent    []byte            // what went out for it, all of it
	answers []span
	lost    bool      // its answer can't have reached the game
	at      time.Time // when it was over
	was     pending   // what a connection in between, closed before the game sent it, had told
}

// digestOf tells two requests apart without keeping what they carry.
func digestOf(id int, payload []byte) [sha256.Size]byte {
	hash := sha256.New()
	hash.Write(binary.BigEndian.AppendUint16(nil, uint16(id)))
	hash.Write(payload)
	return [sha256.Size]byte(hash.Sum(nil))
}

// Left is the client's last request, for the connection that follows. It
// doesn't wait for one still running: the next connection does, when it needs
// it. Only for a client that is closed: no other request of its begins.
func (client *Client) Left() *Left {
	left := &Left{ready: make(chan struct{})}
	go func() {
		defer close(left.ready)
		client.busy.Lock() // until its request is over
		defer client.busy.Unlock()
		if carried := client.carried; carried != nil {
			// closed before the game sent it again: it goes on to the next one
			<-carried.ready
			is := carried.pendingOn(client.loadedAt, client.entered)
			if carried.number != 0 && (is != pendingNo || client.loadedAt == 0) { // (0: it only got to enter, which tells nothing)
				left.number, left.digest, left.sent, left.answers = carried.number, carried.digest, carried.sent, carried.answers
				left.lost, left.at, left.was = carried.lost, carried.at, is
			}
			return
		}
		last := &client.last
		if !last.done || len(last.frame) == 0 || len(last.answers) == 0 {
			return
		}
		header := protocol.ParseHeader(last.frame)
		if header.ID == csLoadPlayer {
			return // asked for again by every reconnection
		}
		if left.sent, left.answers = last.kept(); len(left.sent) > leftSize {
			left.sent, left.answers = nil, nil
			return
		}
		left.number, left.digest = header.Index, digestOf(header.ID, last.frame[protocol.HeaderSize:])
		left.lost, left.at = last.lost, last.at
	}()
	return left
}

// kept is a copy of what went out for the request, or of its answer alone when
// it is too much (a commander's data went behind it).
func (last *lastRequest) kept() (sent []byte, answers []span) {
	if len(last.sent) <= leftSize {
		return append(sent, last.sent...), append(answers, last.answers...)
	}
	for _, answer := range last.answers {
		start := len(sent)
		sent = append(sent, last.sent[answer.start:answer.end]...)
		answers = append(answers, span{start, len(sent)})
	}
	return sent, answers
}

// Expired tells whether there is nothing to keep it for.
func (left *Left) Expired() bool {
	select {
	case <-left.ready:
		return left.number == 0 || time.Since(left.at) > leftKept
	default:
		return false
	}
}

// pending is what the numbers say of a request the previous connection left.
type pending int

const (
	pendingNo    pending = iota // the game had its answer
	pendingMaybe                // it may be waiting for it still
	pendingSure
)

// pendingOn tells whether the game is still waiting for the request, on a
// connection that began at entered and where the first number of the game was
// first: CS_11001's or, without it, the request's (0: none came yet).
func (left *Left) pendingOn(first int, entered time.Time) pending {
	switch {
	case left.number == 0 || time.Since(left.at) > leftKept:
		return pendingNo
	case left.was == pendingSure, left.lost, first == left.number:
		return pendingSure
	case left.was == pendingMaybe, (first == 0 || first == left.next()) && entered.Sub(left.at) < leftMaybe:
		return pendingMaybe
	}
	return pendingNo
}

// next is the number after the request's.
func (left *Left) next() int { return int(uint16(left.number + 1)) }

// Carry gives the client what the account's previous connection left (nil:
// nothing).
func (client *Client) Carry(left *Left) {
	client.carried, client.loadedAt, client.entered = left, 0, time.Now()
}

// Pending tells, as CS_11001 is handled, whether the game sends the request
// the previous connection left right behind it, for sure or perhaps. One that
// is still running a second later it does: its answer has nowhere to go.
func (client *Client) Pending() bool {
	left := client.carried
	if left == nil {
		return false
	}
	select {
	case <-left.ready:
		return left.pendingOn(client.loadedAt, client.entered) != pendingNo
	case <-time.After(time.Second):
		return true
	}
}

// AnsweredBefore answers the request being handled, if it is the one the
// previous connection left, with all that went out for it then: the game got
// none of it. waiting tells that the previous connection is still on its last
// request: this one is neither done nor answered, and the game sends it again.
func (client *Client) AnsweredBefore(id int, payload []byte) (again, waiting bool) {
	client.perhaps, client.refused = nil, false
	left := client.carried
	if left == nil || id == csServerLogin {
		return false, false
	}
	if id == csLoadPlayer {
		client.loadedAt = client.packetIndex
		return false, false
	}
	select {
	case <-left.ready:
	case <-time.After(leftWait):
		client.last.frame = client.last.frame[:0] // what comes again is not a repeat of something answered
		return false, true
	}
	client.carried = nil // the pending one comes ahead of any other
	first := client.loadedAt
	if first == 0 {
		first = client.packetIndex
	}
	is := left.pendingOn(first, client.entered)
	if is == pendingNo || client.packetIndex == 0 || left.digest != digestOf(id, payload) {
		return false, false
	}
	if is == pendingMaybe {
		client.perhaps = left
		return false, false
	}
	client.answerLeft(left)
	return true, false
}

// RefusedNow is for a request that was done because it could be a new one,
// the same as the previous connection's: if it was refused, it was the same
// one, which can't be done twice, and what went out the first time answers it
// instead of the refusal. A game doesn't send what it knows would be refused.
func (client *Client) RefusedNow() bool {
	left := client.perhaps
	client.perhaps = nil
	if left == nil || !client.refused {
		return false
	}
	client.writeMu.Lock()
	client.writeBuffer, client.pushBuffer, client.trailBuffer = client.writeBuffer[:0], client.pushBuffer[:0], client.trailBuffer[:0]
	client.answers = client.answers[:0]
	client.writeMu.Unlock()
	client.answerLeft(left)
	return true
}

// answerLeft sends what went out for the request the previous connection left,
// under the number it has now.
func (client *Client) answerLeft(left *Left) {
	logger.WithFields("Client",
		logger.FieldValue("request", client.requestID),
		logger.FieldValue("commander", client.CommanderID),
	).Info("the game sent the request it was waiting for when its connection broke: answered, not done twice")
	client.writeMu.Lock()
	defer client.writeMu.Unlock()
	start := len(client.writeBuffer)
	client.writeBuffer = append(client.writeBuffer, left.sent...)
	for at := start; at < len(client.writeBuffer); {
		frame := client.writeBuffer[at:]
		binary.BigEndian.PutUint16(frame[5:], uint16(client.packetIndex))
		size, err := protocol.FrameSize(frame)
		if err != nil {
			break // never: it was framed here
		}
		at += size
	}
	for _, answer := range left.answers {
		client.answers = append(client.answers, span{start + answer.start, start + answer.end})
	}
}
