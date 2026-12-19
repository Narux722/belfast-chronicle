//go:build !core

package game

// Free packs (local, single-player): a real-money pack (ChargeCommand,
// CS_11501) is still refused with 5002, so the client never calls the
// platform SDK and nothing is ever charged (see charge.go), but its contents
// are mailed to the commander: the pack's gems (gem + extra_gem, as paid
// gems) and its extra_service_item drops. Many packs already say "the Pack
// will be sent to your mailbox". What a pack does beyond items is done too
// (applyPackEffects): the level boost's level and the pass packs' paid track
// and PT (UnlockCruisePaid); the monthly card's daily gems are not.
//
// The packs come from the client's pay_data_display, which belfast's data
// doesn't have: server/pay_data_display.json, converted from the client Lua
// (a Lua table turned into JSON). On/off in server/free_packs.json
// ({"enabled": true}).

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type payPack struct {
	ID   uint32
	Name string
	// CruisePass: a cruise pass pack (passes.go passPacks): the purchase
	// unlocks the pass's paid track and adds its pt (tx.UnlockCruisePaid)
	// instead of mailing its pt items, which would count them twice
	CruisePass bool
	Gems       uint32
	Drops      [][3]uint32
	Skipped    int // drops belfast can't store
	Descrip    string
	// Service is pay_data_display.extra_service: 0 gems, 2 the monthly card
	// (its items are a day's, mailed every day for monthCardDays by the card,
	// monthcard.go), 3 items, 4 a cruise
	// pass, 6 a skin
	Service uint32
	// LevelTo is the commander level the pack raises to ("Upgrade to
	// Commander Lv. 70", the level boost pack), 0 none
	LevelTo uint32
	// Direct are drops the mail can't carry but the purchase can store
	// itself: combat UI themes (attire, as grantDrops keeps them)
	Direct [][3]uint32
	// Picks are random boxes opened at purchase: one of each list is drawn
	// (item_virtual_data_statistics display_icon, e.g. Random Blueprint)
	Picks [][][3]uint32
}

// gearBoxLine is a gear box's display line: "+6 Twin 120mm Main Gun Mount
// T2*3" (enhancement, name, tech, count).
var gearBoxLine = regexp.MustCompile(`^\+(\d+)\s+(.+?)\s+T(\d+)\*(\d+)\s*$`)

// gearBoxes are the boxes whose contents only their display text lists, one
// gear per line (the Rapid Training Gear Pack, 69001): each line's gear is
// the base of that name and tech (equip_data_template prev 0, the lowest id
// when several) followed next enhancement times. A box with a line that
// doesn't resolve is left out.
var gearBoxes = sync.OnceValue(func() map[uint32][][3]uint32 {
	boxes := map[uint32][][3]uint32{}
	virtual, err := gamedata.Table[struct {
		Type    uint32 `json:"type"`
		Display string `json:"display"`
	}]("item_virtual_data_statistics")
	if err != nil {
		return boxes
	}
	stats, err := gamedata.Table[struct {
		Name string `json:"name"`
		Tech uint32 `json:"tech"`
	}]("equip_data_statistics")
	if err != nil {
		return boxes
	}
	templates, err := gamedata.Table[struct {
		Prev uint32 `json:"prev"`
		Next uint32 `json:"next"`
	}]("equip_data_template")
	if err != nil {
		return boxes
	}
	bases := map[string]uint32{} // "name|tech" -> lowest base id
	for id, row := range stats {
		if template, ok := templates[id]; !ok || template.Prev != 0 {
			continue
		}
		key := fmt.Sprintf("%s|%d", strings.TrimSpace(row.Name), row.Tech)
		if old, ok := bases[key]; !ok || id < old {
			bases[key] = id
		}
	}
	for id, row := range virtual {
		if row.Type != 98 || !strings.Contains(row.Display, "*") {
			continue
		}
		var contents [][3]uint32
		resolved := true
		for _, line := range strings.Split(row.Display, "\n") {
			match := gearBoxLine.FindStringSubmatch(strings.TrimSpace(line))
			if match == nil {
				continue
			}
			plus, _ := strconv.Atoi(match[1])
			tech, _ := strconv.Atoi(match[3])
			count, _ := strconv.ParseUint(match[4], 10, 32)
			gear, ok := bases[fmt.Sprintf("%s|%d", strings.TrimSpace(match[2]), tech)]
			for step := 0; ok && step < plus; step++ {
				gear = templates[gear].Next
				ok = gear != 0
			}
			if !ok || count == 0 {
				resolved = false
				break
			}
			contents = append(contents, [3]uint32{dropTypeEquip, gear, uint32(count)})
		}
		if resolved && len(contents) > 0 {
			boxes[id] = contents
		}
	}
	return boxes
})

// randomBoxes are the virtual items whose display_icon lists what they open
// into (Random Blueprint: one of six blueprints), by id.
var randomBoxes = sync.OnceValue(func() map[uint32][][3]uint32 {
	rows, err := gamedata.Table[struct {
		DisplayIcon json.RawMessage `json:"display_icon"`
	}]("item_virtual_data_statistics")
	boxes := map[uint32][][3]uint32{}
	if err != nil {
		return boxes
	}
	for id, row := range rows {
		var icons [][]uint32
		if json.Unmarshal(row.DisplayIcon, &icons) != nil || len(icons) == 0 {
			continue
		}
		var options [][3]uint32
		for _, icon := range icons {
			if len(icon) >= 3 && icon[2] > 0 {
				options = append(options, [3]uint32{icon[0], icon[1], icon[2]})
			}
		}
		if len(options) > 0 {
			boxes[id] = options
		}
	}
	return boxes
})

// pay_data_display.extra_service values with an effect beyond items
const (
	payServiceMonthCard = 2
	monthCardDays       = 30
)

// payLevelText reads the level a pack raises to in its first_text.
var payLevelText = regexp.MustCompile(`(?i)Lv\.?\s*(\d+)`)

// virtualTypeLevelBoost is item_virtual_data_statistics.virtual_type of the
// "Instant Commander Level N" items packs carry.
const virtualTypeLevelBoost = 23

// levelBoostItems are the level boost virtual items, the level each raises
// to (read from the name).
var levelBoostItems = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		Name        string `json:"name"`
		VirtualType uint32 `json:"virtual_type"`
	}]("item_virtual_data_statistics")
	levels := map[uint32]uint32{}
	if err != nil {
		return levels
	}
	digits := regexp.MustCompile(`(\d+)`)
	for id, row := range rows {
		if row.VirtualType != virtualTypeLevelBoost {
			continue
		}
		if match := digits.FindStringSubmatch(row.Name); match != nil {
			if level, err := strconv.ParseUint(match[1], 10, 32); err == nil {
				levels[id] = uint32(level)
			}
		}
	}
	return levels
})

var (
	freePacksOn bool
	payPacks    map[uint32]payPack
	// repeatPassPt: every free purchase of a pass pack adds its pt, not only
	// the first; randomSkinLacking: a Random Skin draws
	// among the skins the commander lacks while there are any
	repeatPassPt, randomSkinLacking bool
)

// loadFreePacks reads server/free_packs.json and server/pay_data_display.json.
func loadFreePacks() error {
	freePacksOn, payPacks = false, nil
	repeatPassPt, randomSkinLacking = false, false
	raw, err := gamedata.ServerFile("free_packs.json")
	if err != nil || raw == nil {
		return err
	}
	var config struct {
		Enabled           bool `json:"enabled"`
		RepeatPassPt      bool `json:"repeat_pass_pt"`
		RandomSkinLacking bool `json:"random_skin_lacking_first"`
	}
	if err := gamedata.DecodeStrict(raw, &config); err != nil {
		return fmt.Errorf("server/free_packs.json: %w", err)
	}
	if !config.Enabled {
		return nil
	}
	repeatPassPt, randomSkinLacking = config.RepeatPassPt, config.RandomSkinLacking
	raw, err = gamedata.ServerFile("pay_data_display.json")
	if err != nil {
		return err
	}
	if raw == nil {
		logger.WithFields("FreePacks").Warn("server/pay_data_display.json missing: free packs off")
		return nil
	}
	var rows map[string]struct {
		Name      string          `json:"name"`
		Gem       uint32          `json:"gem"`
		ExtraGem  uint32          `json:"extra_gem"`
		Items     json.RawMessage `json:"extra_service_item"`
		Descrip   string          `json:"descrip"`
		Service   uint32          `json:"extra_service"`
		FirstText string          `json:"first_text"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return fmt.Errorf("server/pay_data_display.json: %w", err)
	}
	payPacks = make(map[uint32]payPack, len(rows))
	for key, row := range rows {
		id, err := strconv.ParseUint(key, 10, 32)
		if err != nil {
			continue
		}
		pack := payPack{ID: uint32(id), Name: row.Name, Gems: row.Gem + row.ExtraGem, Descrip: row.Descrip, Service: row.Service}
		if _, ok := passPacks()[uint32(id)]; ok && pack.Service == payServiceCruisePass {
			pack.CruisePass = true
			payPacks[uint32(id)] = pack
			continue
		}
		if match := payLevelText.FindStringSubmatch(row.FirstText); match != nil && strings.Contains(strings.ToLower(row.FirstText), "commander") {
			if level, err := strconv.ParseUint(match[1], 10, 32); err == nil {
				pack.LevelTo = uint32(level)
			}
		}
		days := uint32(1)
		var items [][]uint32
		// the monthly card's daily items: mailed day by day by the card
		// (monthcard.go, applyFreePack), not with the purchase
		if pack.Service != payServiceMonthCard && json.Unmarshal(row.Items, &items) == nil { // "" when the pack has none
			for _, item := range items {
				if len(item) < 3 || item[2] == 0 {
					continue
				}
				// "Instant Commander Level 70" (virtual_type 23): the level
				// boost itself, applied instead of mailed
				// (packs list it as an item, drop type 2, or a virtual one)
				if level := levelBoostItems()[item[1]]; (item[0] == dropTypeItem || item[0] == dropTypeVItem) && level > 0 {
					pack.LevelTo = max(pack.LevelTo, level)
					continue
				}
				if !mailStorable(item[0], item[1]) {
					switch _, ok := combatUIs[item[1]]; {
					case len(gearBoxes()[item[1]]) > 0 && (item[0] == dropTypeItem || item[0] == dropTypeVItem):
						// a gear box: its gear, item[2] boxes' worth
						for _, gear := range gearBoxes()[item[1]] {
							pack.Drops = append(pack.Drops, [3]uint32{gear[0], gear[1], gear[2] * item[2] * days})
						}
					case item[0] == dropTypeCombatUI && ok:
						pack.Direct = append(pack.Direct, [3]uint32{item[0], item[1], 1})
					case item[0] == dropTypeCG:
						// a CG illustration: stored directly (the client adds it
						// itself on the purchase notice, ChargeSuccessCommand)
						pack.Direct = append(pack.Direct, [3]uint32{item[0], item[1], 1})
					case len(randomBoxes()[item[1]]) > 0 && (item[0] == dropTypeItem || item[0] == dropTypeVItem):
						for n := uint32(0); n < item[2]*days; n++ {
							pack.Picks = append(pack.Picks, randomBoxes()[item[1]])
						}
					default:
						pack.Skipped++
					}
					continue
				}
				pack.Drops = append(pack.Drops, [3]uint32{item[0], item[1], item[2] * days})
			}
		}
		payPacks[uint32(id)] = pack
	}
	freePacksOn = true
	logger.WithFields("FreePacks").Info(fmt.Sprintf("on: %d real-money packs are mailed for free (the purchase itself stays refused)", len(payPacks)))
	return nil
}

// freePack is what a purchase of pack id does: the mail (no attachments when
// everything is given directly), the drops stored directly (combat UIs, and
// what the random boxes opened into that the mail can't carry), and the pack.
// ok is false when the pack is unknown or does nothing belfast can store.
type freePack struct {
	mail   Mail
	direct []*protobuf.DROPINFO
	pack   payPack
}

func payDrop(drop [3]uint32) *protobuf.DROPINFO {
	return &protobuf.DROPINFO{Type: proto.Uint32(drop[0]), Id: proto.Uint32(drop[1]), Number: proto.Uint32(drop[2])}
}

func openFreePack(id uint32) (freePack, bool) {
	pack, known := payPacks[id]
	if !freePacksOn || !known {
		return freePack{pack: pack}, false
	}
	var attachments, direct []*protobuf.DROPINFO
	if pack.Gems > 0 {
		attachments = append(attachments, &protobuf.DROPINFO{Type: proto.Uint32(dropTypeResource), Id: proto.Uint32(resourceGemPaid), Number: proto.Uint32(pack.Gems)})
	}
	for _, drop := range pack.Drops {
		attachments = append(attachments, payDrop(drop))
	}
	for _, drop := range pack.Direct {
		direct = append(direct, payDrop(drop))
	}
	opened := 0
	for _, options := range pack.Picks {
		drop := options[rand.IntN(len(options))]
		switch {
		case mailStorable(drop[0], drop[1]):
			attachments = append(attachments, payDrop(drop))
		case storableDrop(drop[0], drop[1]):
			direct = append(direct, payDrop(drop))
		default:
			continue
		}
		opened++
	}
	if len(attachments) == 0 && len(direct) == 0 && pack.LevelTo == 0 && !pack.CruisePass {
		return freePack{pack: pack}, false
	}
	content := "Free purchase on the local server: the game shows the store as under maintenance so nothing is charged, and the pack's contents come in this mail."
	if len(direct) > 0 {
		content += " Battle UI themes and CG illustrations are added to your account directly: log in again to see them."
	}
	if opened > 0 {
		content += fmt.Sprintf(" %d random boxes were opened.", opened)
	}
	switch {
	case pack.LevelTo > 0:
		content += fmt.Sprintf(" Your commander goes up to level %d (if below it): log in again to see it.", pack.LevelTo)
	case pack.Service == payServiceMonthCard:
		content += fmt.Sprintf(" Trade License: its supplies arrive by mail every day for %d days.", monthCardDays)
	case pack.CruisePass:
		content += " The pass's paid rewards are unlocked and its points added."
	}
	if pack.Skipped > 0 {
		content += fmt.Sprintf(" (%d items of the pack can't be stored on this server and are left out.)", pack.Skipped)
	}
	title := pack.Name
	if title == "" {
		title = fmt.Sprintf("Pack %d", id)
	}
	mail := Mail{Title: title, Sender: "Shop", Content: content, Attachments: attachments}
	return freePack{mail: mail, direct: direct, pack: pack}, true
}

// applyFreePack does a free purchase in its transaction: the effects, the
// drops stored directly, then the mail (when it carries anything).
func (tx *Tx) applyFreePack(purchase freePack) (string, error) {
	effect, err := tx.applyPackEffects(purchase.pack)
	if err != nil {
		return "", err
	}
	if purchase.pack.Service == payServiceMonthCard {
		// the card itself, its daily package by mail (monthcard.go)
		if started, err := tx.buyMonthCard(time.Now()); err != nil {
			return "", err
		} else if started {
			effect = "Trade License running, its supplies mailed every day"
		}
	}
	// Black Friday's lucky bags earn a skin coupon (eventpages.go)
	if counted, err := tx.CountCouponPack(purchase.pack.ID); err != nil {
		return "", err
	} else if counted {
		if effect != "" {
			effect += ", "
		}
		effect += "skin coupon counted"
	}
	if len(purchase.direct) > 0 {
		if err := tx.grantDrops(purchase.direct); err != nil {
			return "", err
		}
		if effect != "" {
			effect += ", "
		}
		effect += fmt.Sprintf("%d stored directly", len(purchase.direct))
	}
	if len(purchase.mail.Attachments) > 0 {
		if err := tx.SendMail(purchase.mail); err != nil {
			return "", err
		}
	}
	return effect, nil
}

// resourceGemPaid is player_resource 4, the gems bought with money.
const resourceGemPaid = 4

// applyPackEffects does what the pack does beyond its mailed items, in the
// purchase's transaction: the level boost (as SetCommanderLevel, without
// kicking the commander, who sees it at the next login) and the cruise
// pass's paid track. It returns what it did, for the log.
func (tx *Tx) applyPackEffects(pack payPack) (string, error) {
	switch {
	case pack.LevelTo > 0:
		commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
		if err != nil {
			return "", err
		}
		level := min(pack.LevelTo, commanderMaxLevel)
		if commander.Level >= level {
			return "", nil
		}
		if err := tx.SetCommanderExp(tx.ctx, db.SetCommanderExpParams{Level: level, Exp: 0, ID: tx.commanderID}); err != nil {
			return "", err
		}
		tx.event(TaskEvent{SubType: TaskSubLevel, Count: level})
		if err := tx.researchUnlocked(commander.Level, level); err != nil {
			return "", err
		}
		return fmt.Sprintf("level %d -> %d", commander.Level, level), nil
	case pack.CruisePass:
		unlocked, err := tx.UnlockCruisePaid(pack.ID) // passes.go
		if err != nil {
			return "", err
		}
		if !unlocked {
			return "cruise pass not running or already unlocked", nil
		}
		return "cruise pass paid track unlocked", nil
	}
	return "", nil
}

// mailFreePack mails a real-money pack's contents for free (localCharge,
// when the rotation's shop doesn't take the purchase); the purchase itself
// stays refused, so the SDK is never called.
func (game *Game) mailFreePack(client *connection.Client, shopID uint32) {
	purchase, ok := openFreePack(shopID)
	if !ok {
		return
	}
	pack := purchase.pack
	var effect string
	err := game.tx(context.Background(), client, func(tx *Tx) (err error) {
		effect, err = tx.applyFreePack(purchase)
		return err
	})
	if err != nil {
		logger.WithFields("FreePacks", logger.FieldValue("shop", shopID)).Warn(err.Error())
		return
	}
	if effect != "" {
		effect = " (" + effect + ")"
	}
	logger.WithFields("FreePacks", logger.FieldValue("commander", client.CommanderID), logger.FieldValue("shop", shopID)).Info("mailed for free: " + pack.Name + effect)
}

// localRepeatPassPt tells whether each free purchase of a pass pack adds its
// PT (repeat_pass_pt; the official game, only the first).
func localRepeatPassPt() bool {
	return repeatPassPt
}

// localRandomSkinPool is a Random Skin's pool: with random_skin_lacking_first,
// only the missing ones while there are some; otherwise the whole pool, as the
// official game.
func localRandomSkinPool(pool []randomSkinOption, owned map[uint32]bool) []randomSkinOption {
	if !randomSkinLacking {
		return pool
	}
	var lacking []randomSkinOption
	for _, option := range pool {
		if !owned[option.skin] {
			lacking = append(lacking, option)
		}
	}
	if len(lacking) == 0 {
		return pool
	}
	return lacking
}

// The layer comes in through the engine's extension points.
func init() {
	passPtEveryPurchaseExt = localRepeatPassPt
	randomSkinPoolExt = localRandomSkinPool
}
