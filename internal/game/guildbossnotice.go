package game

// The client told to fetch the guild operation again when it changes
// (motor): after each boss battle, and when a refreshed mission is
// done while the boss is up, SC_61021 with the commander's own id is pushed:
// GuildProxy zeroes its fetch cooldown (refreshActivationEventTime), so the
// event page fetches the operation again (the daily count, the boss
// active). Without it the client kept the operation it fetched when it
// began, the boss locked ("This Guild Event is unavailable") until it
// fetched again.

import (
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// tellOperationChanged makes the commander's client fetch the operation
// again on its next look at it.
func tellOperationChanged(client *connection.Client) error {
	return client.PushAfterReply(&protobuf.SC_61021{UserId: proto.Uint32(client.CommanderID)})
}
