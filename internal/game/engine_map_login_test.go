package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// What the client changes by itself in the middle of a sortie, kept by the
// server too, so that a login leaves it as it was.

// TestEngine_Map_BossDebuffKept: the fleet that beats a boss before the last has
// guild_buff (96, Data Analyzed) in its strategy_ids from then on; the next one's
// goes off as another fleet beats the following one. Not with an escort.
func TestEngine_Map_BossDebuffKept(t *testing.T) {
	official(t)
	const stage, analyzed = 1504, 96
	bosses := multiStageBosses()[stage]
	if len(bosses) != 3 || !slices.Equal(bossDebuffs()[stage], []uint32{analyzed}) {
		t.Fatalf("%d bosses, the debuffs %v", len(bosses), bossDebuffs()[stage])
	}
	fight := fightOn(t, stage, 2, time.Now())
	has := func(why string, first, second bool) {
		t.Helper()
		fleets := fight.session(t).info.MainGroupList
		for i, want := range []bool{first, second} {
			if got := slices.Contains(fleets[i].GetStrategyIds(), analyzed); got != want {
				t.Errorf("%s: fleet %d with the debuff %v, %v was expected", why, i+1, got, want)
			}
		}
	}
	fight.beats(t, 0, attachEnemy, chapterTemplates[stage].enemies[0].id)
	has("an escort beaten", false, false)
	fight.beats(t, 0, attachEnemy, bosses[0].expedition)
	has("the first boss, by the first fleet", true, false)
	fight.beats(t, 1, attachEnemy, bosses[1].expedition)
	has("the second boss, by the second fleet", false, true)
}

// TestEngine_Map_MarkedAmbushSteps: a fleet that falls into the ambush of a
// marked cell starts counting its steps again, as after any other
// (ChapterConst.NeedClearStep); an alarm doesn't.
func TestEngine_Map_MarkedAmbushSteps(t *testing.T) {
	official(t)
	for flag, want := range map[uint32]uint32{flagNightmare: 0, flagAlarm: 5 + 2} {
		session := &chapterSession{
			template: &chapterTemplate{ambushes: []uint32{1}, ambushRatios: []ambushRatio{{row: 1, column: 3, ratio: 10000}}},
			info: &protobuf.CURRENTCHAPTERINFO{
				ExtraFlagList: []uint32{statusNight},
				CellFlagList:  []*protobuf.CELLFLAG{{Pos: cellPos(1, 3), FlagList: []uint32{flag}}},
				MainGroupList: []*protobuf.GROUPINCHAPTER_P13{{Id: proto.Uint32(1), Pos: cellPos(1, 1), StepCount: proto.Uint32(5)}},
			},
		}
		for column := uint32(1); column <= 4; column++ {
			session.template.grids = append(session.template.grids, chapterGrid{row: 1, column: column, walkable: true})
			cell := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(1, column)}
			setCell(cell, attachNone, 0, cellFlagActive)
			session.info.CellList = append(session.info.CellList, cell)
		}
		reply := session.move(1, 1, 4, encounterOdds{})
		if len(reply.GetMovePath()) != 2 || len(reply.GetMapUpdate()) != 1 {
			t.Fatalf("flag %d: the path %v, the cells %v", flag, reply.GetMovePath(), reply.GetMapUpdate())
		}
		if got := session.info.MainGroupList[0].GetStepCount(); got != want {
			t.Errorf("flag %d: %d steps, %d were expected", flag, got, want)
		}
	}
}

// TestEngine_Map_HuntingRangeOfTheFirstAfloat: the submarines' range is the one
// of the first still afloat, whichever sank before (getShipsByTeam puts the sunk
// ones last), and of the first of all with every one of them down.
func TestEngine_Map_HuntingRangeOfTheFirstAfloat(t *testing.T) {
	official(t)
	const albacore, u1206 = 108021, 408121
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	sub := &protobuf.GROUPINCHAPTER_P13{StartPos: cellPos(10, 10)}
	inTx(t, game, c.ID, func(tx *Tx) error {
		for _, template := range []uint32{albacore, u1206} {
			ship, err := tx.AddShip(template)
			if err != nil {
				return err
			}
			sub.ShipList = append(sub.ShipList, &protobuf.SHIPINCHAPTER_P13{Id: ship.Id})
		}
		return nil
	})
	for _, one := range []struct {
		first, second uint32 // their hp
		whose         uint32
	}{{fullHP, fullHP, albacore}, {0, fullHP, u1206}, {fullHP, 0, albacore}, {0, 0, albacore}} {
		sub.ShipList[0].HpRant, sub.ShipList[1].HpRant = proto.Uint32(one.first), proto.Uint32(one.second)
		cells, err := subHuntingCells(t.Context(), game.DB.Queries, c.ID, sub)
		if err != nil {
			t.Fatal(err)
		}
		offset := shipStatistics[one.whose].HuntingRange[0][0]
		if want := [2]int{10 + offset[0], 10 + offset[1]}; len(cells) == 0 || cells[0] != want {
			t.Errorf("with %d and %d hp: the range %v, %d's starts on %v", one.first, one.second, cells, one.whose, want)
		}
	}
}
