package connection

import (
	"bytes"
	"time"

	"github.com/ggmolly/belfast/internal/logger"
)

// The game sends its requests one at a time, each with the number after the
// last one's, and waits for the answer. When none comes in 6 seconds it goes
// back to that number and sends the same request again [client:
// support/network/sendwindow.lua Send, SEND_TIMEOUT]. The first one is not
// lost, only late: doing it again builds, buys or claims twice while the
// game, which takes a single answer for that number, counts one.
//
// The number is what tells it from a player doing the same thing twice: two
// taps on a button are two numbers, and both are done.

// lastRequest is the last request a client sent and what went out for it.
// Only touched by the client's dispatcher.
type lastRequest struct {
	frame   []byte    // the whole frame, number included; empty for one without a number
	sent    []byte    // its answer, among the pushes that went with it
	answers []span    // where in sent the answer is
	at      time.Time // when it was over
	done    bool      // it was handled to its end
	lost    bool      // what went out for it could not be written
}

// span is a stretch of a buffer.
type span struct{ start, end int }

// repeats tells whether packet is the last request once more: the same
// number, message and content. A request without a number (0) is never one:
// the pings, the login and what the game sends expecting no answer.
func (last *lastRequest) repeats(packet []byte) bool {
	return len(last.frame) > 0 && bytes.Equal(packet, last.frame)
}

// remember makes packet, with its number, the last request.
func (last *lastRequest) remember(packet []byte, number int) {
	last.done = false
	last.frame = last.frame[:0]
	if number != 0 {
		last.frame = append(last.frame, packet...)
	}
}

// answerAgain answers the last request once more without doing it. The pushes
// that went with the answer are not sent again: they are on their way on
// this same connection, and the ones that add would be counted twice.
func (client *Client) answerAgain() error {
	logger.WithFields("Client",
		logger.FieldValue("request", client.requestID),
		logger.FieldValue("commander", client.CommanderID),
	).Info("the game sent a request again: answered, not done twice")
	client.writeMu.Lock()
	for _, answer := range client.last.answers {
		client.writeBuffer = append(client.writeBuffer, client.last.sent[answer.start:answer.end]...)
	}
	client.writeMu.Unlock()
	return client.flush()
}
