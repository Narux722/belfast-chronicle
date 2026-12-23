//go:build !core

package game

import (
	"context"
	"fmt"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/logger"
)

// localOnLogin is what the local layer does when a commander logs in
// (handleLoadPlayerData's hook, once its ships are read):
//   - the active rotation's packs mailed once per activation
//     (local_rotationpacks.go);
//   - the lucky bags bought before their page counted them, counted
//     (local_outfitbags.go);
//   - what it holds in a currency nothing reads any more, given as the one that
//     is (local_rotationcurrencies.go);
//   - one ship of each kind locked (local_autolock.go): ships is the list
//     the login burst sends, so it carries the new locks;
//   - the guild bots catch up with the time the server was off
//     (local_guildbotstick.go), except for a game that only reconnected
//     (back): it doesn't ask for its guild again, and what they do from their
//     last tick on is told to it at the next one;
//   - the ships' morale raised to ship_morale in ships too
//     (local_infiniteresources.go).
func (game *Game) localOnLogin(ctx context.Context, commanderID uint32, ships []db.Ship, back bool) error {
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		sent, err := newTx(ctx, queries, commanderID).mailRotationPacks()
		if sent > 0 {
			logger.WithFields("RotationPacks", logger.FieldValue("commander", commanderID)).Info(fmt.Sprintf("%d packs of the active rotation mailed", sent))
		}
		if err != nil {
			return err
		}
		_, err = newTx(ctx, queries, commanderID).exchangeHeld(rotationHeld())
		return err
	}); err != nil {
		return err
	}
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		return newTx(ctx, queries, commanderID).countBagsBoughtBefore(time.Now())
	}); err != nil {
		return err
	}
	if n, err := lockOnePerGroup(ctx, game.DB.Queries, ships); err != nil {
		return err
	} else if n > 0 {
		logger.WithFields("AutoLock", logger.FieldValue("commander", commanderID)).Info(fmt.Sprintf("locked %d ships, one per kind", n))
	}
	if !back {
		game.guildBotsAtLogin(commanderID)
	}
	return game.moraleAtLogin(ctx, commanderID, ships)
}

// The layer comes in through the engine's extension points.
func init() {
	loginExt = (*Game).localOnLogin
}
