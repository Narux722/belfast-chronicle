//go:build !core

package game

// The Operational Handover's count when it ends (local).
// CS_13014.num is the client's count of the
// finished sorties that took a permit (by its clock and
// chapter_auto_statistics); what the official server does when it differs
// from its own count has no source. With the option, the server pays the
// smaller of the two: a permit sortie its clock finished past the client's
// count is given back like an unfinished one. Off, the server's count alone
// (as before). Read the first time a handover ends.
//
// data/<region>/server/chapter_handover.json:
//
//	{"enabled": true, "at_most_client_count": true}

import (
	"fmt"
	"sync"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

// handoverAtMostClient is chapter_handover.json's at_most_client_count (off
// without the file, or with an error in it: logged).
var handoverAtMostClient = sync.OnceValue(func() bool {
	raw, err := gamedata.ServerFile("chapter_handover.json")
	if err != nil || raw == nil {
		return false
	}
	file := struct {
		Enabled           bool `json:"enabled"`
		AtMostClientCount bool `json:"at_most_client_count"`
	}{}
	if err := gamedata.DecodeStrict(raw, &file); err != nil {
		logger.WithFields("Handover").Warn(fmt.Sprintf("chapter_handover.json: %v (the server's count)", err))
		return false
	}
	on := file.Enabled && file.AtMostClientCount
	logger.WithFields("Handover").Info(fmt.Sprintf("handover pays at most the client's count: %v", on))
	return on
})

// localHandoverPastClient tells whether a finished sortie of the handover
// is treated as unfinished: a permit one past the client's count num
// (counted, the permit ones paid so far). False when the option is off.
func localHandoverPastClient(ticket bool, counted *uint32, num uint32) bool {
	if !ticket || !handoverAtMostClient() {
		return false
	}
	if *counted >= num {
		return true
	}
	*counted++
	return false
}

// The layer comes in through the engine's extension points.
func init() {
	handoverPastClientExt = localHandoverPastClient
}
