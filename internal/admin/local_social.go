//go:build !core

package admin

import "github.com/ggmolly/belfast/internal/game"

// localBotRival is handleCombat's hook (social.go): an exercise bot rival
// with its portrait (it has no commander row to read one from), false for a
// commander.
func (server *Server) localBotRival(rival game.ExerciseRival) (exerciseRival, bool) {
	if !rival.Bot {
		return exerciseRival{}, false
	}
	icon, rarity := server.names.shipIcon(rival.IconShip, rival.IconSkin), server.names[dropShip][rival.IconShip].Rarity
	return exerciseRival{ExerciseRival: rival, Icon: icon, Rarity: rarity}, true
}

func init() { rivalRowExt = (*Server).localBotRival }
