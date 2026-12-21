//go:build !core

package game

import "testing"

// A mini-game's screen is looked for by the name its view gives it, and one
// the client lacks is told.
func TestLocal_RotationCheck_MiniGameScreens(t *testing.T) {
	const valentine, pile = 63, 39 // ValentineQteGameView's hub and StackGameView's
	bundles := map[string]bool{"ui/valentineqtegamepage": true}
	if missing := miniGameMissingUI(valentine, bundles); len(missing) != 0 {
		t.Errorf("the client has the Valentine game's screen, told missing: %v", missing)
	}
	if missing := miniGameMissingUI(pile, bundles); len(missing) != 1 || missing[0] != "ui/pilegameui" {
		t.Errorf("the pile game's screen is missing: %v, want ui/pilegameui", missing)
	}
}
