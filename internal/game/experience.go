package game

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"sync" // motor: packageLevels

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// ys.Battle.BattleConst.BattleScore letters, as server/battle_exp.json keys
// its rates
var scoreLetters = map[string]uint32{"D": 0, "C": 1, "B": 2, "A": 3, "S": 4}

// shipRarityUR is ShipRarity.SSR: ships of that rarity level on
// ship_level.exp_ur (Ship:getLevelExpConfig).
const shipRarityUR = 6

// battleExpRates are the server-side battle exp rates of
// server/battle_exp.json (wiki-derived, see its _source fields). Without
// the file only what the official capture shows is known: S-rank ship exp
// (x1.2), the happy morale bonus (x1.2) and the commander exp of a won
// campaign battle (scenarioPlayerExp).
type battleExpRates struct {
	ship   map[uint32]float64 // ship exp by battle score
	energy map[uint32]float64 // ship exp by energy_template id, x1 when absent
	// commander exp: the A-rank exp by ships sortied, the rate by score and
	// by the level gap above a bound
	playerByShips map[uint32]float64
	playerRaid    float64 // motor: a daily raid's, whatever the fleet's size
	playerRank    map[uint32]float64
	playerGaps    levelGaps
	sirenGaps     levelGaps // motor: Operation Siren's (worldcommanderexp.go)
	fromFile      bool
}

type levelGapRate struct {
	Over uint32  `json:"over"`
	Rate float64 `json:"rate"`
}

// motor: levelGaps are the cuts by level gap of a kind of battle, the widest
// first, and whether its commander EXP goes to the nearest whole number instead
// of dropping the fraction (Operation Siren's, worldcommanderexp.go).
type levelGaps struct {
	rates   []levelGapRate
	nearest bool
}

var battleExp battleExpRates

// user_level row: a commander level's exp to the next one and what the
// level holds
type commanderLevelConfig struct {
	Exp           uint32 `json:"exp"`
	MaxCollection uint32 `json:"max_collection"`
	// what the academy's harvests may fill gold and oil up to
	// (Player:getLevelMaxGold / getLevelMaxOil, without a guild's bonus)
	MaxGold uint32 `json:"max_gold"`
	MaxOil  uint32 `json:"max_oil"`
}

var (
	commanderLevels   map[uint32]commanderLevelConfig
	commanderMaxLevel uint32 // the last user_level row (Player:getMaxLevel)
)

// shipLevelExpUR is ship_level exp_ur by level, as shipLevelExp.
var shipLevelExpUR []uint32

func loadExperienceData() error {
	if err := gamedata.Load("user_level", &commanderLevels)(); err != nil {
		return err
	}
	commanderMaxLevel = 0
	for level := range commanderLevels {
		commanderMaxLevel = max(commanderMaxLevel, level)
	}
	if _, ok := commanderLevels[1]; !ok {
		return gamedata.Missing("user_level", "level 1")
	}
	return loadBattleExp()
}

func loadBattleExp() error {
	battleExp = battleExpRates{
		ship:   map[uint32]float64{scoreS: 1.2},
		energy: map[uint32]float64{energyHappy: 1.2},
	}
	raw, err := gamedata.ServerFile("battle_exp.json")
	if err != nil {
		return err
	}
	if raw == nil {
		logger.WithFields("Battle").Warn("no server/battle_exp.json: ship exp only for S rank, commander exp only the capture's for a win")
		return nil
	}
	var file struct {
		Ship   map[string]any `json:"ship_rank_rates"`
		Energy map[string]any `json:"ship_energy_rates"`
		Player struct {
			ByShips map[string]any `json:"by_ships"`
			Raid    float64        `json:"daily_raid"` // motor: a daily raid's own exp
			Rank    map[string]any `json:"rank_rates"`
			Gaps    []levelGapRate `json:"level_gaps"`
			Siren   []levelGapRate `json:"siren_level_gaps"` // motor: Operation Siren's own rules
		} `json:"player_exp"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return fmt.Errorf("battle exp: %w", err)
	}
	battleExp = battleExpRates{
		ship:          rateTable(file.Ship, scoreKey),
		energy:        rateTable(file.Energy, numberKey),
		playerByShips: rateTable(file.Player.ByShips, numberKey),
		playerRaid:    file.Player.Raid, // motor: a daily raid's own exp
		playerRank:    rateTable(file.Player.Rank, scoreKey),
		playerGaps:    levelGaps{rates: file.Player.Gaps},
		sirenGaps:     levelGaps{rates: file.Player.Siren, nearest: true}, // motor: Operation Siren's own rules
		fromFile:      true,
	}
	// the widest gap first
	for _, gaps := range [][]levelGapRate{battleExp.playerGaps.rates, battleExp.sirenGaps.rates} { // motor: the level gaps of both
		slices.SortFunc(gaps, func(a, b levelGapRate) int { return cmp.Compare(b.Over, a.Over) })
	}
	return nil
}

func scoreKey(key string) (uint32, bool) {
	score, ok := scoreLetters[key]
	return score, ok
}

func numberKey(key string) (uint32, bool) {
	n, err := strconv.ParseUint(key, 10, 32)
	return uint32(n), err == nil
}

// rateTable keeps the numbers of a battle_exp.json table, leaving out its
// _source notes.
func rateTable(rows map[string]any, key func(string) (uint32, bool)) map[uint32]float64 {
	table := map[uint32]float64{}
	for name, value := range rows {
		id, okKey := key(name)
		rate, okRate := value.(float64)
		if okKey && okRate {
			table[id] = rate
		}
	}
	return table
}

// energyState is the energy_template row a morale falls in.
func energyState(energy uint32) uint32 {
	for id, row := range energyStates {
		if energy >= row.LowerBound && energy <= row.UpperBound {
			return id
		}
	}
	return 0
}

// shipBattleExp is the exp a ship gets for a battle: expedition exp x rank,
// truncated, and that x morale, x mvp_exp_percent for the MVP and x
// flagship_exp_percent for the flagship, x boost, truncated again. boost is what
// else multiplies it: the operation item's chapter_up, the buffs running, the
// fleet's skills (1 for none). motor: the two steps, and the rates multiplied
// together before the exp, are what gives the numbers of 42 results in
// recordings of the official game, the 1187 of a flagship over 120 of morale in
// 9-1 among them (550 x 1.2 = 660, x 1.7999999999999998).
//
// The three wikis list every campaign stage at the expedition's exp (EN,
// Experience: rank A) and at x 1.2 of it (CN, 推图经验值, and JP, 経験値表:
// rank S). The official capture gave twice that, 230 = 80 x 1.2 x 1.2 (its
// morale) x 2, because of the event running then: "Double XP", 8 September to
// 31 October 2026, for commanders under level 80 (rookie_battle_exp,
// benefitbuffs.go). It isn't a rate of the campaign.
func shipBattleExp(expedition expeditionTemplate, boost float64, score uint32, ship db.Ship, flagship, mvp bool) uint32 { // motor: boost, what else multiplies it, truncated once
	rate, known := battleExp.ship[score]
	if !known {
		return 0
	}
	rest := boost * shipExpRateExt() // motor: an extension point (motor_ext.go)
	if energyRate, ok := battleExp.energy[energyState(ship.Energy)]; ok {
		rest *= energyRate // motor: the rates multiply, the exp is truncated once
	}
	if mvp {
		rest *= float64(mvpExpPercent) / 100 // motor: idem
	}
	if flagship {
		rest *= float64(flagshipExpPercent) / 100
	}
	if buff := shipExpBuffNow(shipGroup(ship.TemplateID)); buff > 0 { // motor: shipexpbuff.go
		rest *= float64(10000+buff) / 10000
	}
	return uint32(math.Min(math.Floor(math.Floor(float64(expedition.Exp)*rate)*rest), math.MaxUint32)) // motor: truncated twice (above)
}

// wholeExp drops the fraction of an exp, as the wikis have it (CN, 公式合集:
// 计算结果去尾), not the unit a product of rates like 1.2 falls short of.
func wholeExp(exp float64) uint32 {
	return uint32(math.Min(math.Floor(exp+1e-6), math.MaxUint32))
}

// battleExpOfFleet is the A-rank commander exp of a fleet's size (a campaign
// battle's, playerBattleExpBase). Sizes the wiki doesn't list take the nearest
// one, logged.
func battleExpOfFleet(ships uint32) float64 {
	base, ok := battleExp.playerByShips[ships]
	if ok || !battleExp.fromFile {
		return base
	}
	nearest := uint32(0) // motor: a size not listed takes the nearest one
	for size := range battleExp.playerByShips {
		if nearest == 0 || absDiff(size, ships) < absDiff(nearest, ships) {
			nearest = size
		}
	}
	logger.WithFields("Battle", logger.FieldValue("ships", ships), logger.FieldValue("as", nearest)).Warn("no commander exp for this fleet size, using the nearest listed")
	return battleExp.playerByShips[nearest]
}

// playerBattleExpBase is the commander exp of a battle (SC_40004 player_exp):
// base, the A-rank exp (battleExpOfFleet, or a daily raid's), x the rank's
// rate, x the one of the first of gaps the commander's level is past over the
// enemy's (battleExp.playerGaps, the widest first: 40 and 20), x boost
// (chapter_up and rookie_battle_exp, 1 for none), truncated (CN wiki,
// 公式合集: 指挥官经验 = 基础经验 × 胜利加成 × 等级差加成, 去尾), or to the nearest
// whole number in Operation Siren.
// motor: the official commander EXP of a battle (playerBattleExpExt gives it by default)
func playerBattleExpBase(enemyLevel, score uint32, base float64, commanderLevel uint32, gaps levelGaps, boost float64) uint32 {
	if !battleExp.fromFile {
		if score > scoreC {
			return wholeExp(scenarioPlayerExp * boost) // motor: boost, what multiplies the exp
		}
		return 0
	}
	rate, known := battleExp.playerRank[score]
	// motor: C and D give none, without a warning: battle_exp.json has no rate
	// for them (no source, 2026-12-01)
	if !known && score <= scoreC {
		return 0
	}
	if !known {
		logger.WithFields("Battle", logger.FieldValue("score", score)).Warn("no commander exp rate for this score, the commander gets no exp")
		return 0
	}
	for _, gap := range gaps.rates { // motor: the gaps of the caller, a campaign's or Operation Siren's
		if commanderLevel > enemyLevel+gap.Over {
			rate *= gap.Rate
			break
		}
	}
	if gaps.nearest { // motor: worldcommanderexp.go
		return uint32(math.Round(base * rate * boost))
	}
	return wholeExp(base * rate * boost) // motor: wholeExp, truncated as the client shows it
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

// addShipExp is Ship:addExp for a battle's exp (accumulate true, as every
// campaign gate passes; what doesn't, the exercises among them, goes through
// trainShip): exp is the progress into the current level,
// ship_level exp (exp_ur for UR ships) per level, up to the ship's
// max_level. At max_level a ship that can_get_proficency keeps the exp,
// up to gameset exp_overflow_max; any other ship's exp is dropped (0 once
// it levels up to it).
func addShipExp(ship *db.Ship, gained uint32) {
	curve := shipLevelExp
	leveling := shipLevelings[ship.TemplateID]
	if leveling.ur {
		curve = shipLevelExpUR
	}
	accumulate := leveling.accumulate
	if ship.Level >= ship.MaxLevel {
		if ship.Exp >= expOverflowMax {
			return
		}
		if !accumulate {
			gained = 0
		}
	}
	ship.Exp += gained
	leveled := false
	for ship.Level < ship.MaxLevel && int(ship.Level) < len(curve) && ship.Exp >= curve[ship.Level-1] {
		ship.Exp -= curve[ship.Level-1]
		ship.Level++
		leveled = true
	}
	if ship.Level >= ship.MaxLevel {
		if accumulate {
			ship.Exp = min(ship.Exp, expOverflowMax)
		} else if leveled {
			ship.Exp = 0
		}
	}
}

// addCommanderExp is Player:addExp: exp is the progress into the current
// level, user_level exp per level; at the last level it keeps adding up.
// A level up counts for the level tasks (SC_20002): the client levels the
// commander itself from player_exp, nothing else is pushed in the capture.
// Reaching the Research Academy's level pushes its projects
// (researchUnlocked).
func addCommanderExp(tx *Tx, gained uint32) error {
	if gained == 0 {
		return nil
	}
	commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	level, exp := commander.Level, commander.Exp+gained
	for level < commanderMaxLevel {
		config, ok := commanderLevels[level]
		if !ok || exp < config.Exp {
			break
		}
		exp -= config.Exp
		level++
	}
	if err := tx.SetCommanderExp(tx.ctx, db.SetCommanderExpParams{Level: level, Exp: exp, ID: tx.commanderID}); err != nil {
		return err
	}
	if level == commander.Level {
		return nil
	}
	tx.event(TaskEvent{SubType: TaskSubLevel, Count: level})
	if err := tx.researchUnlocked(commander.Level, level); err != nil {
		return err
	}
	return nil // motor: the commission teams follow the cleared chapters, not the level (commissionteams.go)
}

// motor: packageLevels is gameset package_lv: the commander level each
// "Instant Commander Level" item (virtual_type 23) raises to.
var packageLevels = sync.OnceValue(func() map[uint32]uint32 {
	levels := map[uint32]uint32{}
	var rows [][]uint32
	if err := gamedata.GamesetDescription("package_lv", &rows); err != nil {
		logger.WithFields("Drops").Warn("gameset package_lv: " + err.Error())
	}
	for _, row := range rows {
		if len(row) >= 2 {
			levels[row[0]] = row[1]
		}
	}
	return levels
})

// motor: raiseToLevel gives the commander the exp left to the start of a level
// (Player:addExpToLevel, what the client does with the item itself), nothing
// past it.
func (tx *Tx) raiseToLevel(target uint32) error {
	commander, err := tx.GetCommander(tx.ctx, tx.commanderID)
	if err != nil {
		return err
	}
	var needed uint32 // motor: idem, the levels in between
	for level := commander.Level; level < min(target, commanderMaxLevel); level++ {
		needed += commanderLevels[level].Exp
	}
	if needed <= commander.Exp {
		return nil
	}
	return addCommanderExp(tx, needed-commander.Exp)
}

// shipExpBooks is the exp one ship exp book gives, by item: the
// item_data_statistics usage_arg of the gameset ship_exp_books items
// (ShipExpItemUsagePage.GetAllItemIDs, the ones this region's table has).
var shipExpBooks map[uint32]uint32

func readShipExpBooks(items map[uint32]itemConfig) error {
	var ids []uint32
	if err := gamedata.GamesetDescription("ship_exp_books", &ids); err != nil {
		return err
	}
	shipExpBooks = map[uint32]uint32{}
	for _, id := range ids {
		row, ok := items[id]
		if !ok {
			continue
		}
		if exp := gamedata.IDs(row.UsageArg); len(exp) > 0 {
			shipExpBooks[id] = exp[0]
		}
	}
	return nil
}

// handleUseShipExpBooks answers UseAddShipExpCommand
// (controller/command/item/useaddshipexpcommand.lua, the ship's level bar
// in its detail page, ShipExpItemUsagePage): books are ship exp books and
// their counts, used on ship_id. On result 0 the client adds their
// usage_arg x num to the ship with Ship:addExp (without accumulating, as
// trainShip) and removes the books itself; nothing else is read. The page
// is only offered below the ship's max level. No official capture has it:
// the reply is built from the Lua alone.
func (game *Game) handleUseShipExpBooks(client *connection.Client, req *protobuf.CS_22011) error {
	err := game.tx(context.Background(), client, func(tx *Tx) error {
		ship, err := tx.GetShip(tx.ctx, db.GetShipParams{ID: req.GetShipId(), CommanderID: tx.commanderID})
		if errors.Is(err, sql.ErrNoRows) {
			return errRefused
		} else if err != nil {
			return err
		}
		if ship.Level >= ship.MaxLevel {
			return errRefused
		}
		exp := uint32(0)
		for _, book := range req.GetBooks() {
			per, ok := shipExpBooks[book.GetId()]
			if !ok {
				return errRefused
			}
			if err := tx.SpendItem(book.GetId(), book.GetNum()); err != nil {
				return err
			}
			exp += per * book.GetNum()
		}
		if exp == 0 {
			return errRefused
		}
		if trainShip(&ship, exp) {
			tx.techPointsChanged()
		}
		if err := tx.UpdateShipBattleState(tx.ctx, db.UpdateShipBattleStateParams{
			Level: ship.Level, Exp: ship.Exp, Intimacy: ship.Intimacy, Energy: ship.Energy, ID: ship.ID, CommanderID: tx.commanderID,
		}); err != nil {
			return err
		}
		_, err = tx.raiseArchive(ship) // motor: and the medals counted from it (trophycounts.go)
		return err
	})
	if err != nil && !refused(err) {
		return err
	}
	return client.Send(&protobuf.SC_22012{Result: result(err)})
}
