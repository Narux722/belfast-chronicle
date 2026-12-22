//go:build !core

package game

// npc_loans.json chose whether the prize that repeats an event's lent ship
// made the lent one the commander's own. The engine always does it now, as
// the official game (npcloans.go), so the file does nothing: a profile that
// still has it is told so.

import (
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

func loadNpcLoans() error {
	raw, err := gamedata.ServerFile("npc_loans.json")
	if err != nil || raw == nil {
		return err
	}
	logger.WithFields("NpcLoans").Warn("npc_loans.json does nothing any more: the ship an event lends is the commander's own once the event gives it, as in the official game (engine); the file can go")
	return nil
}
