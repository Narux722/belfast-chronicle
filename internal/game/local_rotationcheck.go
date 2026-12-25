//go:build !core

package game

// `belfast events check <rotation>` (local, 2026-11-29): what of a rotation
// works before activating it, piece by piece (phase
// 0). For each activity: its type, its tab and page, whether the client has
// the page's prefab (the $azhash$ bundle list in .cache/assets/hash, as the
// 2026-11-28 validation did), whether the server
// answers it, and what it needs (PT kind, shop currency, banner pool, maps,
// missions counted). Then the warnings the client's own rules give: one
// Campaign entry, one limited construction per pool, banners without
// rate_tip, gem shop packs the client won't show.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// how the server stands with an activity type
const (
	checkWorks   = "works"
	checkPassive = "passive"
	checkTry     = "to test"
	checkMissing = "MISSING" // no handler: the client sends CS_11202 and the server refuses it
	checkReview  = "review"  // a type no list knows
)

// How the check sees an activity type:
//   - the server answers its CS_11202 when the dispatcher has a handler for
//     it: activityOperation, the function handleActivityOperation itself
//     uses, so the list is the dispatcher's own (it was once a list
//     here, which said 100 and 111 worked and they didn't);
//   - "no handler" (MISSING) when the client operates it with CS_11202 and
//     the dispatcher has none: checkClientOperated;
//   - the types other packets serve (their own requests or data the client
//     reads), the passive ones (nothing to answer: buffs, rankings,
//     displays) and the ones to try in the game;
//   - any other type is to review.
var (
	// checkClientOperated are the types the client sends CS_11202 for: the
	// branches of ActivityOperationCommand [client:
	// controller/command/activity/activityoperationcommand.lua, its
	// [ActivityConst.ACTIVITY_TYPE_*] keys, 47], and the other commands
	// that send it, mapped type by type [client: each type's own
	// command]: 15 FetchNpcShipActivity, 19 Vote, 134 the
	// love letter mail (29 isn't operated: valentinemail.go), 32/53/106/109/112/114/118, 51 Monopoly, 117
	// UnlockStory, 135 Town, 137 Reverse Pac-Man, 140 Mall; and 76, the
	// event commissions, whose command sends it through
	// EventProxy:SendEventRequest [client: activitycollectioneventcommand.lua]
	// (missed before). Left out: 60 (Juustagram goes by CS_117xx; only the
	// idol PT ranking sends cmd 6) and 56 (returning players,
	// accepted for one player).
	checkClientOperated = map[uint32]bool{
		1: true, 3: true, 4: true, 5: true, 6: true, 8: true, 9: true, 14: true, 18: true, 20: true,
		21: true, 22: true, 33: true, 40: true, 42: true, 45: true, 49: true, 50: true, 55: true, 59: true,
		61: true, 63: true, 64: true, 67: true, 71: true, 72: true, 73: true, 75: true, 78: true, 81: true,
		85: true, 87: true, 90: true, 91: true, 92: true, 97: true, 100: true, 102: true, 105: true, 111: true,
		124: true, 125: true, 127: true, 131: true, 133: true, 142: true, 1001: true,
		15: true, 19: true, 32: true, 51: true, 53: true, 106: true, 109: true, 112: true, 114: true,
		117: true, 118: true, 134: true, 135: true, 137: true, 138: true, 140: true, 76: true, 116: true, 96: true, 99: true, 95: true, 98: true,
		107: true,
		// local (DATE A LANE): the collab boss rush (132) sends cmd 1 and 2
		// like the boss rush's [client: bossrushtracingcommand.lua,
		// bossrushsettlementcommand.lua]; until collabbossrush.go it was in
		// checkOtherPackets for its CS_26081, and the check said "works"
		// while its series couldn't be fought
		132: true,
	}
	// checkOtherPackets are the types other packets serve: 12 the maps
	// (CS_13101), 13 the tasks (CS_20xxx), 16 and 94 the PT and boss rush
	// rankings, 26 and 80 the build rate and free builds (construction), 27
	// the general shop's item (CS_16001), 52 the event bosses
	// (activitybosses.go), 57 the mini-games
	// (CS_26xxx), 69 the PR-Catchup blueprints (the research commands),
	// 83 and 120 shops, 86 and 89 task pools, 103 the collection, 123 the
	// variable boss
	checkOtherPackets = map[uint32]bool{
		12: true, 13: true, 16: true, 26: true, 27: true, 52: true, 57: true, 69: true, 80: true,
		83: true, 86: true, 89: true, 94: true, 103: true, 120: true, 123: true,
		// local: the Atelier (88) synthesizes with CS_26051/53/55
		// [client: ateliercompositecommand.lua], atelier.go
		88: true,
		// local: the commission merits (11, ACTIVITY_TYPE_EVENT)
		// come with the commissions' own replies (commissionmerits.go); the
		// colouring book (43) has its own requests CS_26002/04/06/08
		// (coloring.go) and so does the auction game (136, CS_234xx,
		// auction.go)
		11: true, 43: true, 136: true,
		// local (2026-12-06): Valentine's (29, ACTIVITY_TYPE_LOVE_LETTER) has no
		// operation: the gift comes by mail at login (valentinemail.go)
		29: true,
		// local: 121 (NOT_TRACEABLE, the US Christmas 2024 page) is a
		// list of tasks by day that come in SC_20201 and are claimed with
		// CS_20205 (tasks.go taskActivityTypes) [client: totaltaskproxy.lua]
		121: true,
	}
	// 115 (the UR exchange page) doesn't operate: its exchange is a purchase in its shop
	// (type 14) [client: config_client.shopId, ON_ACT_SHOPPING]. Pages
	// that only read their activity [client: activityproxy.lua, activity.lua
	// and their pages]: 38 the player summary, 101 the survey, 108 the gift
	// shop's page; 128 (COMMON_BUFF) the client only names in
	// activityconst.lua; 23 has no ActivityConst at all. 107 (TRAIN) is the
	// Ninjutsu Dojo, operated by SenrankaguraTrainCommand (train.go).
	checkPassiveTypes = map[uint32]bool{
		0: true, 23: true, 30: true, 36: true, 38: true, 41: true, 58: true, 101: true,
		108: true, 115: true, 128: true,
		// local: 70 (CLIENT_DISPLAY) only shows links to shops
		// [client: activity.lua isShow, display_link]
		70: true,
		// local: 46 (BOSS_RANK) is a leaderboard the boss scene
		// asks the billboard for (GET_POWERRANK, answered empty: billboard.go);
		// 113 (STORE_DATE) the client only names in activityconst.lua
		46: true, 113: true,
		// local: 126 (DAILY_STAGE_BONUS) only shows a drop on the
		// daily challenges' cards; the server adds it to their clears
		// (dailystagebonus.go)
		126: true,
		// local: 122 is the counter of the US Christmas 2024 page
		// (its Gacha Tokens, virtual_type 101, add to its data1: island_draw.go
		// addDrawTickets) [client: uschristmas2024page.lua awardNum, drop.lua]
		122: true,
	}
	// 57 (mini-games) is handled: hub tickets, stages and the final reward
	checkTryTypes  = map[uint32]bool{60: true}
	checkTypeNames = map[uint32]string{
		0: "nothing", 1: "banner", 3: "7-day login", 4: "level rewards", 6: "monthly sign-in",
		10: "construction reward", 12: "maps", 13: "missions", 14: "event shop",
		16: "PT ranking", 18: "mission list", 19: "vote", 21: "picture puzzle",
		26: "construction rate", 27: "general shop item", 30: "buff", 36: "EX ranking",
		41: "virtual bag", 51: "dice", 52: "boss", 55: "wishing well", 57: "mini-game",
		58: "ship buff", 60: "Juustagram", 68: "coupons", 74: "PT", 80: "free construction",
		85: "construction (new)", 86: "skin magazine", 87: "PT frame", 88: "atelier",
		93: "boss rush", 94: "boss rush ranking", 100: "hot springs", 103: "collection",
		110: "random missions", 111: "boss", 115: "UR exchange", 117: "story", 119: "shop with a choice",
		123: "boss", 124: "coupons (count)", 174: "PT", 1001: "puzzle (connect)",
		15: "lent ship", 23: "no constant", 38: "summary", 67: "buildings", 69: "PR blueprints",
		76: "event commissions", 91: "hot springs", 101: "survey", 107: "training",
		108: "gifts", 128: "buff", 135: "Town", 137: "Reverse Pac-Man", 140: "Mall",
		11: "commission merits", 43: "coloring", 46: "boss ranking", 113: "shop date", 136: "auction",
		121: "missions by day", 122: "token counter", 116: "frontier town",
		96: "workbench", 97: "island buildings", 99: "carved gifts", 95: "island", 98: "flower field",
		132: "collaboration boss rush", 63: "New Year shrine", 138: "gift for outfits",
	}
	// checkCountedSubTypes are the task sub types the server counts or works
	// out (tx.event callers, clienttaskprogress.go, questprogress.go); the
	// 2001-2999 ones the client reports
	checkCountedSubTypes = map[uint32]bool{
		2: true, 11: true, 12: true, 16: true, 18: true, 20: true, 21: true, 23: true, 24: true, 26: true, 27: true,
		30: true, 31: true, 34: true, 36: true, 37: true, 40: true, 41: true, 42: true, 50: true, 52: true,
		60: true, 61: true, 71: true, 80: true, 85: true, 90: true, 91: true, 106: true, 107: true, 108: true, 110: true,
		114: true, 120: true, 121: true, 130: true, 156: true, 161: true, 170: true, 182: true, 185: true,
		186: true, 350: true, 400: true, 402: true, 403: true, 415: true, 417: true, 421: true, 422: true, 423: true,
		424: true, 425: true, 430: true, 431: true, 432: true, 433: true, 500: true, 502: true, 1000: true,
		1001: true, 1002: true, 1005: true, 1007: true, 1010: true, 1011: true, 1012: true, 1013: true, 1014: true,
		1015: true, 1017: true, 1020: true, 1021: true, 1023: true, 1026: true, 1032: true, 1040: true,
		1041: true, 1050: true, 9001: true, 9002: true, 9003: true, 1006: true,
		// questmore.go, chapterfever.go
		13: true, 109: true, 410: true, 411: true, 412: true, 413: true, 414: true, 434: true, 436: true, 1060: true,
		// the ones the code already counted that were missing here
		// (84, 211, 1027 questprogress.go; 418 singleevents.go; 180 and 306 META;
		// 3001-3007 the auction) and the new ones (14 and 82 on passing, 122 the
		// gold spent, 123 what an activity spent, questmore.go the others)
		84: true, 211: true, 304: true, 1027: true, 418: true, 180: true, 306: true,
		3001: true, 3002: true, 3003: true, 3004: true, 3005: true, 3006: true, 3007: true,
		14: true, 33: true, 35: true, 45: true, 63: true, 82: true, 99: true, 122: true, 123: true, 131: true,
		9005: true, 9007: true, 9008: true, 9009: true,
		// A DATE A LANE sector seized (clienttaskprogress.go, collabbossrush.go)
		426: true,
	}
)

func checkTypeName(kind uint32) string {
	if name, ok := checkTypeNames[kind]; ok {
		return name
	}
	return fmt.Sprintf("type %d", kind)
}

func checkServer(kind uint32) string {
	switch {
	case activityOperation(kind) != nil, checkOtherPackets[kind]:
		return checkWorks
	case checkClientOperated[kind]:
		return checkMissing
	case checkPassiveTypes[kind]:
		return checkPassive
	case checkTryTypes[kind]:
		return checkTry
	}
	return checkReview
}

// checkActivityRow is what the check reads of an activity_template row.
type checkActivityRow struct {
	Type         uint32          `json:"type"`
	ConfigID     uint32          `json:"config_id"`
	ConfigData   json.RawMessage `json:"config_data"`
	ConfigClient json.RawMessage `json:"config_client"`
	IsShow       uint32          `json:"is_show"`
	PageCore     string          `json:"page_core"`
	PageInfo     json.RawMessage `json:"page_info"`
}

// checkAddedBundles are the bundles the local CDN adds to the client's list
// (local_cdn.json "added": the screens rescued from older official lists and
// the Events bar images of a client patch), lowercase.
func checkAddedBundles() map[string]bool {
	path := gamedata.LocalCDNConfigPath()
	var cfg struct {
		Added []string `json:"added"`
	}
	added := map[string]bool{}
	if raw, err := os.ReadFile(path); err == nil && json.Unmarshal(raw, &cfg) == nil {
		for _, name := range cfg.Added {
			added[strings.ToLower(name)] = true
		}
	}
	return added
}

// checkBarEntry tells whether the Events bar has an entry for one of the
// activities (the client patch names its images
// activitybanner/rot_<kind>_<activity>, kind "mapas" for maps; the local CDN
// adds them).
func checkBarEntry(added map[string]bool, kind string, ids ...uint32) bool {
	for _, id := range ids {
		if added[fmt.Sprintf("activitybanner/rot_%s_%d", kind, id)] {
			return true
		}
	}
	return false
}

// clientBundles is the client's bundle list ($azhash$ in .cache/assets/hash,
// the newest one) plus the ones the local CDN adds, nil when there's none.
func clientBundles() map[string]bool {
	files, _ := filepath.Glob(filepath.Join(".cache", "assets", "hash", "$azhash$*"))
	if len(files) == 0 {
		return nil
	}
	sort.Strings(files)
	f, err := os.Open(files[len(files)-1])
	if err != nil {
		return nil
	}
	defer f.Close()
	bundles := map[string]bool{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		name, _, _ := strings.Cut(scanner.Text(), ",")
		bundles[name] = true
	}
	for name := range checkAddedBundles() {
		bundles[name] = true
	}
	return bundles
}

// checkIDs reads every number of a config_data (nested lists too).
func checkIDs(raw json.RawMessage) []uint32 {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	var ids []uint32
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case float64:
			if v > 0 {
				ids = append(ids, uint32(v))
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		}
	}
	walk(value)
	return ids
}

// RotationCheck writes the check of rotation id (the active one when empty).
func RotationCheck(id string, out io.Writer) error {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no rotation file")
	}
	if id == "" {
		id = config.Active
	}
	rotation, found := config.Find(id)
	if !found {
		return fmt.Errorf("rotation %q is not in the file", id)
	}
	activities, err := gamedata.Table[checkActivityRow]("activity_template")
	if err != nil {
		return err
	}
	pts, _ := gamedata.Table[struct {
		Type uint32 `json:"type"`
		Pt   uint32 `json:"pt"`
	}]("activity_event_pt")
	shopGoods, _ := gamedata.Table[struct {
		Activity     uint32 `json:"activity"`
		ResourceType uint32 `json:"resource_type"`
	}]("activity_shop_template")
	chapters, _ := gamedata.Table[struct {
		ActID uint32 `json:"act_id"`
	}]("chapter_template")
	shopRows, _ := gamedata.Table[struct {
		Genre string `json:"genre"`
	}]("shop_template")
	bundles := clientBundles()
	added := checkAddedBundles()

	fmt.Fprintf(out, "Rotation %s: %s\n", rotation.ID, rotation.Name)
	if bundles == nil {
		fmt.Fprintln(out, "(no client bundle list in .cache/assets/hash: the prefabs are not checked)")
	}
	missing, review := map[uint32][]uint32{}, map[uint32][]uint32{}
	pools := map[uint32][]uint32{}
	var noRateTip []uint32
	type entry struct {
		id, order uint32
	}
	var campaign []entry
	tasksTotal, tasksCounted := 0, 0
	uncounted := map[uint32]int{}
	resourcePT := 0
	packs, packsGift := 0, 0
	var brokenGames []uint32 // local: mini-games whose screen the client lacks
	var noEntry []uint32     // local: pages and scenes the client can't open
	oldBosses := 0           // local: bosses with an old form PT row (local_oldptboss.go)
	rotationIDs := map[uint32]bool{}
	for _, event := range rotation.Events {
		for _, aid := range event.Activities {
			rotationIDs[aid] = true
		}
	}
	for _, event := range rotation.Events {
		fmt.Fprintf(out, "\n== %s (%s)\n", event.Name, event.OfficialStart)
		for _, aid := range event.Activities {
			row, ok := activities[aid]
			if !ok {
				fmt.Fprintf(out, "  %-8d not in activity_template?\n", aid)
				continue
			}
			var page struct {
				Class  string `json:"class_name"`
				UIName string `json:"ui_name"`
			}
			_ = json.Unmarshal(row.PageInfo, &page)
			tab := "no tab"
			prefab := ""
			if row.IsShow > 0 {
				tab = "tab " + page.Class
				if row.PageCore != "" {
					tab = "core " + row.PageCore + " / " + page.Class
				}
				if page.UIName != "" && bundles != nil {
					prefab = "prefab ok"
					if !bundles["ui/"+strings.ToLower(page.UIName)] {
						prefab = "PREFAB MISSING"
					}
				}
			}
			server := checkServer(row.Type)
			switch server {
			case checkMissing:
				missing[row.Type] = append(missing[row.Type], aid)
			case checkReview:
				review[row.Type] = append(review[row.Type], aid)
			}
			var notes []string
			var client map[string]json.RawMessage
			_ = json.Unmarshal(row.ConfigClient, &client)
			// local: screens the client opens only from a main
			// screen button, which its own table ties to its own events
			switch {
			case row.IsShow == 0 || row.PageCore == "" || checkCoreEntry(row.PageCore, rotationIDs, activities):
			case checkBarEntry(added, "nucleo", checkCoreActivities(row.PageCore, rotationIDs, activities)...):
				notes = append(notes, "core in the Events bar (client patch)")
			case strings.Contains(row.PageCore, "Remaster"):
				// a Capsule Rerun's core opens from the reruns button
				// (MainActRemasterActivaingBtn, pg.activity_re), not
				// activity_link_button: not checked here
				notes = append(notes, "to try: rerun core (the main screen's reruns button)")
			default:
				notes = append(notes, "NO ENTRY: core page without a main screen button")
				noEntry = append(noEntry, aid)
			}
			if _, has := client["scene"]; has && !checkSceneEntry(aid) {
				if checkBarEntry(added, "plaza", aid) {
					notes = append(notes, "scene in the Events bar (client patch)")
				} else {
					notes = append(notes, "NO ENTRY: its scene opens from a main screen button tied to another event")
					noEntry = append(noEntry, aid)
				}
			}
			if row.IsShow == 0 && checkBarEntry(added, "mapas", aid) {
				notes = append(notes, "maps from the Events bar (client patch)")
			}
			if row.Type == activityTypeEventMaps {
				oldBosses += checkOldPTBosses(aid)
			}
			switch row.Type {
			case 1:
				pools[row.ConfigID] = append(pools[row.ConfigID], aid)
				note := fmt.Sprintf("pool %d", row.ConfigID)
				if _, has := client["rate_tip"]; !has {
					note += ", no rate_tip"
					noRateTip = append(noRateTip, aid)
				}
				notes = append(notes, note)
			case 12:
				count := 0
				for _, chapter := range chapters {
					if chapter.ActID == aid {
						count++
					}
				}
				note := fmt.Sprintf("%d chapters", count)
				if _, has := client["entrance_bg"]; has {
					var order uint32 = 1
					if raw, ok := client["order"]; ok {
						_ = json.Unmarshal(raw, &order)
					}
					campaign = append(campaign, entry{aid, order})
					note += ", Campaign entrance"
				}
				notes = append(notes, note)
			case 74, 174:
				if pt, ok := pts[row.ConfigID]; ok {
					kind := map[uint32]string{1: "resource", 8: "item", 3: "kills", 4: "other"}[pt.Type]
					if kind == "" {
						kind = fmt.Sprint(pt.Type)
					}
					notes = append(notes, fmt.Sprintf("PT %s %d", kind, pt.Pt))
					if pt.Type == 1 {
						resourcePT++
					}
				}
			case 57:
				// local (2026-11-29): the mini-game's own screen,
				// which the client loads when it's played (r10's 5310 hung
				// the game: ui/MusicGameUI isn't in the 9.3.397 client)
				if missingUI := miniGameMissingUI(row.ConfigID, bundles); len(missingUI) > 0 {
					notes = append(notes, "MINI-GAME SCREEN MISSING: "+strings.Join(missingUI, ", "))
					brokenGames = append(brokenGames, aid)
				}
			case 14:
				// every currency of the shop, sorted (a map's order picked one
				// of two at random)
				count, currencies := 0, map[uint32]bool{}
				for _, goods := range shopGoods {
					if goods.Activity == aid {
						count++
						currencies[goods.ResourceType] = true
					}
				}
				var paid []string
				for _, c := range slices.Sorted(maps.Keys(currencies)) {
					paid = append(paid, strconv.Itoa(int(c)))
				}
				if count == 0 {
					notes = append(notes, "0 goods")
				} else {
					notes = append(notes, fmt.Sprintf("%d goods, paid with %s", count, strings.Join(paid, " and ")))
				}
			case 13, 18, 86, 110:
				ids := checkIDs(row.ConfigData)
				counted := 0
				known := 0
				for _, tid := range ids {
					task, ok := taskConfigs[tid]
					if !ok {
						continue
					}
					known++
					if checkCountedSubTypes[task.SubType] || task.SubType >= 2001 && task.SubType <= 2999 {
						counted++
					} else {
						uncounted[task.SubType]++
					}
				}
				tasksTotal += known
				tasksCounted += counted
				if known > 0 {
					notes = append(notes, fmt.Sprintf("missions %d/%d counted", counted, known))
				}
			}
			fmt.Fprintf(out, "  %-8d %-24s %-9s %-44s %-12s %s\n", aid, checkTypeName(row.Type), server, tab, prefab, strings.Join(notes, "; "))
		}
		for table, ids := range event.Tables {
			if table != "shop_template" {
				continue
			}
			packs += len(ids)
			for _, sid := range ids {
				if strings.HasPrefix(shopRows[sid].Genre, "gift_package") {
					packsGift++
				}
			}
		}
	}

	fmt.Fprintln(out, "\n== Summary")
	fmt.Fprintf(out, "Missions: %d of %d counted.", tasksCounted, tasksTotal)
	if len(uncounted) > 0 {
		var list []string
		for sub, n := range uncounted {
			list = append(list, fmt.Sprintf("sub_type %d ×%d", sub, n))
		}
		sort.Strings(list)
		fmt.Fprintf(out, " Not counted: %s.", strings.Join(list, ", "))
	}
	fmt.Fprintln(out)
	for _, list := range []struct {
		title string
		kinds map[uint32][]uint32
	}{
		{"Types without a handler (the game sends CS_11202 and the server refuses it):", missing},
		{"Types to review (no list of this check knows them):", review},
	} {
		if len(list.kinds) == 0 {
			continue
		}
		fmt.Fprintln(out, list.title)
		for _, kind := range slices.Sorted(maps.Keys(list.kinds)) {
			fmt.Fprintf(out, "  - %s (type %d): %v\n", checkTypeName(kind), kind, list.kinds[kind])
		}
	}
	if len(noEntry) > 0 {
		fmt.Fprintf(out, "NO ENTRY in the client %v: core pages or scenes only a main screen button opens (activity_link_button, a client table tied to their own events). They can't be used; the rest of the event can.\n", noEntry)
	}
	if oldBosses > 0 && !oldPTRowsConverted {
		fmt.Fprintf(out, "Bosses with an old PT row: %d. Their pre-battle screen hangs the game; the server sends them in clearing mode (oldptboss.go) and the map's auto-battle button has to be on before the boss.\n", oldBosses)
	}
	if len(brokenGames) > 0 {
		fmt.Fprintf(out, "MINI-GAMES WITHOUT A SCREEN in the client %v: the game hangs when they are played. Take them out of the rotation (event_rotation.json).\n", brokenGames)
	}
	if resourcePT > 0 {
		fmt.Fprintf(out, "Resource PT pages: %d (the PT comes from the event's maps and missions and adds up in data1: event_pt.json).\n", resourcePT)
	}
	if len(campaign) > 1 {
		sort.Slice(campaign, func(i, j int) bool {
			if campaign[i].order != campaign[j].order {
				return campaign[i].order < campaign[j].order
			}
			return campaign[i].id > campaign[j].id
		})
		if allMapEvents() {
			fmt.Fprintf(out, "Events with maps: %d, each entered from its own page; Campaign goes to the main event, %q (all_map_events).\n", len(campaign), rotationMainEvent())
		} else {
			fmt.Fprintf(out, "Campaign and the battle buttons open the maps of one event (the client picks it; %d have an entrance). Pick it with \"$ maps <n>\" in the world chat (mapevents.go).\n", len(campaign))
		}
	} else if len(campaign) == 1 {
		fmt.Fprintf(out, "Campaign entrance: %d.\n", campaign[0].id)
	}
	for pool, ids := range pools {
		if len(ids) > 1 {
			fmt.Fprintf(out, "Pool %d with %d banners %v: the highest id stays in the pool and the others open on a pool of their own (%d01 on; gamedata/local_rotation.go ownPools).\n", pool, len(ids), ids, pool)
		}
	}
	if len(noRateTip) > 0 {
		var urs []string
		for _, aid := range noRateTip {
			if ur, ok := bannerURs()[aid]; ok {
				urs = append(urs, fmt.Sprintf("%d: %d", aid, ur))
			}
		}
		fmt.Fprintf(out, "Banners without a rate_tip %v: the server features their limited UR (%s), not the ships of another banner of the pool. The game's rates window still shows the text of its own table.\n", noRateTip, strings.Join(urs, ", "))
	}
	if packs > 0 {
		how := "the game doesn't show them (it filters them by date)"
		if shopScheme() != nil {
			how = "the shop sells the ones of the rotation (shop_scheme.json)"
		}
		if extraPacksOn() {
			how += "; \"$ pack <id>\" in the world chat buys them too"
		}
		fmt.Fprintf(out, "Shop packs: %d rows (%d gift ones): %s.\n", packs, packsGift, how)
	}
	// local: the packs, by id (local_rotationpacks.go)
	if list, err := rotationPacks(rotation); err != nil {
		fmt.Fprintf(out, "  (pack list: %v)\n", err)
	} else {
		write := func(title string, packs []rotationPack) {
			if len(packs) == 0 {
				return
			}
			fmt.Fprintf(out, "  %s:\n", title)
			for _, pack := range packs {
				fmt.Fprintf(out, "    $ pack %s\n", pack)
			}
		}
		write("Gem packs (their gems are charged; the box arrives by mail)", list.gift)
		write("Real-money packs that start the same day as an event or its packs (free, by mail)", list.pay)
		if list.skins > 0 {
			fmt.Fprintf(out, "  %d skin shop rows (skins or rentals for event tickets): not needed, every skin is owned already.\n", list.skins)
		}
	}
	return nil
}

// miniGameScreens are the mini-game views whose getUIName doesn't follow their
// own name. EatFoodGameView's own (ui/eatfoodgameui) is gone from the client,
// which kept its board as a layer.
var miniGameScreens = map[string]string{
	"SnackView":            "ui/snack",
	"ShrineView":           "ui/shrine",
	"StackGameView":        "ui/pilegameui",
	"DecodeMiniGameView":   "ui/decodegameui",
	"NewYearSnackView":     "ui/newyearsnack",
	"NewYearShrineView":    "ui/newyearshrine",
	"PokeMoleView":         "ui/pokemolegameui",
	"IdolMasterView":       "ui/idolmastergameui",
	"ValentineQteGameView": "ui/valentineqtegamepage",
	"EatFoodGameView":      "ui/eatfoodgamelayer",
	// the shrine of 2026 is the one of 2025 with its own cards
	"WinterFestival2026ShrineView": "ui/winterfestival2025shrineui",
}

// miniGameMissingUI lists the screens of a mini-game hub's games the client
// doesn't have. A game's screen is its view's getUIName: miniGameScreens, or
// the view name without "View" plus "UI" (MusicGameView: ui/musicgameui), or
// without "Game" too (TowerClimbingGameView: ui/towerclimbingui). Nil without
// a bundle list.
func miniGameMissingUI(hub uint32, bundles map[string]bool) []string {
	if bundles == nil {
		return nil
	}
	games, err := gamedata.Table[struct {
		HubID    uint32 `json:"hub_id"`
		ViewName string `json:"view_name"`
	}]("mini_game")
	if err != nil {
		return nil
	}
	var missing []string
	for _, game := range games {
		if game.HubID != hub || game.ViewName == "" {
			continue
		}
		base := strings.ToLower(strings.TrimSuffix(game.ViewName, "View"))
		// or the view's own name (Fushun3GameView: ui/fushun3gameview)
		candidates := []string{"ui/" + base + "ui", "ui/" + strings.Replace(base, "game", "", 1) + "ui", "ui/" + strings.ToLower(game.ViewName)}
		if screen := miniGameScreens[game.ViewName]; screen != "" {
			candidates = []string{screen}
		}
		if !slices.ContainsFunc(candidates, func(name string) bool { return bundles[name] }) {
			missing = append(missing, candidates[0])
		}
	}
	slices.Sort(missing)
	return missing
}

// checkLinkButtons are activity_link_button's activities (time {"default",
// id}) by button name: the main screen buttons, the client's own table
// (added to ShareCfg, local, fase 5).
func checkLinkButtons() map[string][]uint32 {
	rows, err := gamedata.Table[struct {
		Name string          `json:"name"`
		Time json.RawMessage `json:"time"`
	}]("activity_link_button")
	buttons := map[string][]uint32{}
	if err != nil {
		return buttons
	}
	for _, row := range rows {
		var time []json.RawMessage
		var kind string
		var id uint32
		if json.Unmarshal(row.Time, &time) != nil || len(time) < 2 || json.Unmarshal(time[0], &kind) != nil || kind != "default" || json.Unmarshal(time[1], &id) != nil {
			continue
		}
		buttons[row.Name] = append(buttons[row.Name], id)
	}
	return buttons
}

// checkCoreActivities are the rotation's activities with that page_core.
func checkCoreActivities(core string, rotation map[uint32]bool, activities map[uint32]checkActivityRow) []uint32 {
	var ids []uint32
	for id := range rotation {
		if activities[id].PageCore == core {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// checkCoreEntry tells whether a core page can be opened: a main screen
// core button (event_core*, MainCoreActivityBtn) points at an activity of the
// rotation with that page_core.
func checkCoreEntry(core string, rotation map[uint32]bool, activities map[uint32]checkActivityRow) bool {
	for name, ids := range checkLinkButtons() {
		if !strings.HasPrefix(name, "event_core") {
			continue
		}
		for _, id := range ids {
			if rotation[id] && activities[id].PageCore == core {
				return true
			}
		}
	}
	return false
}

// checkSceneEntry tells whether an activity's scene (config_client.scene, a
// "backhill" such as Heart-Linking's MUSIC_FESTIVAL3) can be opened: a main
// screen button (MainActBackHillBtn and the like) points at that activity.
func checkSceneEntry(activity uint32) bool {
	for _, ids := range checkLinkButtons() {
		if slices.Contains(ids, activity) {
			return true
		}
	}
	return false
}

// checkOldPTBosses counts the bosses of a map activity's chapters with an
// old form pt_drop_display row (oldptboss.go).
func checkOldPTBosses(activity uint32) int {
	old := oldPTExpeditions()
	count := 0
	for _, template := range chapterTemplates {
		if eventMapActivities()[template.mapID] != activity {
			continue
		}
		for _, boss := range template.bosses {
			if len(old[boss]) > 0 {
				count++
			}
		}
	}
	return count
}
