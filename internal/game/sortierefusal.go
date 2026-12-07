package game

// Why a sortie (CS_13101) was refused, in the log (local, 2026-11-29): the
// generic "reply=13102 result=1" line told neither the chapter nor the
// reason (an event Hard map refused with a retrofit in its elite fleet,
// shipstats.go).

import (
	"fmt"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

func refuseSortie(client *connection.Client, req *protobuf.CS_13101, reason string, err error) error {
	var teams []string
	for _, team := range req.GetFleet().GetMainTeam() {
		teams = append(teams, fmt.Sprint(team.GetShipList()))
	}
	logger.WithFields("Chapter", logger.FieldValue("chapter", req.GetId()), logger.FieldValue("commander", client.CommanderID),
		logger.FieldValue("teams", teams)).Warn("sortie refused: " + reason)
	return client.Send(&protobuf.SC_13102{Result: result(err)})
}
