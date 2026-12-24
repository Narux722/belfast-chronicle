//go:build !core

package gamedata

// One rate-up notice a permanent pool.
//
// A rate-up of a permanent pool (the Light, Heavy and Special tabs of the
// build screen) is an activity of type 26. Its config_client names the pool
// (id), the notice's text (buildship_tip), its background (bg) and its rates
// (rate_tip: the rarities first, each in its color, then the ships it
// features). The official calendar runs one a pool at a time.
//
// A rotation opens every event of a period at once, and with them several
// notices of the same pool. The client shows one a pool, the first it finds
// (ActivityProxy:getNoneActBuildActivityCfgByID walks its activities with
// pairs), and the server draws with the first of its own list: they need not
// be the same one, so the tab could announce ships the pool wasn't featuring.
//
// The rotation leaves one notice open a pool: the latest by its official
// start, with its own background, the ships of all of them in its rate_tip
// and their texts in its notice. What the screen says is what the pool draws,
// and no ship of the period loses its rate-up. The others stay closed. Each
// notice counted on its rarity's rate for its own ships and left the rest of it
// to every other ship of the pool: when together they add up to more, they share
// it, the rest keeps the average of what each notice left it (with nothing, no
// other ship of that rarity would ever come, not even the ones a notice adds to
// the pool), and the rate_tip gives each its part.
//
// The notices share three backgrounds (loadingbg/bg_build_N_act) and the
// client keeps in each the one of the last notice that used it. An older
// notice shows its pool's own background instead of another event's, unless
// the client can download one made for it.

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// activityTypePoolRateUp is ActivityConst.ACTIVITY_TYPE_BUILD: a rate-up
// notice of a permanent pool, config_client.id its pool.
const activityTypePoolRateUp = 26

// rateUpSlot is a background the notices take turns with.
var rateUpSlot = regexp.MustCompile(`^loadingbg/bg_build_\d+_act$`)

// rateUpLine is a rate_tip line that gives a rate: a rarity's
// ("<color=#ffde38>Super Rare</color>: 7%", "Common：30%") or a ship's
// ("<color=#ffde38>Howe</color>: 2.0%<color=#92FC63>(up!)</color>").
// Groups: the color, the colored label, the uncolored label, the rate.
var rateUpLine = regexp.MustCompile(`^(?:<color=#([0-9A-Fa-f]{6})>([^<]*?)(?:</color>\s*[:：]+|\s*[:：]+\s*</color>)|([^<]*?)\s*[:：]+)\s*([0-9.]+)%`)

// rateUpShip is a ship line of a rate_tip.
type rateUpShip struct {
	name string // as written, trimmed and in lower case
	line string
}

// rateUpShips are the ship lines of a rate_tip, in order, and whether it has
// any line with a rate. A rate_tip lists the rarities first, so a line in a
// color already read (or a second uncolored one) is a ship's.
func rateUpShips(tip []string) (ships []rateUpShip, rated bool) {
	seen := map[string]bool{}
	for _, line := range tip {
		match := rateUpLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		rated = true
		color := strings.ToLower(match[1])
		if !seen[color] {
			seen[color] = true
			continue
		}
		ships = append(ships, rateUpShip{name: strings.ToLower(strings.TrimSpace(match[2] + match[3])), line: line})
	}
	return ships, rated
}

// rateUpRates are a rate_tip's rates by color: each rarity's, and what the ships
// it features in that color add up to.
func rateUpRates(tip []string) (rarities, ships map[string]float64) {
	rarities, ships = map[string]float64{}, map[string]float64{}
	for _, line := range tip {
		match := rateUpLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		rate, err := strconv.ParseFloat(match[4], 64)
		if err != nil {
			continue
		}
		color := strings.ToLower(match[1])
		if _, ok := rarities[color]; ok {
			ships[color] += rate
		} else {
			rarities[color] = rate
		}
	}
	return rarities, ships
}

// rateUpRest is, by color, what the notices left on average to the ships of a
// rarity they don't feature, of the notices that feature one of it.
func rateUpRest(notices []rateUpNotice) map[string]float64 {
	rest, count := map[string]float64{}, map[string]float64{}
	for _, notice := range notices {
		rarities, ships := rateUpRates(notice.tip)
		for color, sum := range ships {
			rest[color] += max(rarities[color]-sum, 0)
			count[color]++
		}
	}
	for color := range rest {
		rest[color] /= count[color]
	}
	return rest
}

// shareRateUps gives the ships of a rarity what the draws give them when their
// rates add up to more than the rarity's, or leave nearly nothing of it: the
// rarity's without its rest, shared in proportion to theirs. Any other line stays
// as it was.
func shareRateUps(tip []string, rest map[string]float64) []string {
	type rarity struct{ rate, ships float64 }
	rarities := map[string]*rarity{}
	read := func(line string) (color string, rate float64, at []int) {
		at = rateUpLine.FindStringSubmatchIndex(line)
		if at == nil {
			return "", 0, nil
		}
		if at[2] >= 0 {
			color = strings.ToLower(line[at[2]:at[3]])
		}
		rate, err := strconv.ParseFloat(line[at[8]:at[9]], 64)
		if err != nil {
			return "", 0, nil
		}
		return color, rate, at[8:10]
	}
	for _, line := range tip {
		color, rate, at := read(line)
		if at == nil {
			continue
		}
		if own, ok := rarities[color]; ok {
			own.ships += rate
		} else {
			rarities[color] = &rarity{rate: rate}
		}
	}
	shared := slices.Clone(tip)
	first := map[string]bool{}
	for i, line := range tip {
		color, rate, at := read(line)
		if at == nil {
			continue
		}
		if !first[color] {
			first[color] = true
			continue
		}
		own := rarities[color]
		share := own.rate - rest[color]
		if own.ships > own.rate || own.ships > share+1e-9 && own.rate-own.ships < own.rate/20 {
			part := strconv.FormatFloat(math.Round(rate*share/own.ships*100)/100, 'f', -1, 64)
			shared[i] = line[:at[0]] + part + line[at[1]:]
		}
	}
	return shared
}

// rateUpNotice is a rate-up notice of a rotation.
type rateUpNotice struct {
	id     uint32
	start  time.Time
	client map[string]json.RawMessage
	tip    []string
	text   string
}

// mergedRateUps are, for a rotation, the rate-up notices that share a
// permanent pool with a later one, each with the notice left open (closed ->
// kept), and the rules that give every kept notice the ships and the texts of
// the ones it stands for. official are the activities' rows before any rule
// and activities the same rows field by field; openable tells whether the
// rotation opens an activity.
func mergedRateUps(rotation RotationEntry, official map[uint32]activityRow, activities map[uint32]map[string]json.RawMessage, openable func(uint32) bool) (map[uint32]uint32, []Rule) {
	byPool := map[uint32][]rateUpNotice{}
	seen := map[uint32]bool{}
	for _, event := range rotation.Events {
		for _, id := range event.Activities {
			row, ok := official[id]
			if !ok || seen[id] || row.Type != activityTypePoolRateUp || !openable(id) {
				continue
			}
			seen[id] = true
			raw := overriddenField(id, "config_client")
			if raw == nil {
				raw = activities[id]["config_client"]
			}
			notice := rateUpNotice{id: id, start: row.Time.Start}
			var pool uint32
			if json.Unmarshal(raw, &notice.client) != nil || json.Unmarshal(notice.client["id"], &pool) != nil || pool == 0 {
				continue
			}
			json.Unmarshal(notice.client["rate_tip"], &notice.tip)
			json.Unmarshal(notice.client["buildship_tip"], &notice.text)
			byPool[pool] = append(byPool[pool], notice)
		}
	}
	closed := map[uint32]uint32{}
	var rules []Rule
	pools := make([]uint32, 0, len(byPool))
	for pool := range byPool {
		pools = append(pools, pool)
	}
	slices.Sort(pools)
	owners := rateUpSlotOwners(official, activities)
	// background is the notice's client row with a background of its own
	background := func(notice rateUpNotice, pool uint32) (map[string]json.RawMessage, bool) {
		client := maps.Clone(notice.client)
		var slot string
		if json.Unmarshal(client["bg"], &slot) != nil || !rateUpSlot.MatchString(slot) || owners[slot] == notice.id {
			return client, false
		}
		client["bg"], _ = json.Marshal(fmt.Sprintf("loadingbg/bg_build_%d", pool))
		return client, true
	}
	for _, pool := range pools {
		notices := byPool[pool]
		if len(notices) < 2 {
			if client, changed := background(notices[0], pool); changed {
				value, _ := json.Marshal(client)
				rules = append(rules, Rule{
					Comment: "rotation " + rotation.ID + ": a rate-up notice with its pool's background, not another event's",
					IDs:     []uint32{notices[0].id},
					Set:     map[string]json.RawMessage{"config_client": value},
				})
			}
			continue
		}
		// the latest first; of two that start together, the higher id
		slices.SortFunc(notices, func(a, b rateUpNotice) int {
			if c := b.start.Compare(a.start); c != 0 {
				return c
			}
			return int(b.id) - int(a.id)
		})
		kept := notices[0]
		// the rarities' lines come from the latest notice that has them
		var tip []string
		for _, notice := range notices {
			if _, rated := rateUpShips(notice.tip); rated {
				tip = slices.Clone(notice.tip)
				break
			}
		}
		have := map[string]bool{}
		ships, _ := rateUpShips(tip)
		for _, ship := range ships {
			have[ship.name] = true
		}
		texts := []string{}
		for _, notice := range notices {
			if notice.id != kept.id {
				closed[notice.id] = kept.id
			}
			if text := strings.TrimSpace(notice.text); text != "" && !slices.Contains(texts, text) {
				texts = append(texts, text)
			}
			// a ship two notices feature keeps the line of the later one
			ships, _ := rateUpShips(notice.tip)
			for _, ship := range ships {
				if !have[ship.name] {
					have[ship.name] = true
					tip = append(tip, ship.line)
				}
			}
		}
		client, _ := background(kept, pool)
		client["rate_tip"], _ = json.Marshal(shareRateUps(tip, rateUpRest(notices)))
		client["buildship_tip"], _ = json.Marshal(strings.Join(texts, " / "))
		value, _ := json.Marshal(client)
		rules = append(rules, Rule{
			Comment: "rotation " + rotation.ID + ": one rate-up notice for the pool, with the ships of all of them",
			IDs:     []uint32{kept.id},
			Set:     map[string]json.RawMessage{"config_client": value},
		})
	}
	return closed, rules
}

// rateUpSlotOwners are the notices whose background the client has in each
// shared slot: the last one that used it, by its mark (the day it started).
func rateUpSlotOwners(official map[uint32]activityRow, activities map[uint32]map[string]json.RawMessage) map[string]uint32 {
	owners, marks := map[string]uint32{}, map[string]uint32{}
	for id, row := range official {
		if row.Type != activityTypePoolRateUp {
			continue
		}
		var client struct {
			BG string `json:"bg"`
		}
		var mark uint32
		if json.Unmarshal(activities[id]["config_client"], &client) != nil || !rateUpSlot.MatchString(client.BG) {
			continue
		}
		json.Unmarshal(activities[id]["mark"], &mark)
		if owner, ok := owners[client.BG]; !ok || mark > marks[client.BG] || mark == marks[client.BG] && id > owner {
			owners[client.BG], marks[client.BG] = id, mark
		}
	}
	return owners
}
