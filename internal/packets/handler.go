package packets

import (
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
)

const missingPacketResultUnsupportedCommand uint32 = 1

type handler func(client *connection.Client, payload []byte) error

var handlers = map[int][]handler{}

// Handle registers fn for the client message it takes, the packet id is taken
// from the message name (CS_<id>). Handlers registered for the same packet run
// in registration order. A payload that doesn't decode is an error, which
// closes the connection.
//
//	packets.Handle(func(client *connection.Client, req *protobuf.CS_10800) error {
//		return client.Send(&protobuf.SC_10801{...})
//	})
//
// motor: a request with nothing in it comes with a body of one byte. The
// client's PackStream.WriteBuffer writes a 1 for an empty message (0 for
// none) and Packer.Pack (net/packer.lua) counts it in the size, 6 = 5 + 1. No
// message is one byte long, a field being its tag and at least one byte more,
// so it is the empty message whatever the byte. A request with required
// fields still isn't decoded from it, and the client never sends one
// (SerializeToString raises).
func Handle[Req any, PReq interface {
	*Req
	proto.Message
}](fn func(client *connection.Client, req PReq) error) {
	register(fn) // motor: an empty request is taken by every handler
}

// HandleLenient is Handle for a request the client is known to send empty:
// SellItemCommand / FragmentSellCommand send CS_15008 with an empty item_list
// after login and the official server answers it (SC_15009 result 0).
// motor: Handle takes them all, any request with only lists can come so
func HandleLenient[Req any, PReq interface {
	*Req
	proto.Message
}](fn func(client *connection.Client, req PReq) error) {
	register(fn) // motor: idem
}

func register[Req any, PReq interface {
	*Req
	proto.Message
}](fn func(client *connection.Client, req PReq) error) { // motor: idem
	id, err := protocol.ClientPacketID(PReq(new(Req)))
	if err != nil {
		panic(err)
	}
	logger.LogEvent("Handler", "Added", fmt.Sprintf("CS_%d", id), logger.LOG_LEVEL_DEBUG)
	handlers[id] = append(handlers[id], func(client *connection.Client, payload []byte) error {
		req := PReq(new(Req))
		if len(payload) == 1 { // motor: the byte of a request with nothing in it (Handle)
			payload = nil
		}
		if err := proto.Unmarshal(payload, req); err != nil {
			return fmt.Errorf("decoding CS_%d (%d bytes): %w", id, len(payload), err) // motor: its size, never its content (a login carries a password)
		}
		return fn(client, req)
	})
}

// Dispatch runs the handlers registered for packetID, unknown packets are
// answered with SC_10998 (unsupported command).
func Dispatch(client *connection.Client, packetID int, payload []byte) error {
	fns, ok := handlers[packetID]
	logger.WithFields(
		"Handler",
		logger.FieldValue("remote", fmt.Sprintf("%s:%d", client.IP, client.Port)),
		logger.FieldValue("packet", packetID),
		logger.FieldValue("size", len(payload)),
		logger.FieldValue("has_handler", ok),
	).Debug("received packet")
	if !ok {
		logger.LogEvent("Handler", "Missing", fmt.Sprintf("CS_%d", packetID), logger.LOG_LEVEL_ERROR,
			logger.FieldValue("packet", packetID),
			logger.FieldValue("commander", client.CommanderID),
		)
		return client.Send(&protobuf.SC_10998{
			Cmd:    proto.Uint32(uint32(packetID)),
			Result: proto.Uint32(missingPacketResultUnsupportedCommand),
		})
	}
	for _, fn := range fns {
		start := time.Now()
		if err := fn(client, payload); err != nil {
			return fmt.Errorf("CS_%d: %w", packetID, err)
		}
		logger.LogEvent("Metrics", "HandlerMs", fmt.Sprintf("CS_%d -> %s", packetID, time.Since(start)), logger.LOG_LEVEL_DEBUG)
	}
	return nil
}
