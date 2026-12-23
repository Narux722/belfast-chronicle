//go:build !core

package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestLocal_SPWavesUntilBoss: Heart-Linking Harmony's μSP (1800041, r05) puts
// a wave of 6 enemies and its boss asks for 7 wins (boss_refresh). With the 6
// defeated the missing enemy comes back (map_waves.json, layer) and with the
// seventh win the boss appears; before, the map was left empty and without a
// boss.
func TestLocal_SPWavesUntilBoss(t *testing.T) {
	template := chapterTemplates[1800041]
	if template == nil {
		t.Skip("no chapter 1800041")
	}
	if template.bossRefresh != 7 || len(template.enemyRefresh) != 1 || template.enemyRefresh[0] != 6 {
		t.Fatalf("the chapter changed: boss_refresh %d, enemy_refresh %v", template.bossRefresh, template.enemyRefresh)
	}
	info := &protobuf.CURRENTCHAPTERINFO{KillCount: proto.Uint32(0)}
	for _, grid := range template.grids {
		cell := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(grid.row, grid.column)}
		setCell(cell, attachNone, 0, 0)
		info.CellList = append(info.CellList, cell)
	}
	session := &chapterSession{template: template, info: info}
	defeat := func(cells []*protobuf.CHAPTERCELLINFO_P13) {
		for _, cell := range cells {
			setCell(cell, attachEnemy, cell.GetItemId(), cellFlagDisabled)
			info.KillCount = proto.Uint32(info.GetKillCount() + 1)
		}
	}
	first := session.spawnWave()
	if len(first) != 6 {
		t.Fatalf("the first wave placed %d enemies, 6 expected", len(first))
	}
	defeat(first)
	// an ambush won on the way is neither the seventh nor one less to come back
	ambush := &protobuf.CHAPTERCELLINFO_P13{}
	setCell(ambush, attachAmbush, 0, cellFlagActive)
	session.mapFleetBattleWon(ambush)
	info.KillCount = proto.Uint32(info.GetKillCount() + 1)
	if session.spawnBoss() != nil {
		t.Fatal("the boss appeared with 6 wins and an ambush")
	}
	other := session.spawnWave()
	if len(other) != 1 || other[0].GetItemType() != attachEnemy || other[0].GetItemFlag() != cellFlagActive || other[0].GetItemId() == 0 {
		t.Fatalf("with the 6 defeated %d enemies came back, 1 active expected", len(other))
	}
	defeat(other)
	if cells := session.spawnWave(); cells != nil {
		t.Fatalf("with 7 wins %d more enemies came back", len(cells))
	}
	if session.spawnBoss() == nil {
		t.Fatal("no boss with 7 wins")
	}
}
