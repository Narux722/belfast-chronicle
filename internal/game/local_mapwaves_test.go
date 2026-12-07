//go:build !core

package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestLocal_SPOleadasHastaElJefe: el μSP de Heart-Linking Harmony (1800041,
// r05) pone una oleada de 6 enemigos y su jefe pide 7 victorias (boss_refresh).
// Con las 6 vencidas vuelve el enemigo que falta (map_waves.json, capa) y con
// la séptima victoria aparece el jefe; antes el mapa quedaba vacío y sin jefe
// (auditoría estática de las rotaciones, A1).
func TestLocal_SPOleadasHastaElJefe(t *testing.T) {
	template := chapterTemplates[1800041]
	if template == nil {
		t.Skip("sin el capítulo 1800041")
	}
	if template.bossRefresh != 7 || len(template.enemyRefresh) != 1 || template.enemyRefresh[0] != 6 {
		t.Fatalf("el capítulo cambió: boss_refresh %d, enemy_refresh %v", template.bossRefresh, template.enemyRefresh)
	}
	info := &protobuf.CURRENTCHAPTERINFO{KillCount: proto.Uint32(0)}
	for _, grid := range template.grids {
		cell := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(grid.row, grid.column)}
		setCell(cell, attachNone, 0, 0)
		info.CellList = append(info.CellList, cell)
	}
	session := &chapterSession{template: template, info: info}
	vencer := func(cells []*protobuf.CHAPTERCELLINFO_P13) {
		for _, cell := range cells {
			setCell(cell, attachEnemy, cell.GetItemId(), cellFlagDisabled)
			info.KillCount = proto.Uint32(info.GetKillCount() + 1)
		}
	}
	primera := session.spawnWave()
	if len(primera) != 6 {
		t.Fatalf("la primera oleada puso %d enemigos, se esperaban 6", len(primera))
	}
	vencer(primera)
	if session.spawnBoss() != nil {
		t.Fatal("el jefe apareció con 6 victorias")
	}
	otra := session.spawnWave()
	if len(otra) != 1 || otra[0].GetItemType() != attachEnemy || otra[0].GetItemFlag() != cellFlagActive || otra[0].GetItemId() == 0 {
		t.Fatalf("con las 6 vencidas volvieron %d enemigos, se esperaba 1 activo", len(otra))
	}
	vencer(otra)
	if cells := session.spawnWave(); cells != nil {
		t.Fatalf("con 7 victorias volvieron %d enemigos más", len(cells))
	}
	if session.spawnBoss() == nil {
		t.Fatal("sin jefe con 7 victorias")
	}
}
