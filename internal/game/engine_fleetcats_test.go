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
	t.Skipf("no cat with effect %d", effect)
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

// TestEngine_Cats_Conditions: the map skills' conditions like the client
// (triggerCheck): 31 Knots of Justice (+1 movement with 3 DD) only with 3 to
// 6 DD; its preemptive attack, with the cat in slot 1; a submarine skill
// does not count in another fleet.
func TestEngine_Cats_Conditions(t *testing.T) {
	cat := catWithEffect(t, 100111)
	var session *chapterSession
	three := fleetOf([]uint32{1, 1, 1, 2, 4, 6}, cat, 1, 100111, 100112)
	two := fleetOf([]uint32{1, 1, 2, 2, 4, 6}, cat, 2, 100111, 100112)
	if !session.catTriggered(three, three.skills[0]) || session.catTriggered(two, two.skills[0]) {
		t.Error("move_speed: with 3 DD yes, with 2 no")
	}
	if !session.catTriggered(three, three.skills[1]) || session.catTriggered(two, two.skills[1]) {
		t.Error("attack: in slot 1 yes, in slot 2 no")
	}
	sub := fleetOf([]uint32{8, 8}, cat, 1, 400112)
	if session.catTriggered(sub, sub.skills[0]) {
		t.Error("hunt_lv counted in a fleet that is not the submarine one")
	}
	sub.subTeam = true
	if !session.catTriggered(sub, sub.skills[0]) || session.catSum(sub, catSkillHuntLv) != 1 {
		t.Error("hunt_lv did not count in the submarine fleet")
	}
}

// TestEngine_Cats_ValuesDeduced: [stat, base, step, cap] gives min(base +
// stat/step/100, cap/100); Recon Boost (Logistics) lowers the ambush × (1 −
// value); torpedo_power_up raises the submarine's attack and its cap to
// 25 %.
func TestEngine_Cats_ValuesDeduced(t *testing.T) {
	cat := catWithEffect(t, 120121)
	fleet := fleetOf([]uint32{1, 2, 4}, cat, 1, 120121)
	logistics := meowfficerAbilities(cat)[2]
	if got, want := catSkillValue(fleet.skills[0]), min(0.05+logistics/10/100, 2.5); got != want || got <= 0.05 {
		t.Errorf("Recon Boost with Logistics %.0f: %v, expected %v", logistics, got, want)
	}
	var session *chapterSession
	if session.catBest(fleet, catSkillAmbushDodge) == 0 {
		t.Fatal("ambush_doge without a value")
	}
	theSession := &chapterSession{template: &chapterTemplate{investigationRatio: 0}}
	without := theSession.ambushRate(groupRecon{}, 3, 1, 1)
	with := theSession.ambushRate(groupRecon{catAmbush: 0.25}, 3, 1, 1)
	if with >= without || with != without*0.75 {
		t.Errorf("ambush with the cat: %v, without it %v", with, without)
	}
	strong := subHunter{power: 1e6, level: 120}
	if subStrikeRate(strong, 1) != subStrikeMaxRate {
		t.Error("without a cat the cap is not 20 %")
	}
	strong.torpedo = 0.2
	if subStrikeRate(strong, 1) != subStrikeCatMaxRate {
		t.Error("with torpedo_power_up the cap is not 25 %")
	}
}

// TestEngine_Cats_AttackPreventive: with the attack cat and a roll that
// succeeds, the fleet that ends on a common enemy takes HP from it and sends
// it as a fleet action with the effect's id; on the boss, nothing.
func TestEngine_Cats_AttackPreventive(t *testing.T) {
	cat := catWithEffect(t, 100112)
	fleet := fleetOf([]uint32{1, 1, 2, 4}, cat, 1, 100112)
	var expedition uint32
	for id, e := range expeditionTemplates {
		if !e.isBoss() && e.Level > 0 {
			expedition = id
			break
		}
	}
	enemy := &protobuf.CHAPTERCELLINFO_P13{Pos: cellPos(1, 1), ItemType: proto.Uint32(attachEnemy), ItemId: proto.Uint32(expedition), ItemFlag: proto.Uint32(cellFlagActive), ItemData: proto.Uint32(0)}
	session := &chapterSession{info: &protobuf.CURRENTCHAPTERINFO{CellList: []*protobuf.CHAPTERCELLINFO_P13{enemy}}}
	reply := opReply(nil)
	session.catPreemptiveStrike(fleet, reply, func() float64 { return 0.99 })
	if len(reply.FleetActList) != 0 {
		t.Fatal("attacked with a roll that did not succeed")
	}
	session.catPreemptiveStrike(fleet, reply, func() float64 { return 0 })
	if len(reply.FleetActList) != 1 || reply.FleetActList[0].GetCommanderSkillEffectId() != 100112 || enemy.GetItemData() < subStrikeMinRate {
		t.Fatalf("attack: %v, HP taken %d", reply.FleetActList, enemy.GetItemData())
	}
}
