package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestEngine_VictoryByCell: TS2 and HTS2 of Dreams of the Beginning (1410008,
// 1410028, h02) are won by reaching a cell ([[6, [7, 6]]]): the client
// (Chapter:CheckChapterWin type 6, chapterleveldata.lua) gives the victory
// with a valid normal fleet standing there and sends the retreat. The server
// only knew conditions 1 and 2 and read the cell as 0: the map was never
// won.
func TestEngine_VictoryByCell(t *testing.T) {
	template := chapterTemplates[1410008]
	if template == nil {
		t.Skip("no chapter 1410008 (deleted runs off)")
	}
	if len(template.winConditions) != 1 || template.winConditions[0].kind != 6 || template.winConditions[0].row != 7 || template.winConditions[0].column != 6 {
		t.Fatalf("victory condition read: %+v", template.winConditions)
	}
	fleet := func(row, column, hp uint32) *protobuf.CURRENTCHAPTERINFO {
		return &protobuf.CURRENTCHAPTERINFO{MainGroupList: []*protobuf.GROUPINCHAPTER_P13{{
			Pos:      cellPos(row, column),
			ShipList: []*protobuf.SHIPINCHAPTER_P13{{Id: proto.Uint32(1), HpRant: proto.Uint32(hp)}},
		}}}
	}
	for _, tc := range []struct {
		name            string
		row, column, hp uint32
		wins            bool
	}{
		{"on the cell", 7, 6, 10000, true},
		{"on another cell", 6, 6, 10000, false},
		{"sunk on the cell", 7, 6, 0, false},
	} {
		session := &chapterSession{template: template, info: fleet(tc.row, tc.column, tc.hp)}
		if got := session.won(); got != tc.wins {
			t.Errorf("%s: won() = %v, expected %v", tc.name, got, tc.wins)
		}
	}
}
