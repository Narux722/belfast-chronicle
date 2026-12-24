package game

import (
	"context"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// engineOnLogin is what the server keeps up when a commander logs in
// (handleLoadPlayerData, after the weekly reset), before the login burst
// reads the state:
//   - the research catch-up tasks worked out from the commander's state
//     (teccatchup.go);
//   - the Mystery placeholders in the bag drawn (mysterydrops.go);
//   - the materials of an open building page kept as a resource, given to it
//     (buildingbuff.go);
//   - motor: the dojo's Teachings held as a bag item moved to the dojo
//     (train.go, convertTrainItems);
//   - what the events' collection pages say, kept as counted (eventpages.go,
//     rememberCollected);
//   - the daily missions of an earlier day handed out again (dailyreset.go)
//     and the event dailies (eventdailies.go);
//   - weekly_fixed_task (7311, Lv.80 Private Quarters) if the commander
//     leveled past 80 mid-week;
//   - the chapters' wins of the day back to 0 when the commander was last
//     online before today: the client does it at its DayCall
//     (ChapterProxy timeCall), and today_defeat_count is what the day's
//     bonus counts (eventdailybonus.go).
func (game *Game) engineOnLogin(ctx context.Context, commander db.Commander, now time.Time) error {
	if commander.LastOnline < startOfDay(now).Unix() {
		if err := game.DB.ResetTodayDefeatCounts(ctx, commander.ID); err != nil {
			return err
		}
	}
	if err := game.syncTecCatchup(ctx, commander.ID, now); err != nil {
		return err
	}
	// the event's lent ships: marked, or taken away once their event ended (npcloans.go)
	if err := game.syncNpcLoans(ctx, commander.ID, now); err != nil {
		return err
	}
	// motor: the Valentine's gift of the main secretary by mail (valentinemail.go)
	if err := game.valentineMails(ctx, commander, now); err != nil {
		return err
	}
	// motor: the Trade License's daily packages owed (monthcard.go)
	if err := game.monthCardLogin(ctx, commander, now); err != nil {
		return err
	}
	// motor: Akashi's gifts for the affection reached before they were sent (akashigifts.go)
	if err := game.akashiGiftsLogin(ctx, commander.ID); err != nil {
		return err
	}
	// motor: and for the Oaths made before they were sent (oathgifts.go)
	if err := game.oathGiftsLogin(ctx, commander.ID); err != nil {
		return err
	}
	// motor: what an ended cruise season left unclaimed (passseason.go)
	if err := game.cruiseLogin(ctx, commander.ID, now); err != nil {
		return err
	}
	// motor: the main secretary's affinity for the time gone by (affinity.go)
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error { return newTx(ctx, queries, commander.ID).secretaryAffinity(now) }); err != nil {
		return err
	}
	// motor: the ships' morale through the ticks gone by (shipmorale.go)
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		return newTx(ctx, queries, commander.ID).recoverMorale(commander, now)
	}); err != nil {
		return err
	}
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error {
		// motor: the dojo's Teachings kept as a bag item before train.go
		if _, err := newTx(ctx, queries, commander.ID).convertTrainItems(now); err != nil {
			return err
		}
		if _, err := newTx(ctx, queries, commander.ID).convertMysteryItems(); err != nil {
			return err
		}
		// motor: the materials of a building page kept as a resource (buildingbuff.go)
		if err := newTx(ctx, queries, commander.ID).settleTownMaterials(now); err != nil {
			return err
		}
		if err := newTx(ctx, queries, commander.ID).settleMaterialResources(now); err != nil {
			return err
		}
		if err := newTx(ctx, queries, commander.ID).reopenRepeatables(); err != nil {
			return err
		}
		return newTx(ctx, queries, commander.ID).rememberCollected(now)
	}); err != nil {
		return err
	}
	// motor: the tickets left of an island draw that ended (island_draw.go)
	if err := game.DB.InTx(ctx, func(queries *db.Queries) error { return newTx(ctx, queries, commander.ID).settleIslandDraws(now) }); err != nil {
		return err
	}
	return game.DB.InTx(ctx, func(queries *db.Queries) error {
		if _, err := renewDailiesForDay(ctx, queries, commander.ID, now); err != nil {
			return err
		}
		if _, err := renewEventDailies(ctx, queries, commander.ID, now); err != nil {
			return err
		}
		_, err := acceptTasks(ctx, queries, commander.ID, weeklyFixedTasksAt(commander.Level), uint32(now.Unix()))
		return err
	})
}
