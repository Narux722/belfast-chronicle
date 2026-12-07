package gateway

import "github.com/ggmolly/belfast/internal/protobuf"

// Extension points of the gateway: what a build adds without changing its
// code, each one with the official behavior as its default.

// versionReplyExt is the SC_10801 the client gets for its version check
// (default: the upstream's or the pinned one, as it is), for instance to point
// it at another resource server.
var versionReplyExt = func(msg *protobuf.SC_10801) *protobuf.SC_10801 { return msg }
