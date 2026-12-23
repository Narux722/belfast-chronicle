//go:build !core

package gamedata

// The outfits an event of the rotation came with. The skin shop puts the ones
// with dates in "Limited", with the days they have left, and the "always" ones in
// "Popular" [client: model/proxy/shipskinproxy.lua GetInTimeSkins,
// GetPermanentSkins]; "Rental Outfits" opens on the ones with dates too, so
// without them it is an empty page. Every outfit is on sale here
// (table_overrides.json): the ones an event names have the rotation's window, as
// they had the event's. The ones that have no dates in the client keep none.

import (
	"encoding/json"
	"slices"
	"time"
)

// ShopArgs.SkinShop and SkinShopTimeLimit
const (
	genreSoldOutfit   = "skin_shop"
	genreRentalOutfit = "skin_shop_timelimit"
)

// outfitTagNew is the shop_template tag of an outfit that was new the last time it
// was sold [client: view/shops/skinshop/cards/newshopskincard.lua].
const outfitTagNew = 2

// returningSale is how many outfits an event has to name to be a sale that brings
// the old ones back (Black Friday's, about three hundred) and not an event with
// its own, a dozen or so. The old ones would bury the new ones in "Limited".
const returningSale = 50

// shopOutfit is what the rotation reads of a shop_template row with an outfit.
type shopOutfit struct {
	Genre  string   `json:"genre"`
	Time   Window   `json:"time"`
	Tag    uint32   `json:"tag"`
	Ticket uint32   `json:"resource_type"` // what one for rent is paid with
	Skin   []uint32 `json:"effect_args"`
}

// tableWithRuns is a table as the rotation reads it: the data dir's, with the
// overlay and the rows of the deleted event runs.
func tableWithRuns(name string) ([]byte, error) {
	raw, err := rawFile(name)
	if err != nil {
		return nil, err
	}
	for _, rule := range []*Rule{overlayRule(name), deletedEventsRule(name)} {
		if rule == nil {
			continue
		}
		if raw, _, _, err = applyRules(name, raw, []Rule{*rule}); err != nil {
			return nil, err
		}
	}
	return raw, nil
}

// shopOutfits are the outfits on sale that have dates and the ones for rent, which
// may have lost theirs (local_rotationrentals.go).
func shopOutfits() (map[uint32]shopOutfit, error) {
	raw, err := tableWithRuns("shop_template")
	if err != nil {
		return nil, err
	}
	table, err := rows[shopOutfit](raw)
	if err != nil {
		return nil, err
	}
	for id, row := range table {
		if len(row.Skin) == 0 || row.Genre != genreRentalOutfit && (row.Genre != genreSoldOutfit || row.Time.Start.IsZero()) {
			delete(table, id)
		}
	}
	return table, nil
}

// newestRental is the row for rent that came out last, 0 without any. Its voucher
// is the one the game counts (gameset skin_ticket [client: model/vo/player.lua
// getSkinTicket]).
func newestRental(outfits map[uint32]shopOutfit) uint32 {
	newest := uint32(0)
	for id, row := range outfits {
		if row.Genre != genreRentalOutfit {
			continue
		}
		if by := row.Time.Start.Compare(outfits[newest].Time.Start); by > 0 || by == 0 && id > newest {
			newest = id
		}
	}
	return newest
}

// limitedOutfits are the ones the rotation's events came with: the ones they name,
// only the new ones of a sale that brings the old ones back, and of the ones for
// rent the ones paid with the voucher the game counts.
func limitedOutfits(rotation RotationEntry, outfits map[uint32]shopOutfit) []uint32 {
	voucher := outfits[newestRental(outfits)].Ticket
	var ids []uint32
	for _, event := range rotation.Events {
		var sold []uint32
		for _, id := range event.Tables["shop_template"] {
			switch row := outfits[id]; {
			case row.Genre == genreSoldOutfit:
				sold = append(sold, id)
			case row.Genre == genreRentalOutfit && row.Ticket == voucher:
				ids = append(ids, id)
			}
		}
		if len(sold) > returningSale {
			sold = slices.DeleteFunc(sold, func(id uint32) bool { return outfits[id].Tag != outfitTagNew })
		}
		ids = append(ids, sold...)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// rentalBannerType is the activity_banner row the events bar goes by to show
// "Rental Outfits", in its own dates [client: gamecfg/activity/entrancedata.lua,
// GAMEUI_BANNER_12].
const rentalBannerType = 12

// rentalEntrance is the rule that gives that entrance a window, or "stop".
func rentalEntrance(rotation string, window json.RawMessage) ([]Rule, error) {
	raw, err := tableWithRuns("activity_banner")
	if err != nil {
		return nil, err
	}
	banners, err := rows[struct {
		Type uint32 `json:"type"`
	}](raw)
	if err != nil {
		return nil, err
	}
	var ids []uint32
	for id, row := range banners {
		if row.Type == rentalBannerType {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	slices.Sort(ids)
	return []Rule{{
		Comment: "rotation " + rotation + ": the entrance to its outfits for rent",
		IDs:     ids,
		Set:     map[string]json.RawMessage{"time": window},
	}}, nil
}

// windowOver says whether a rotation's window, which ends at end, is over: then
// its outfits go on sale without dates, as every other.
func windowOver(end [2][3]int, now time.Time) bool {
	day, clock := end[0], end[1]
	return !now.Before(time.Date(day[0], time.Month(day[1]), day[2], clock[0], clock[1], clock[2], 0, Zone()))
}
