package game

// The Tasty Bamboo of The Cutest Companions! (the collaboration of March 2021
// with the World Wildlife Fund): its missions give it, and the page turns it
// into the points of one of its two lines, Ning Hai's or Ping Hai's.
//
// [client: view/activity/subpages/wwfptpage.lua: config_client names the
// resource, convertRes, and the two points' pages, ptActID; its button sends
// cmd 5 to one of them with the resource; controller/command/activity/
// activitynewptopcommand.lua: number[1] is how much was turned, which the
// client adds to the page and takes from the resource by itself.]
//
// Inferred: all there is, up to what the line has left: nothing more would be
// of any use there, and the other line can take it.

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// ptConversion is the config_client of a page that turns a resource into
// points of others.
type ptConversion struct {
	Resource uint32   `json:"convertRes"`
	Pages    []uint32 `json:"ptActID"`
}

// convertToPT turns the resource into the points' page's.
func (tx *Tx) convertToPT(config activityConfig, row eventPtRow, state db.CommanderActivity, total, resource uint32, now time.Time) ([]*protobuf.DROPINFO, []uint32, error) {
	open := slices.ContainsFunc(openActivities(now), func(page activityConfig) bool {
		var client ptConversion
		return json.Unmarshal(activityClients()[page.ID], &client) == nil && resource != 0 && client.Resource == resource && slices.Contains(client.Pages, config.ID)
	})
	if !open {
		return nil, nil, errEventPageCmd
	}
	held, err := tx.resourceAmount(resource)
	if err != nil {
		return nil, nil, err
	}
	last := slices.Max(row.Target)
	amount := min(held, last-min(total, last))
	if amount == 0 {
		return nil, nil, errNothingToClaim
	}
	if err := tx.SpendResource(resource, amount); err != nil {
		return nil, nil, err
	}
	state.Data1 += amount
	return nil, []uint32{amount}, tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}
