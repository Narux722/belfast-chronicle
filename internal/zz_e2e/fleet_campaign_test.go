package e2e

import (
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestFleetNewPlayerCampaign: a new commander's first sortie (1-1), the
// drops, exp, stars, Hard/Clearing Mode on the cleared chapter.
func TestFleetNewPlayerCampaign(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetNewAccount(t, env, "QA-Flota")
	defer c.Close()
	id := c.CommanderID
	t.Logf("commander %d burst %v", id, Names(burst))

	ships := fleetShips(burst)
	groups := fleetGroups(burst)
	res := fleetResources(burst)
	var shipDesc []string
	for _, s := range ships {
		shipDesc = append(shipDesc, fmt.Sprintf("%d:%d lv%d e%d i%d lock%d", s.GetId(), s.GetTemplateId(), s.GetLevel(), s.GetEnergy(), s.GetIntimacy(), s.GetIsLocked()))
	}
	t.Logf("ships %v", shipDesc)
	for gid, g := range groups {
		t.Logf("fleet %d %q ships %v", gid, g.GetName(), g.GetShipList())
	}
	t.Logf("resources %v", res)
	fleet1 := groups[1].GetShipList()
	rep.check("Cuenta nueva", "CS_10020/10022/10024/11001", "naves iniciales en flota 1", fmt.Sprintf("%d naves, flota 1 %v", len(ships), fleet1), len(fleet1) >= 1)

	// tasks the new player has
	if tasks, ok := Find[*protobuf.SC_20001](burst); ok {
		var ids []string
		for _, task := range tasks.GetInfo() {
			ids = append(ids, fmt.Sprintf("%d:%d", task.GetId(), task.GetProgress()))
		}
		t.Logf("tasks %v", ids)
	}

	// 1-1 sortie
	m, reply := fleetSortie(t, c, 101, fleetMainFleet(1, fleet1), 0)
	if m == nil {
		rep.check("Salida 1-1", "CS_13101 id 101", "result 0", fmt.Sprintf("result %d", reply.GetResult()), false)
		return
	}
	var cells []string
	for _, cell := range m.info.CellList {
		cells = append(cells, m.cellStr(cell))
	}
	t.Logf("1-1 map: %v groups %d loop %d", cells, len(m.info.MainGroupList), m.info.GetLoopFlag())
	rep.check("Salida 1-1", "CS_13101 id 101 flota 1", "result 0 y mapa", fmt.Sprintf("result 0, %d celdas, %d enemigos", len(m.info.CellList), len(m.targets())), true)
	m.clear(1, 6)
	rep.check("Mapa 1-1", "CS_13103 move/ambush + CS_40001/40003 S + CS_13106", "jefe derrotado sin rechazos",
		fmt.Sprintf("%d batallas, %d emboscadas, jefe %v, rechazos %v", m.battles, m.ambushes, m.bossDown, m.refusals), m.bossDown && len(m.refusals) == 0)
	items := 0
	for _, d := range m.drops {
		if d.GetType() == 2 {
			items += int(d.GetNumber())
		}
	}
	rep.check("Drops 1-1 (drop_rates.json)", "victorias S", "oro + objetos extra en enemigo comun; jefe x5", fmt.Sprintf("drops %s; naves nuevas %d", fleetDrops(m.drops), len(m.newShips)), items > 2)
	var expDesc []string
	for sid, exp := range m.expGained {
		expDesc = append(expDesc, fmt.Sprintf("%d:+%d", sid, exp))
	}
	rep.check("EXP de naves", "SC_40004 ship_exp_list", "exp > 0 por nave", fmt.Sprintf("%v", expDesc), len(m.expGained) == len(fleet1))

	// retreat after the win
	ret := m.op(0, 0, 0, 0)
	rep.check("Retirada tras ganar", "CS_13103 act 0", "result 0", fmt.Sprintf("result %d auto_time %d", ret.GetResult(), ret.GetAutoBattleTimeUpdate()), ret.GetResult() == 0)
	c.Close()

	// relogin: progress, stars, ships
	c2, burst2 := fleetRelogin(t, env, id)
	defer c2.Close()
	ch := fleetChapterInfo(burst2, 101)
	if ch == nil {
		rep.check("Progreso 1-1", "relogin SC_13001", "progress 100", "sin fila", false)
	} else {
		desc := fmt.Sprintf("progress %d boss %d enemy %d box %d defeat %d", ch.GetProgress(), ch.GetKillBossCount(), ch.GetKillEnemyCount(), ch.GetTakeBoxCount(), ch.GetDefeatCount())
		rep.check("Progreso y 3 estrellas 1-1", "relogin SC_13001", "progress 100, boss>=1 enemy>=3 box>=1", desc,
			ch.GetProgress() == 100 && ch.GetKillBossCount() >= 1 && ch.GetKillEnemyCount() >= 3 && ch.GetTakeBoxCount() >= 1)
	}
	ships2 := fleetShips(burst2)
	var after []string
	okLevels := true
	for _, sid := range fleet1 {
		before, now := ships[sid], ships2[sid]
		if now == nil {
			okLevels = false
			continue
		}
		after = append(after, fmt.Sprintf("%d lv%d->%d exp%d->%d e%d i%d->%d", sid, before.GetLevel(), now.GetLevel(), before.GetExp(), now.GetExp(), now.GetEnergy(), before.GetIntimacy(), now.GetIntimacy()))
		if now.GetLevel()*100000+now.GetExp() <= before.GetLevel()*100000+before.GetExp() {
			okLevels = false
		}
	}
	rep.check("EXP/nivel/afinidad/moral persistidos", "relogin SC_12001", "exp sube, afinidad sube, moral 150", fmt.Sprintf("%v", after), okLevels)
	moraleOK := true
	for _, sid := range fleet1 {
		if ships2[sid].GetEnergy() != 150 {
			moraleOK = false
		}
	}
	rep.check("Moral 150 tras batallas", "relogin SC_12001 energy", "150", fmt.Sprintf("%v", after), moraleOK)
	if p, ok := Find[*protobuf.SC_11003](burst2); ok {
		t.Logf("commander level %d exp %d", p.GetLevel(), p.GetExp())
	}

	// Clearing Mode on the cleared chapter
	m2, reply2 := fleetSortie(t, c2, 101, fleetMainFleet(1, fleet1), 1)
	if m2 == nil {
		rep.check("Clearing Mode 1-1", "CS_13101 loop_flag 1", "result 0 loop_flag 1", fmt.Sprintf("result %d", reply2.GetResult()), false)
	} else {
		rep.check("Clearing Mode 1-1", "CS_13101 loop_flag 1", "loop_flag 1", fmt.Sprintf("loop_flag %d", m2.info.GetLoopFlag()), m2.info.GetLoopFlag() == 1)
		m2.clear(1, 6)
		rep.check("Mapa en Clearing Mode", "move + batallas", "sin emboscadas, jefe derrotado", fmt.Sprintf("%d batallas, %d emboscadas, jefe %v, rechazos %v", m2.battles, m2.ambushes, m2.bossDown, m2.refusals), m2.ambushes == 0 && m2.bossDown)
		// auto-repeat retreat: act_arg_1 1 records the handover
		ret2 := m2.op(0, 0, 1, 0)
		rep.check("Retirada en Auto-Repeat", "CS_13103 act 0 arg1 1", "result 0 y auto_battle_time_update > 0 (record de Handover)", fmt.Sprintf("result %d auto_time %d", ret2.GetResult(), ret2.GetAutoBattleTimeUpdate()), ret2.GetResult() == 0 && ret2.GetAutoBattleTimeUpdate() > 0)
	}

	// a lost battle and retreat: progress unchanged; 1-2 sortie then loss
	m3, reply3 := fleetSortie(t, c2, 102, fleetMainFleet(1, fleet1), 0)
	if m3 == nil {
		rep.check("Salida 1-2", "CS_13101 id 102", "result 0", fmt.Sprintf("result %d", reply3.GetResult()), false)
	} else {
		targets := m3.targets()
		if len(targets) > 0 {
			m3.moveTo(1, targets[0].GetPos().GetRow(), targets[0].GetPos().GetColumn())
			g := m3.group(1)
			here := m3.cell(g.GetPos().GetRow(), g.GetPos().GetColumn())
			if here.GetItemType() == 5 && here.GetItemFlag() == 2 {
				ans := m3.op(4, 1, 0, 0) // fight
				m3.merge(ans.GetMapUpdate())
			}
			if fleetIsEnemy(m3.cell(g.GetPos().GetRow(), g.GetPos().GetColumn())) {
				lost := m3.battle(1, 1, 0) // score C: a loss, ships sunk
				rep.check("Batalla perdida 1-2", "CS_40003 score 1, hp 0", "result 0, sin drops", fmt.Sprintf("result %d drops %s exp %d", fleetRes(lost), fleetDrops(lost.GetDropInfo()), len(lost.GetShipExpList())), lost != nil && lost.GetResult() == 0 && len(lost.GetDropInfo()) == 0)
				// repair op on the map: one ship, the one the repair window was
				// opened on (act_arg_1)
				rp := m3.op(6, 1, fleet1[0], 0)
				full := len(rp.GetShipUpdate()) == 1 && rp.GetShipUpdate()[0].GetId() == fleet1[0] && rp.GetShipUpdate()[0].GetHpRant() == 10000
				rep.check("Reparar en el mapa", fmt.Sprintf("CS_13103 act 6 arg1 %d", fleet1[0]), "result 0 y ship_update de esa nave a HP 10000", fmt.Sprintf("result %d ship_update %v", rp.GetResult(), rp.GetShipUpdate()), rp.GetResult() == 0 && full)
			}
		}
		ret3 := m3.op(0, 0, 0, 0)
		rep.check("Retirada sin ganar", "CS_13103 act 0", "result 0", fmt.Sprintf("result %d", ret3.GetResult()), ret3.GetResult() == 0)
	}
	c2.Close()
	c3, burst3 := fleetRelogin(t, env, id)
	defer c3.Close()
	ch2 := fleetChapterInfo(burst3, 102)
	rep.check("Progreso 1-2 tras retirarse sin ganar", "relogin SC_13001", "sin progreso", fmt.Sprintf("%v", ch2), ch2 == nil || ch2.GetProgress() == 0)
	if cur, ok := Find[*protobuf.SC_13000](burst3); ok {
		rep.check("Sin salida en curso", "relogin SC_13000", "current_chapter vacio", fmt.Sprintf("current %d", cur.GetCurrentChapter().GetId()), cur.GetCurrentChapter() == nil)
	}
	_ = proto.Uint32
	_ = time.Second
}
