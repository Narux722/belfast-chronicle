//go:build !core

package game

// The lucky bags bought before Akashi's Fire Sale counted them: the rotation's
// shop keeps how many times each pack was bought (local_shopscheme.go), and the
// page how many of each bag it counted (countBags), so the ones missing are added
// at the next login, once.

import (
	"time"

	"github.com/ggmolly/belfast/internal/logger"
)

// countBagsBoughtBefore adds to the open pages the bags bought that they haven't
// counted. It runs before the login packets, which tell the page.
func (tx *Tx) countBagsBoughtBefore(now time.Time) error {
	pages := outfitPages(now)
	if len(pages) == 0 {
		return nil
	}
	bought, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, shopSchemeActivity, payCountAll)
	if err != nil {
		return err
	}
	for _, page := range pages {
		counted, err := tx.ActivityKeyList(tx.ctx, tx.commanderID, page.ID, couponPackList)
		if err != nil {
			return err
		}
		for bag := range outfitBags(page) {
			if bought[bag] <= counted[bag] {
				continue
			}
			if _, err := tx.countBags(page, bag, bought[bag]-counted[bag]); err != nil {
				return err
			}
			logger.WithFields("EventPages", logger.FieldValue("commander", tx.commanderID), logger.FieldValue("act_id", page.ID), logger.FieldValue("pack", bag)).Info("lucky bags bought before counted")
		}
	}
	return nil
}
