package game

import (
	"encoding/json"
	"fmt"
	"slices" // motor: dropSets

	"github.com/ggmolly/belfast/internal/db" // motor: the lent ships (npcsquads.go)
	"github.com/ggmolly/belfast/internal/gamedata"
)

// The campaign's game data, built from the config tables chapter_template,
// expedition_data_template, item_virtual_data_statistics, ship_level,
// energy_template and gameset.

// chapter_template.grids cell kinds (the 4th value of a grid)
const (
	gridBorn  = 1
	gridElite = 4 // an elite spawns here (elite_expedition_list)
	gridEnemy = 6 // an enemy spawns here (expedition_id_weight_list)
	gridBoss  = 8 // the boss spawns here (boss_expedition_id)
	// motor: a submarine fleet starts here (AttachBorn_Sub; chapterfleets.go)
	gridBornSub = 16
	// motor: a box ("?") and an ammo node stand here (AttachBox, AttachSupply; chaptercells.go)
	gridBox    = 2
	gridSupply = 3
	// motor: a Siren fleet spawns here (AttachChampion, ai_expedition_list; chapterchampions.go)
	gridChampion = 12
)

type chapterGrid struct {
	row, column uint32
	walkable    bool
	kind        uint32
	closed      uint8 // motor: the sides a wall closes, wallRight to wallUp
}

// motor: the sides of a cell a fleet can't leave it through [client: ChapterConst.ForbiddenRight to ForbiddenUp]
const (
	wallRight uint8 = 1
	wallLeft  uint8 = 2
	wallDown  uint8 = 4
	wallUp    uint8 = 8
	wallAll         = wallRight | wallLeft | wallDown | wallUp
)

type weightedExpedition struct {
	id, weight uint32
}

type chapterWinCondition struct {
	kind, param uint32
	row, column uint32 // motor: the cell of kind 6, [row, column] (Chapter:CheckChapterWin, chapterleveldata.lua)
}

// ambushRatio is a chapter_template.ambush_ratio_extra row, ratio in 1/10000;
// a row without a cell applies everywhere.
type ambushRatio struct {
	row, column uint32
	anyCell     bool
	ratio       int
}

type chapterTemplate struct {
	id           uint32
	mapID        uint32 // expedition_data_by_map
	oil          uint32 // oil spent to sortie
	time         uint32 // seconds the sortie stays open
	ammoTotal    uint32
	progressBoss uint32 // progress gained per boss kill
	grids        []chapterGrid
	enemies      []weightedExpedition // expedition_id_weight_list
	// enemies / elites per wave (enemy_refresh, elite_refresh), the first
	// wave at start, see chapterSession.spawnWave
	enemyRefresh  []int
	eliteRefresh  []int
	elites        []uint32 // elite_expedition_list
	bosses        []uint32 // boss_expedition_id
	bossRefresh   uint32   // kills before the boss appears
	isAmbush      bool
	ambushes      []uint32 // ambush_expedition_list
	ambushRatios  []ambushRatio
	avoidRatio    uint32 // how hard ambushes are to evade
	winConditions []chapterWinCondition
	awards        []uint32 // award virtual items, see dropPools

	// how the fleets are picked (chapter_template.type): chapterSelectFleet
	// or chapterCustomFleet
	fleetType uint32
	// the elite fleet set the chapter shares with the others of its
	// formation (ChapterProxy.mapEliteFleetCache, SC_13001 fleet_list)
	formation uint32
	// per surface fleet, the main then the vanguard slot limits
	limitation                         [][2][]shipLimit
	groupNum, submarineNum, supportNum uint32 // group_num, submarine_num, support_group_num
	// misc_arg submarine_support: the support fleet is submarines, not carriers
	submarineSupport bool

	// motor: a submarine fleet's ammo on top of its ships' (getFleetAmmo; chapterfleets.go)
	ammoSubmarine uint32
	// motor: the operation buffs that let an item in (special_operation_list; chapteroperation.go)
	specialOperations []uint32
	// motor: the map's boxes (chaptercells.go)
	boxes chapterBoxRules
	// motor: the support submarines' buff by the opening battle's score (misc_arg submarine_support_buff; chaptersub.go)
	subStrikeBuffs map[uint32]uint32
	// motor: the encounters (chapterrecon.go)
	investigationRatio, avoidRequire uint32
	isAirAttack                      bool
	airStrikes                       [][2]uint32 // ambush_event_ratio
	airDominance                     uint32      // air_dominance
	// motor: the Siren fleets per wave and what they are (ai_refresh, ai_expedition_list; chapterchampions.go)
	aiRefresh []int
	champions []uint32
	isAI      bool // the fleets with a pace move on the map (is_ai; chapterchampionmove.go)
	// motor: the enemies that come by groups of cells (chaptergroups.go)
	groupWaves [][]spawnGroup
	// motor: the stage's events (chapterevents.go)
	events []*stageEvent
	// motor: what its gathering site gives (chaptergathering.go)
	materials []uint32
	// motor: the bosses of a stage with several (chapterbosses.go)
	stageBosses []stageBoss
	// motor: the night and the sea fog (weather_grids; chapterweather.go)
	weather []weatherRule
	// motor: the ships it is played with, when it lends them (npc_data; npcsquads.go)
	squad []db.Ship
	// motor: the fog of war and its land bases (misc_arg fog, land_based; chapterfog.go)
	fog          bool
	landBases    [][3]uint32
	baseStatuses []uint32 // by how many bases are down
}

var chapterTemplates map[uint32]*chapterTemplate

// chapter_template row
type chapterConfig struct {
	Map          uint32 `json:"map"`
	Oil          uint32 `json:"oil"`
	Time         uint32 `json:"time"`
	AmmoTotal    uint32 `json:"ammo_total"`
	ProgressBoss uint32 `json:"progress_boss"`
	// [row, column, walkable, kind], walkable a boolean or 0/1
	// motor: a number is a cell to walk on and the sides its walls close (ChapterCell:SetWalkable)
	Grids                  [][4]any   `json:"grids"`
	ExpeditionIDWeightList [][]uint32 `json:"expedition_id_weight_list"`
	EnemyRefresh           []int      `json:"enemy_refresh"`
	EliteRefresh           []int      `json:"elite_refresh"`
	EliteExpeditionList    []uint32   `json:"elite_expedition_list"`
	BossExpeditionID       []uint32   `json:"boss_expedition_id"`
	BossRefresh            uint32     `json:"boss_refresh"`
	IsAmbush               uint32     `json:"is_ambush"`
	AmbushExpeditionList   []uint32   `json:"ambush_expedition_list"`
	AmbushRatioExtra       [][]int    `json:"ambush_ratio_extra"`
	AvoidRatio             uint32     `json:"avoid_ratio"`
	// [kind, param], param a cell for the kinds that name one
	WinCondition [][2]any    `json:"win_condition"`
	Awards       [][2]uint32 `json:"awards"` // [type, virtual item]
	Type         uint32      `json:"type"`
	Formation    uint32      `json:"formation"`
	// per fleet [main slots, vanguard slots], a slot a ship type, a
	// ShipType.BundleList name or 0 (any)
	Limitation      [][2][]any `json:"limitation"`
	GroupNum        uint32     `json:"group_num"`
	SubmarineNum    uint32     `json:"submarine_num"`
	SupportGroupNum uint32     `json:"support_group_num"`
	MiscArg         [][]any    `json:"misc_arg"` // [key, value]

	// motor: (chapterfleets.go, chapteroperation.go)
	AmmoSubmarine        uint32          `json:"ammo_submarine"`
	SpecialOperationList json.RawMessage `json:"special_operation_list"` // "" or a list
	// motor: the map's boxes (chaptercells.go)
	BoxRefresh    []int           `json:"box_refresh"`
	RandomBoxList []uint32        `json:"random_box_list"`
	BoxList       json.RawMessage `json:"box_list"` // [[row, column, [box ids]], ...]
	// motor: the encounters (getAmbushRate, GetWillActiveAmbush, the airstrike box; chapterrecon.go)
	InvestigationRatio uint32      `json:"investigation_ratio"`
	AvoidRequire       uint32      `json:"avoid_require"`
	IsAirAttack        uint32      `json:"is_air_attack"`
	AmbushEventRatio   [][2]uint32 `json:"ambush_event_ratio"` // [[box, weight in 1/10000]]
	AirDominance       uint32      `json:"air_dominance"`      // motor: the enemy's air power (chapterrecon.go)
	// motor: the Siren fleets (chapterchampions.go)
	AIRefresh        json.RawMessage `json:"ai_refresh"`
	AIExpeditionList json.RawMessage `json:"ai_expedition_list"`
	IsAI             uint32          `json:"is_ai"`         // motor: the fleets with a pace move (chapterchampionmove.go)
	LandBased        json.RawMessage `json:"land_based"`    // motor: [[row, column, base]] or "" (chapterfog.go)
	WeatherGrids     json.RawMessage `json:"weather_grids"` // motor: [[wave, flag, cells]] or "" (chapterweather.go)
	NpcData          json.RawMessage `json:"npc_data"`      // motor: npc_squad_template rows (npcsquads.go)
}

// expedition_data_template.type
const (
	expeditionTypeMulBoss = 94
	expeditionTypeBoss    = 99
)

// expeditionTemplate is an expedition_data_template row.
type expeditionTemplate struct {
	Exp   uint32 `json:"exp"`   // base ship exp
	Level uint32 `json:"level"` // the enemy's level
	Type  uint32 `json:"type"`
	// motor: the battle's rules, 4 for Operation Siren's own (worldcommanderexp.go)
	Difficulty uint32 `json:"difficulty"`
	// motor: what the fleet shows it can drop, [[type, id(, count)]] or "" (chapterships.go)
	AwardDisplay json.RawMessage `json:"award_display"`
	DungeonID    uint32          `json:"dungeon_id"` // motor: the stage fought, 0 on the decoys (chapterevents.go)
	// motor: how an AI fleet chases on the map (chapterchampionmove.go)
	AI    uint32 `json:"ai"`
	AIMov uint32 `json:"ai_mov"`
}

var expeditionTemplates map[uint32]expeditionTemplate

func (expedition expeditionTemplate) isBoss() bool {
	return expedition.Type == expeditionTypeBoss || expedition.Type == expeditionTypeMulBoss
}

type dropRef struct {
	kind, id uint32
}

// dropPools are the "chance to receive" award items of
// item_virtual_data_statistics, display_icon listing what they can turn into.
var dropPools map[uint32][]dropRef

// motor: dropSets are the ones whose display_icon gives amounts: it is all they
// hold, not what they may turn into ("Open to receive the following items:
// Cognitive Array x25, Cognitive Chip x250", 51001).
var dropSets map[uint32][][]uint32

// motor: displayIcons are the entries of a display_icon, without what isn't one
// (the Spring Auspices gear skin box ends its list with a lone 1).
func displayIcons(raw json.RawMessage) [][]uint32 {
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil {
		return nil // "" when there is none
	}
	var icons [][]uint32
	for _, entry := range entries {
		var icon []uint32
		if json.Unmarshal(entry, &icon) == nil && len(icon) >= 2 {
			icons = append(icons, icon)
		}
	}
	return icons
}

// item_virtual_data_statistics row: display_icon is a list of
// [type, id, count], or "" when there is none
type virtualItemConfig struct {
	DisplayIcon json.RawMessage `json:"display_icon"`
	LinkID      uint32          `json:"link_id"`
}

// Specialized Core: virtual item 59011 (virtual_type 20) is stored as the
// item that is its link_id, capped by gameset urpt_chapter_max.
const vitemSpecializedCore = 59011

var itemSpecializedCore uint32

// gameset values
var (
	flagshipExpPercent  uint32 // flagship_exp_percent
	mvpExpPercent       uint32 // mvp_exp_percent
	battleConsumeEnergy uint32 // battle_consume_energy
	expOverflowMax      uint32 // exp_overflow_max
	levelGetProficency  uint32 // level_get_proficency
)

// gamesetValues are the gameset settings loadChapterData reads.
var gamesetValues = map[string]*uint32{
	"flagship_exp_percent":  &flagshipExpPercent,
	"mvp_exp_percent":       &mvpExpPercent,
	"battle_consume_energy": &battleConsumeEnergy,
	"exp_overflow_max":      &expOverflowMax,
	"level_get_proficency":  &levelGetProficency,
}

// energyHappy is the energy_template row of the highest morale, which
// gives an exp bonus.
const energyHappy = 4

// energy_template row
type energyConfig struct {
	LowerBound uint32 `json:"lower_bound"`
	UpperBound uint32 `json:"upper_bound"`
}

// energyStates are the morale brackets (energy_template) by id.
var energyStates map[uint32]energyConfig

// shipLevelExp is ship_level exp by level: shipLevelExp[n-1] takes a ship
// from level n to n+1.
var shipLevelExp []uint32

// shipFightOilRatio is ship_level fight_oil_ratio by level, as shipLevelExp.
var shipFightOilRatio []uint32

// ship_level row
type shipLevelConfig struct {
	Level         uint32 `json:"level"`
	Exp           uint32 `json:"exp"`
	ExpUR         uint32 `json:"exp_ur"`
	FightOilRatio uint32 `json:"fight_oil_ratio"` // oil_at_end x this / 10000
}

// loadChapterData builds every chapter of chapter_template, the expeditions
// fought in them, the award pools and the ship level curve.
func loadChapterData() error {
	var chapters map[uint32]chapterConfig
	var items map[uint32]virtualItemConfig
	var levels map[uint32]shipLevelConfig
	var gameset map[string]uint32
	err := gamedata.LoadAll(
		gamedata.Load("chapter_template", &chapters),
		gamedata.Load("expedition_data_template", &expeditionTemplates),
		gamedata.Load("item_virtual_data_statistics", &items),
		gamedata.Load("ship_level", &levels),
		gamedata.Load("energy_template", &energyStates),
		func() (err error) {
			gameset, err = gamedata.Gameset()
			return err
		},
	)
	if err != nil {
		return err
	}
	for key, value := range gamesetValues {
		setting, ok := gameset[key]
		if !ok {
			return gamedata.Missing("gameset", "%s", key)
		}
		*value = setting
	}
	if _, ok := energyStates[energyHappy]; !ok {
		return gamedata.Missing("energy_template", "row %d", energyHappy)
	}
	if itemSpecializedCore = items[vitemSpecializedCore].LinkID; itemSpecializedCore == 0 {
		return gamedata.Missing("item_virtual_data_statistics", "link_id for %d", vitemSpecializedCore)
	}
	chapterTemplates = make(map[uint32]*chapterTemplate, len(chapters))
	for id, row := range chapters {
		// motor: newChapterTemplate, shared with Clearing Mode's rows (chapterloop.go)
		template, err := newChapterTemplate(id, row)
		if err != nil {
			return err
		}
		template.events = stageEvents(id, false) // motor: (chapterevents.go)
		chapterTemplates[id] = template
	}
	// motor: Clearing Mode's chapters (chapterloop.go)
	if err := loadChapterLoopTemplates(); err != nil {
		return err
	}

	dropPools = map[uint32][]dropRef{}
	dropSets = map[uint32][][]uint32{} // motor: the lists with amounts
	for id, row := range items {
		icons := displayIcons(row.DisplayIcon) // motor: what isn't an entry is left out
		// motor: a list with amounts is all given
		if slices.ContainsFunc(icons, func(icon []uint32) bool { return len(icon) > 2 && icon[2] > 1 }) {
			dropSets[id] = icons
			continue
		}
		for _, icon := range icons {
			dropPools[id] = append(dropPools[id], dropRef{icon[0], icon[1]}) // motor: displayIcons checked its length
		}
	}

	maxLevel := uint32(0)
	for _, row := range levels {
		maxLevel = max(maxLevel, row.Level)
	}
	shipLevelExp = make([]uint32, maxLevel)
	shipLevelExpUR = make([]uint32, maxLevel)
	shipFightOilRatio = make([]uint32, maxLevel)
	for _, row := range levels {
		if row.Level > 0 {
			shipLevelExp[row.Level-1] = row.Exp
			shipLevelExpUR[row.Level-1] = row.ExpUR
			shipFightOilRatio[row.Level-1] = row.FightOilRatio
		}
	}
	return nil
}

// newChapterTemplate builds chapter id's template from its chapter_template
// row, or from a Clearing Mode row (chapterLoopTemplates).
// motor: split from loadChapterData for Clearing Mode's rows (chapterloop.go)
func newChapterTemplate(id uint32, row chapterConfig) (*chapterTemplate, error) {
	template := &chapterTemplate{
		id:           id,
		mapID:        row.Map,
		oil:          row.Oil,
		time:         row.Time,
		ammoTotal:    row.AmmoTotal,
		progressBoss: row.ProgressBoss,
		bosses:       row.BossExpeditionID,
		bossRefresh:  row.BossRefresh,
		isAmbush:     row.IsAmbush != 0,
		ambushes:     row.AmbushExpeditionList,
		avoidRatio:   row.AvoidRatio,
	}
	for _, grid := range row.Grids {
		cellRow, _ := grid[0].(float64)
		cellColumn, _ := grid[1].(float64)
		kind, _ := grid[3].(float64)
		walkable, ok := grid[2].(bool)
		closed := uint8(0) // motor: the walls [client: model/vo/chaptercell/chaptercell.lua SetWalkable]
		if !ok {
			number, _ := grid[2].(float64)
			walkable = number != 0
			closed = uint8(number) & wallAll // motor: idem
		}
		template.grids = append(template.grids, chapterGrid{uint32(cellRow), uint32(cellColumn), walkable, uint32(kind), closed}) // motor: with its walls
	}
	for _, entry := range row.ExpeditionIDWeightList {
		if len(entry) >= 2 {
			template.enemies = append(template.enemies, weightedExpedition{entry[0], entry[1]})
		}
	}
	template.enemyRefresh, template.eliteRefresh, template.elites = row.EnemyRefresh, row.EliteRefresh, row.EliteExpeditionList
	for _, extra := range row.AmbushRatioExtra {
		switch len(extra) {
		case 1:
			template.ambushRatios = append(template.ambushRatios, ambushRatio{anyCell: true, ratio: extra[0]})
		case 3:
			template.ambushRatios = append(template.ambushRatios, ambushRatio{row: uint32(extra[0]), column: uint32(extra[1]), ratio: extra[2]})
		}
	}
	for _, condition := range row.WinCondition {
		kind, _ := condition[0].(float64)
		param, _ := condition[1].(float64)
		win := chapterWinCondition{kind: uint32(kind), param: uint32(param)}
		if cell, ok := condition[1].([]any); ok && len(cell) == 2 { // motor: kind 6 names a cell, [[6, [7, 6]]] (TS2/HTS2 1410008/1410028)
			row, _ := cell[0].(float64)
			column, _ := cell[1].(float64)
			win.row, win.column = uint32(row), uint32(column)
		}
		template.winConditions = append(template.winConditions, win)
	}
	for _, award := range row.Awards {
		if award[0] == dropTypeRyza { // motor: the materials of the map's gathering site (chaptergathering.go)
			template.materials = append(template.materials, award[1])
			continue
		}
		template.awards = append(template.awards, award[1])
	}
	template.fleetType, template.formation = row.Type, row.Formation
	template.groupNum, template.submarineNum, template.supportNum = row.GroupNum, row.SubmarineNum, row.SupportGroupNum
	template.ammoSubmarine = row.AmmoSubmarine                          // motor: (chapterfleets.go)
	template.specialOperations = gamedata.IDs(row.SpecialOperationList) // motor: (chapteroperation.go)
	template.boxes = newChapterBoxRules(row)                            // motor: (chaptercells.go)
	for _, fleet := range row.Limitation {
		var limits [2][]shipLimit
		for half, slots := range fleet {
			for _, slot := range slots {
				limit, err := parseShipLimit(slot)
				if err != nil {
					return nil, fmt.Errorf("chapter_template %d limitation: %w", id, err)
				}
				limits[half] = append(limits[half], limit)
			}
		}
		template.limitation = append(template.limitation, limits)
	}
	for _, arg := range row.MiscArg {
		if len(arg) == 2 && arg[0] == "submarine_support" {
			template.submarineSupport = arg[1] != nil // a ship template id
		}
	}
	template.subStrikeBuffs = subStrikeBuffs(row.MiscArg) // motor: (chaptersub.go)
	// motor: the encounters (chapterrecon.go)
	template.investigationRatio, template.avoidRequire = row.InvestigationRatio, row.AvoidRequire
	template.isAirAttack, template.airStrikes = row.IsAirAttack == 1, row.AmbushEventRatio
	template.airDominance = row.AirDominance                    // motor: (chapterrecon.go)
	template.aiRefresh, template.champions = championRules(row) // motor: the Siren fleets (chapterchampions.go)
	template.isAI = row.IsAI == 1                               // motor: (chapterchampionmove.go)
	template.readSpawns()                                       // motor: the enemies that come by groups of cells (chaptergroups.go)
	template.readFog(row)                                       // motor: the fog of war (chapterfog.go)
	template.weather = newWeatherRules(row.WeatherGrids)        // motor: the night and the sea fog (chapterweather.go)
	template.squad = stageSquad(row.NpcData)                    // motor: the ships it lends (npcsquads.go)
	return template, nil
}
