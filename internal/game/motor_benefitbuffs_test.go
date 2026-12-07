package game

import (
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_Buffs_EdificioPorNivel (auditoría de buffs del 2026-12-06): un
// edificio de evento da el buff de su nivel (Manjuu Café: Combat Insight I,
// II o III), no los tres sumados; sin nivel guardado, el 1.
func TestMotor_Buffs_EdificioPorNivel(t *testing.T) {
	buffs := buildingConfigs()[1].Buff
	if len(buffs) != 3 {
		t.Fatalf("edificio 1: %v", buffs)
	}
	nivel := func(n uint32) map[uint32][]*protobuf.KEYVALUE_P11 {
		return map[uint32][]*protobuf.KEYVALUE_P11{buildingLevelList: {{Key: proto.Uint32(1), Value: proto.Uint32(n)}}}
	}
	for _, caso := range []struct {
		lists map[uint32][]*protobuf.KEYVALUE_P11
		want  uint32
	}{{nil, buffs[0]}, {nivel(2), buffs[1]}, {nivel(3), buffs[2]}, {nivel(9), buffs[2]}} {
		if got := buildingLevelBuff(1, caso.lists); len(got) != 1 || got[0] != caso.want {
			t.Errorf("%v: %v, se esperaba [%d]", caso.lists, got, caso.want)
		}
	}
}

