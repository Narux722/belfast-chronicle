package game

// The boss rush's Operational Handover: a series with a row
// of activity_series_enemy_auto (ChapterAutoProxy.TYPE.RUSH, 4) can be run
// in the background like a campaign stage once won.
//
//   - Its record is the seconds a won series took: the settlement (CS_11202
//     cmd 2) answers it in number[1] and the client keeps it
//     (BossRushSettlementCommand: ChapterAutoProxy:UpdateRecord(RUSH, the
//     series, number[1]); BossRushFleetSelectView offers the button with a
//     record, and in the multiple-fleet mode once passed with it). The
//     server measures from the series' start (cmd 1) to the settlement.
//   - CS_13012 type 4: the series' activity running (link_id) and the series
//     passed; the time, the permits and the oil (oil_limit) as a stage's,
//     the time by time_rate and time_correction (ChapterAutoProxy:
//     GetFixTime, RUSH).
//   - CS_13014: base_class_exp a sortie, and a permit sortie a series won:
//     its battles' drops and its pass awards (as bossRushSettle gives them),
//     counted as a sortie of the series and as its battles won.
//
// Not known (no source): which battles' drops a permit sortie gives (here
// each battle's display, as a won battle of the series does).

import (
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// ChapterAutoProxy.TYPE.RUSH
const chapterAutoRush = 4

// rushAutoConfigs are activity_series_enemy_auto by series, nil without the
// table.
var rushAutoConfigs = sync.OnceValue(func() map[uint32]chapterAutoConfig {
	var rows map[uint32]chapterAutoConfig
	on, err := gamedata.Feature(gamedata.Load("activity_series_enemy_auto", &rows))
	if err != nil || !on {
		if err != nil {
			logger.WithFields("ChapterAuto").Warn("activity_series_enemy_auto: " + err.Error() + " (no boss rush handover)")
		}
		return nil
	}
	return rows
})

// autoConfigFor is the handover row of a stage (campaign) or a series (boss
// rush).
func autoConfigFor(kind, id uint32) (chapterAutoConfig, bool) {
	switch kind {
	case chapterAutoCampaign:
		config, ok := chapterAutoConfigs[id]
		return config, ok
	case chapterAutoRush:
		config, ok := rushAutoConfigs()[id]
		return config, ok
	}
	return chapterAutoConfig{}, false
}

// rushAutoFixTime is GetFixTime for a series: its record by time_rate plus
// time_correction.
func rushAutoFixTime(config chapterAutoConfig, record uint32) uint32 {
	return uint32(max(int64(float64(record)*config.TimeRate)+config.TimeCorrection, 1))
}

// rushAutoAllowed is whether series id's handover may start: its activity
// running and the series passed (in either mode).
func (tx *Tx) rushAutoAllowed(id uint32, now time.Time) error {
	config, ok := rushAutoConfigs()[id]
	if !ok {
		return errRefused
	}
	if _, open := openActivity(config.LinkID, now); !open {
		// a coalition of the archives runs at the commander's own time
		own, err := commanderActivities(tx.ctx, tx.Queries, tx.commanderID, now)
		if err != nil {
			return err
		}
		if _, running := own[config.LinkID]; !running {
			return errRefused
		}
	}
	passed, err := bossRushPassed(tx.ctx, tx.Queries, tx.commanderID, config.LinkID)
	if err != nil {
		return err
	}
	if !passed[id] {
		return errRefused
	}
	return nil
}

// rushAutoSortie is what a finished permit sortie of series id gives: its
// battles' drops and its pass awards, counted as the series cleared.
func (tx *Tx) rushAutoSortie(id uint32, now time.Time) ([]*protobuf.DROPINFO, error) {
	tables := bossRushTablesOrLog()
	config, ok := rushAutoConfigs()[id]
	if tables == nil || !ok {
		return nil, nil
	}
	series, ok := tables.series[id]
	if !ok {
		return nil, nil
	}
	var drops []*protobuf.DROPINFO
	for _, expedition := range series.ExpeditionID {
		template := expeditionTemplates[expedition]
		drops = append(drops, bossRushDrops(tables.drops[expedition], template)...)
		tx.event(TaskEvent{SubType: TaskSubWin, Target: expedition, Count: 1}, TaskEvent{SubType: TaskSubWinS, Count: 1})
		if template.isBoss() {
			tx.event(TaskEvent{SubType: TaskSubDefeatBoss, Target: expedition, Count: 1})
		}
	}
	drops = bossRushAwards(series.PassAwards, drops)
	return drops, tx.addBossRushSortie(config.LinkID, id, now)
}

// bossRushRecords are the records of the series just settled, by commander,
// for the settlement's number[1] (under bossRushMu).
var bossRushRecords = map[uint32]uint32{}

// recordBossRushAuto keeps the seconds a won series took as its handover
// record, for a series with a handover row.
func (tx *Tx) recordBossRushAuto(series uint32, started, now time.Time) error {
	if _, ok := rushAutoConfigs()[series]; !ok || started.IsZero() {
		return nil
	}
	seconds := uint32(max(now.Unix()-started.Unix(), 1))
	bossRushRecords[tx.commanderID] = seconds
	return tx.SaveChapterAutoRecord(tx.ctx, db.SaveChapterAutoRecordParams{
		CommanderID: tx.commanderID, Type: chapterAutoRush, ChapterID: series, Seconds: seconds,
	})
}

// takeBossRushRecord is the settlement's number: the record set, if any.
func takeBossRushRecord(commanderID uint32) []uint32 {
	seconds, ok := bossRushRecords[commanderID]
	delete(bossRushRecords, commanderID)
	if !ok {
		return nil
	}
	return []uint32{seconds}
}

// boolUint is 1 for true, 0 for false.
func boolUint(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}
