package game

import (
	"context"

	"github.com/ggmolly/belfast/internal/db"
)

// commanderShips is the commander's ships read once for the passes that
// work progress out from them after a request's task events: each of them
// (the research catch-up tasks, the tasks whose progress is a state, the
// META ships' missions) read the whole dock again. None of them changes a
// ship, and they run one after the other inside the request's transaction,
// so one read serves the three. A nil *commanderShips reads every time.
type commanderShips struct {
	ctx         context.Context
	queries     *db.Queries
	commanderID uint32
	ships       []db.Ship
	read        bool
}

func newCommanderShips(ctx context.Context, queries *db.Queries, commanderID uint32) *commanderShips {
	return &commanderShips{ctx: ctx, queries: queries, commanderID: commanderID}
}

// list is the commander's ships, from the first read on.
func (s *commanderShips) list() ([]db.Ship, error) {
	if s.read {
		return s.ships, nil
	}
	ships, err := s.queries.ListShipsByCommander(s.ctx, s.commanderID)
	if err != nil {
		return nil, err
	}
	s.ships, s.read = ships, true
	return ships, nil
}

// dockShips is the commander's ships: the shared read if there is one.
func dockShips(ctx context.Context, queries *db.Queries, commanderID uint32, shared *commanderShips) ([]db.Ship, error) {
	if shared != nil {
		return shared.list()
	}
	return queries.ListShipsByCommander(ctx, commanderID)
}
