package game

// Oráculos y pruebas de las operaciones del submarino en el mapa.

import (
	"slices"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOraculo_Mapa_ApoyoDeApertura: OPSubStrike con la nota (D 0 … S 4)
// agrega a buff_list el buff de misc_arg submarine_support_buff de esa nota
// (S: 9729, aimBiasDecaySpeed ∓0,2, como la wiki EN), sin repetir; con la
// batalla peleada (hay flota de apoyo), writeBack le saca una munición a la
// flota activa; sin flota de apoyo el cliente manda C y nada más cambia.
func TestOraculo_Mapa_ApoyoDeApertura(t *testing.T) {
	capitulos := tablaCliente(t, "chapter_template")
	var tabla []any
	for _, arg := range listaLua(capitulos["1601"].(map[string]any)["misc_arg"]) {
		par := listaLua(arg)
		if len(par) == 2 && par[0] == "submarine_support_buff" {
			tabla = listaLua(par[1])
		}
	}
	buffs := map[uint32]uint32{}
	for _, e := range tabla {
		par := listaLua(e)
		buffs[uint32(par[0].(float64))] = uint32(par[1].(float64))
	}
	if len(buffs) != 4 {
		t.Fatalf("1601 submarine_support_buff: %v", tabla)
	}
	conApoyo := sortieFleets{
		main:    []sortieFleet{{team: &protobuf.TEAM_INFO{Id: proto.Uint32(1), ShipList: []uint32{1}}}},
		support: []sortieFleet{{team: &protobuf.TEAM_INFO{ShipList: []uint32{2}}}},
	}
	session := &chapterSession{template: chapterTemplates[1601]}
	session.info = newChapter(session.template, conApoyo, 0)
	municion := session.info.MainGroupList[0].GetBullet()
	r := session.subStrike(4)
	if !slices.Equal(r.GetBuffList(), []uint32{buffs[4]}) || buffs[4] != 9729 {
		t.Errorf("S: buff_list %v, submarine_support_buff[4] %d", r.GetBuffList(), buffs[4])
	}
	if got := session.info.MainGroupList[0].GetBullet(); got != municion-1 {
		t.Errorf("tras la batalla de apertura la flota tiene %d de munición (antes %d; writeBack saca 1)", got, municion)
	}
	r = session.subStrike(4)
	if len(r.GetBuffList()) != 1 {
		t.Errorf("el mismo buff dos veces: %v", r.GetBuffList())
	}
	r = session.subStrike(1)
	if !slices.Equal(r.GetBuffList(), []uint32{buffs[4], buffs[1]}) {
		t.Errorf("C después de S: %v", r.GetBuffList())
	}
	for nota, buff := range buffs {
		if nota < 1 || nota > 4 {
			t.Errorf("submarine_support_buff con la nota %d (buff %d)", nota, buff)
		}
	}

	sinApoyo := sortieFleets{main: conApoyo.main}
	session = &chapterSession{template: chapterTemplates[1601]}
	session.info = newChapter(session.template, sinApoyo, 0)
	municion = session.info.MainGroupList[0].GetBullet()
	if r := session.subStrike(1); !slices.Equal(r.GetBuffList(), []uint32{buffs[1]}) || session.info.MainGroupList[0].GetBullet() != municion {
		t.Errorf("sin flota de apoyo (C): buff_list %v, munición %d (antes %d)", r.GetBuffList(), session.info.MainGroupList[0].GetBullet(), municion)
	}
}
