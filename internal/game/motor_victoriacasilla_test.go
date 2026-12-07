package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_VictoriaPorCasilla: TS2 y HTS2 de Dreams of the Beginning
// (1410008, 1410028, h02) se ganan llegando a una casilla ([[6, [7, 6]]]): el
// cliente (Chapter:CheckChapterWin tipo 6, chapterleveldata.lua) da la victoria
// con una flota normal válida parada ahí y manda la retirada. El servidor solo
// conocía las condiciones 1 y 2 y leía la casilla como 0: el mapa nunca quedaba
// ganado (auditoría estática de las rotaciones, A2).
func TestMotor_VictoriaPorCasilla(t *testing.T) {
	template := chapterTemplates[1410008]
	if template == nil {
		t.Skip("sin el capítulo 1410008 (corridas borradas apagadas)")
	}
	if len(template.winConditions) != 1 || template.winConditions[0].kind != 6 || template.winConditions[0].row != 7 || template.winConditions[0].column != 6 {
		t.Fatalf("condición de victoria leída: %+v", template.winConditions)
	}
	flota := func(row, column, hp uint32) *protobuf.CURRENTCHAPTERINFO {
		return &protobuf.CURRENTCHAPTERINFO{MainGroupList: []*protobuf.GROUPINCHAPTER_P13{{
			Pos:      cellPos(row, column),
			ShipList: []*protobuf.SHIPINCHAPTER_P13{{Id: proto.Uint32(1), HpRant: proto.Uint32(hp)}},
		}}}
	}
	for _, caso := range []struct {
		nombre          string
		row, column, hp uint32
		gana            bool
	}{
		{"en la casilla", 7, 6, 10000, true},
		{"en otra casilla", 6, 6, 10000, false},
		{"hundida en la casilla", 7, 6, 0, false},
	} {
		session := &chapterSession{template: template, info: flota(caso.row, caso.column, caso.hp)}
		if got := session.won(); got != caso.gana {
			t.Errorf("%s: won() = %v, se esperaba %v", caso.nombre, got, caso.gana)
		}
	}
}
