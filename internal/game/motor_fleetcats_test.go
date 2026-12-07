package game

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// catWithEffect is a cat whose skill brings effect.
func catWithEffect(t *testing.T, effect uint32) db.Meowfficer {
	t.Helper()
	for skill, effects := range catSkillTactics() {
		for _, e := range effects {
			if e != effect {
				continue
			}
			for id, template := range meowfficerTemplates {
				if template.SkillID == skill || template.SkillID/10 == skill/10 {
					return db.Meowfficer{ID: 1, TemplateID: id, Level: 30, SkillID: skill}
				}
			}
		}
	}
	t.Skipf("sin gato con el efecto %d", effect)
	return db.Meowfficer{}
}

// fleetOf is a fleet of these ship types (all afloat), with skill effects.
func fleetOf(types []uint32, cat db.Meowfficer, pos uint32, effects ...uint32) fleetCats {
	group := &protobuf.GROUPINCHAPTER_P13{Id: proto.Uint32(1), Pos: cellPos(1, 1)}
	fleet := fleetCats{group: group, ships: map[uint32]db.Ship{}}
	for i, kind := range types {
		var template uint32
		for id, tpl := range shipTemplates {
			if tpl.Type == kind && shipTeams[kind] != "" {
				template = id
				break
			}
		}
		id := uint32(i + 1)
		fleet.ships[id] = db.Ship{ID: id, TemplateID: template, Level: 100}
		group.ShipList = append(group.ShipList, &protobuf.SHIPINCHAPTER_P13{Id: proto.Uint32(id), HpRant: proto.Uint32(10000)})
	}
	for _, e := range effects {
		fleet.skills = append(fleet.skills, fleetCatSkill{id: e, effect: catSkillEffects()[e], cat: cat, pos: pos})
	}
	return fleet
}

// TestMotor_Gatos_Condiciones (2026-12-06): las condiciones de las
// habilidades de mapa como el cliente (triggerCheck): 31 Knots of Justice
// (+1 de movimiento con 3 DD) solo con 3 a 6 DD; su ataque preventivo, con
// el gato en el puesto 1; una habilidad de submarino no cuenta en otra flota.
func TestMotor_Gatos_Condiciones(t *testing.T) {
	cat := catWithEffect(t, 100111)
	var session *chapterSession
	tres := fleetOf([]uint32{1, 1, 1, 2, 4, 6}, cat, 1, 100111, 100112)
	dos := fleetOf([]uint32{1, 1, 2, 2, 4, 6}, cat, 2, 100111, 100112)
	if !session.catTriggered(tres, tres.skills[0]) || session.catTriggered(dos, dos.skills[0]) {
		t.Error("move_speed: con 3 DD sí, con 2 no")
	}
	if !session.catTriggered(tres, tres.skills[1]) || session.catTriggered(dos, dos.skills[1]) {
		t.Error("attack: en el puesto 1 sí, en el 2 no")
	}
	sub := fleetOf([]uint32{8, 8}, cat, 1, 400112)
	if session.catTriggered(sub, sub.skills[0]) {
		t.Error("hunt_lv contó en una flota que no es la de submarinos")
	}
	sub.subTeam = true
	if !session.catTriggered(sub, sub.skills[0]) || session.catSum(sub, catSkillHuntLv) != 1 {
		t.Error("hunt_lv no contó en la flota de submarinos")
	}
}

// TestMotor_Gatos_ValoresDeducidos: [estadística, base, paso, tope] da
// min(base + estadística/paso/100, tope/100); Recon Boost (Logistics) baja la
// emboscada × (1 − valor); torpedo_power_up sube el ataque del submarino y su
// tope a 25 %.
func TestMotor_Gatos_ValoresDeducidos(t *testing.T) {
	cat := catWithEffect(t, 120121)
	fleet := fleetOf([]uint32{1, 2, 4}, cat, 1, 120121)
	logistica := meowfficerAbilities(cat)[2]
	if got, want := catSkillValue(fleet.skills[0]), min(0.05+logistica/10/100, 2.5); got != want || got <= 0.05 {
		t.Errorf("Recon Boost con Logistics %.0f: %v, se esperaba %v", logistica, got, want)
	}
	var session *chapterSession
	if session.catBest(fleet, catSkillAmbushDodge) == 0 {
		t.Fatal("ambush_doge sin valor")
	}
	sesion := &chapterSession{template: &chapterTemplate{investigationRatio: 0}}
	sin := sesion.ambushRate(groupRecon{}, 3, 1, 1)
	con := sesion.ambushRate(groupRecon{catAmbush: 0.25}, 3, 1, 1)
	if con >= sin || con != sin*0.75 {
		t.Errorf("emboscada con el gato: %v, sin él %v", con, sin)
	}
	fuerte := subHunter{power: 1e6, level: 120}
	if subStrikeRate(fuerte, 1) != subStrikeMaxRate {
		t.Error("sin gato el tope no es 20 %")
	}
	fuerte.torpedo = 0.2
	if subStrikeRate(fuerte, 1) != subStrikeCatMaxRate {
		t.Error("con torpedo_power_up el tope no es 25 %")
	}
}

// TestMotor_Gatos_AtaquePreventivo: con el gato del ataque y una tirada que
// sale, la flota que termina sobre un enemigo común le saca vida y lo manda
// como acción de flota con el id del efecto; sobre el jefe, nada.
func TestMotor_Gatos_AtaquePreventivo(t *testing.T) {
	cat := catWithEffect(t, 100112)
	fleet := fleetOf([]uint32{1, 1, 2, 4}, cat, 1, 100112)
	var expedition uint32
	for id, e := range expeditionTemplates {
		if !e.isBoss() && e.Level > 0 {
			expedition = id
			break
		}
	}
	enemigo := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(1, 1), ItemType: proto.Uint32(attachEnemy), ItemId: proto.Uint32(expedition), ItemFlag: proto.Uint32(cellFlagActive), ItemData: proto.Uint32(0)}
	session := &chapterSession{info: &protobuf.CURRENTCHAPTERINFO{CellList: []*protobuf.CHAPTERCELLINFO_P13{enemigo}}}
	reply := opReply(nil)
	session.catPreemptiveStrike(fleet, reply, func() float64 { return 0.99 })
	if len(reply.FleetActList) != 0 {
		t.Fatal("atacó con una tirada que no salió")
	}
	session.catPreemptiveStrike(fleet, reply, func() float64 { return 0 })
	if len(reply.FleetActList) != 1 || reply.FleetActList[0].GetCommanderSkillEffectId() != 100112 || enemigo.GetItemData() < subStrikeMinRate {
		t.Fatalf("ataque: %v, vida quitada %d", reply.FleetActList, enemigo.GetItemData())
	}
}
