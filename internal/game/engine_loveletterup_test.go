package game

// The Sweet Memories delegation (type 133): the character it opens with.

import (
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

const loveLetterPage = 50400

// setMainSecretary gives the commander a ship and makes it the main secretary.
func setMainSecretary(t *testing.T, game *Game, commanderID, template uint32) {
	t.Helper()
	inTx(t, game, commanderID, func(tx *Tx) error {
		ship, err := tx.AddShip(template)
		if err != nil {
			return err
		}
		if err := tx.DeleteSecretaries(tx.ctx, commanderID); err != nil {
			return err
		}
		return tx.SetSecretary(tx.ctx, db.SetSecretaryParams{CommanderID: commanderID, Position: 1, ShipID: ship.GetId()})
	})
}

// templateOfGroup is a ship of a group, the least enhanced.
func templateOfGroup(t *testing.T, group uint32) uint32 {
	t.Helper()
	var templates []uint32
	for id := range shipTemplates {
		if shipGroup(id) == group {
			templates = append(templates, id)
		}
	}
	if len(templates) == 0 {
		t.Fatalf("no ship of group %d", group)
	}
	return slices.Min(templates)
}

// TestEngine_LoveLetterUp_OpensWithTheSecretary: "your main secretary will be
// selected by default", the standard form of a Muse or Type II ship, and Akashi
// for a collab's or a special secretary.
func TestEngine_LoveLetterUp_OpensWithTheSecretary(t *testing.T) {
	openTestActivity(t, loveLetterPage, activityTypeLoveLetterUp)
	game := newGame(t)
	var related, standard, without uint32
	groups := map[uint32]bool{}
	for group, character := range loverCharacters {
		groups[group] = true
		for _, other := range character.RelateGroupID {
			groups[other] = true
		}
		if len(character.RelateGroupID) > 0 && (standard == 0 || group < standard) {
			standard, related = group, character.RelateGroupID[0]
		}
	}
	for id := range shipTemplates {
		if group := shipGroup(id); !groups[group] && groups[31201] && group > 10000 && (without == 0 || group < without) {
			without = group
		}
	}
	for _, check := range []struct {
		name          string
		group, target uint32
		special       bool
	}{
		{"a ship with a medal", 20121, 20121, false},
		{"its standard form", related, standard, false},
		{"one without a medal", without, loveLetterAkashi, false},
		{"a special secretary", 20121, loveLetterAkashi, true},
	} {
		t.Run(check.name, func(t *testing.T) {
			c := newTestCommander(t, game.DB, time.Now())
			setMainSecretary(t, game, c.ID, templateOfGroup(t, check.group))
			if check.special {
				if err := game.DB.SetChildDisplay(t.Context(), db.SetChildDisplayParams{ChildDisplay: 1000, ID: c.ID}); err != nil {
					t.Fatal(err)
				}
			}
			info := loginInfo(t, game, c.ID, loveLetterPage)
			if info.GetData1() != check.target || info.GetData3() != 0 {
				t.Errorf("group %d: %d chosen, want %d; %d changes used", check.group, info.GetData1(), check.target, info.GetData3())
			}
		})
	}
}

// TestEngine_LoveLetterUp_ChosenOnce: an account that had nobody gets one, which
// a new secretary doesn't change, and the exp earned before it goes to its medal.
func TestEngine_LoveLetterUp_ChosenOnce(t *testing.T) {
	openTestActivity(t, loveLetterPage, activityTypeLoveLetterUp)
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	setMainSecretary(t, game, c.ID, templateOfGroup(t, 20121))
	state := newActivityState(activityConfigs[loveLetterPage])
	state.CommanderID = c.ID
	if err := game.DB.SaveActivity(t.Context(), db.SaveActivityParams(state)); err != nil {
		t.Fatal(err)
	}
	const memories = 120002 // the ones without a daily limit
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.AddVirtualItem(memories, 30) })
	inTx(t, game, c.ID, func(tx *Tx) error { _, err := tx.convertMysteryItems(); return err })
	inTx(t, game, c.ID, func(tx *Tx) error { return tx.addLoveLetterExp(memories, 12, time.Now()) })
	medals, err := game.DB.ListLoveLetterMedals(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(medals) != 1 || medals[0].GroupID != 20121 || medals[0].Exp != 42 {
		t.Errorf("medals %+v, want 42 of 20121", medals)
	}
	setMainSecretary(t, game, c.ID, templateOfGroup(t, 10117))
	if info := loginInfo(t, game, c.ID, loveLetterPage); info.GetData1() != 20121 || info.GetData3() != 0 {
		t.Errorf("another secretary: %d chosen, %d changes used", info.GetData1(), info.GetData3())
	}
}
