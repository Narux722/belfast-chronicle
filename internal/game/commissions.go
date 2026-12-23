package game

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"slices" // motor: grantCommissionsStarter draws from the ids' order
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// collection_template row
type commissionConfig struct {
	Type uint32 `json:"type"`
	Lv   uint32 `json:"lv"`   // commander level it is offered from
	Time uint32 `json:"time"` // how long it stays offered, 0 for no limit

	CollectTime uint32   `json:"collect_time"` // seconds it runs
	Oil         uint32   `json:"oil"`          // oil it costs to start
	Exp         uint32   `json:"exp"`          // exp each ship gets
	ShipNum     uint32   `json:"ship_num"`     // ships it takes at least
	ShipLv      uint32   `json:"ship_lv"`      // level one of them must reach
	ShipType    []uint32 `json:"ship_type"`    // the ship types it takes
	// what the panel shows it gives: [{type, id, nums}], nums a count, a
	// range ("100~170") or a minimum ("3000+")
	DropDisplay []commissionDisplay `json:"drop_display"`
	// {type, id, nums: "Chance to receive"}, or [] when it has none
	SpecialDrop json.RawMessage `json:"special_drop"`
}

type commissionDisplay struct {
	Type uint32 `json:"type"`
	ID   uint32 `json:"id"`
	Nums string `json:"nums"`
}

// collection_template types that aren't drawn
const (
	// given by the ACTIVITY_TYPE_COLLECTION_EVENT activity's config_data
	// (model/vo/collectioneventactivity.lua)
	commissionTypeActivity = 0
	// EventConst.EVENT_TYPE_NIGHT (view/event/eventconst.lua), offered at
	// night only (EventProxy:checkNightEvent)
	commissionTypeNight = 5
)

var commissionConfigs map[uint32]commissionConfig

func loadCommissionData() error {
	var resources map[uint32]commissionResourceConfig
	var gameset map[string]uint32
	err := gamedata.LoadAll(
		gamedata.Load("collection_template", &commissionConfigs),
		gamedata.Load("player_resource", &resources),
		func() (err error) {
			gameset, err = gamedata.Gameset()
			return err
		},
	)
	if err != nil {
		return err
	}
	for _, key := range []string{"night_collection_begin", "night_collection_end"} {
		if _, ok := gameset[key]; !ok {
			return gamedata.Missing("gameset", "%s", key)
		}
	}
	nightCommissionBegin, nightCommissionEnd = gameset["night_collection_begin"], gameset["night_collection_end"]
	return readCommissionAwards(resources)
}

// grantCommissionsStarter offers a new commander new_commander.json's count
// of commissions open at their level: Daily Resource Extraction ones and a
// major one, as the capture's 30103, 30108, 30107, 30105 and 20110 at level 1
// ("the first ten of the day" are the former, and there is exactly one of the
// latter: EN wiki, Commissions).
func grantCommissionsStarter(ctx context.Context, queries *db.Queries, commander db.Commander) error {
	var candidates, majors []uint32 // motor: the major ones apart, one of them
	for id, config := range commissionConfigs {
		switch { // motor: idem
		case config.Lv > commander.Level: // motor: idem
		case config.Type == commissionTypeDaily: // motor: idem
			candidates = append(candidates, id)
		case config.Type == commissionTypeMajor: // motor: idem
			majors = append(majors, id) // motor: idem
		}
	}
	slices.Sort(candidates) // motor: the draw starts from the ids' order, not a map's
	rand.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	if majors = highestMajors(majors); len(majors) > 0 { // motor: idem
		slices.Sort(majors)                                                       // motor: idem
		candidates = slices.Insert(candidates, 0, majors[rand.IntN(len(majors))]) // motor: idem
	} // motor: idem
	for _, id := range candidates[:min(newCommander.Commissions, len(candidates))] {
		if err := queries.AddCommission(ctx, db.AddCommissionParams{CommanderID: commander.ID, CollectionID: id}); err != nil {
			return err
		}
	}
	return nil
}

// commissionList is SC_13002, EventProxy's commissions (refreshed first,
// refreshCommissions); max_team, how many can run at once, follows the
// cleared chapters (commissionTeams).
func commissionList(ctx context.Context, queries *db.Queries, commanderID, level uint32) (*protobuf.SC_13002, error) {
	if _, err := refreshCommissions(ctx, queries, commanderID, level, time.Now()); err != nil {
		return nil, err
	}
	list, err := commissionInfos(ctx, queries, commanderID)
	if err != nil {
		return nil, err
	}
	teams, err := commissionTeams(ctx, queries, commanderID) // motor: the teams by cleared chapters, not by level (commissionteams.go)
	if err != nil {
		return nil, err
	}
	return &protobuf.SC_13002{MaxTeam: proto.Uint32(teams), CollectionList: list}, nil // motor: max_team by cleared chapters
}
