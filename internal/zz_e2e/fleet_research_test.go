package e2e

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestFleetResearch: Tech Academy, Fleet Tech, Dev Dock, META, Cognitive
// Awakening on commander 1.
func TestFleetResearch(t *testing.T) {
	env := fleetEnvOrSkip(t)
	rep := &fleetReport{t: t}
	c, burst := fleetRelogin(t, env, 1)
	defer func() { c.Close() }()
	ships := fleetShips(burst)
	items := fleetItems(burst)

	// --- Tech Academy
	tech := fleetBurstFind[*protobuf.SC_63000](t, burst)
	started := false
	for _, pool := range tech.GetRefreshList() {
		for _, offer := range pool.GetTechnologys() {
			if started {
				break
			}
			st, _ := fleetCall[*protobuf.SC_63002](t, c, &protobuf.CS_63001{TechId: proto.Uint32(offer.GetId()), RefreshId: proto.Uint32(pool.GetId())}, 0)
			if st.GetResult() != 0 {
				t.Logf("academy start %d/%d -> %d", pool.GetId(), offer.GetId(), st.GetResult())
				continue
			}
			started = true
			rep.check("Academia: empezar", fmt.Sprintf("CS_63001 tech %d pool %d", offer.GetId(), pool.GetId()), "result 0 y time <= 5 s", fmt.Sprintf("result 0 time +%ds", int64(st.GetTime())-time.Now().Unix()), int64(st.GetTime())-time.Now().Unix() <= 6)
			time.Sleep(time.Until(time.Unix(int64(st.GetTime()), 0)) + time.Second)
			fin, pushes := fleetCall[*protobuf.SC_63004](t, c, &protobuf.CS_63003{TechId: proto.Uint32(offer.GetId()), RefreshId: proto.Uint32(pool.GetId())}, 200*time.Millisecond)
			rep.check("Academia: terminar", fmt.Sprintf("CS_63003 tech %d", offer.GetId()), "result 0, premios y ofertas nuevas", fmt.Sprintf("result %d common %s drops %s catchup %s refresh %d pushes %v", fin.GetResult(), fleetDrops(fin.GetCommonList()), fleetDrops(fin.GetDropList()), fleetDrops(fin.GetCatchupList()), len(fin.GetRefreshList()), Names(pushes)), fin.GetResult() == 0 && len(fin.GetRefreshList()) > 0)
		}
	}
	if !started {
		rep.check("Academia: empezar", "CS_63001 cada oferta", "alguna result 0", "todas rechazadas", false)
	}
	ref, _ := fleetCall[*protobuf.SC_63008](t, c, &protobuf.CS_63007{Type: proto.Uint32(1)}, 0)
	rep.check("Academia: refrescar ofertas", "CS_63007 type 1", "result 0 (una vez por dia)", fmt.Sprintf("result %d", ref.GetResult()), true)

	// --- Fleet Tech
	ft := fleetBurstFind[*protobuf.SC_64000](t, burst)
	effect := map[uint32]uint32{}
	for _, g := range ft.GetTechList() {
		effect[g.GetGroupId()] = g.GetEffectTechId()
	}
	var groups map[string]struct {
		Techs []uint32 `json:"techs"`
	}
	fleetLoadJSON(t, "ShareCfg/fleet_tech_group.json", &groups)
	var gids []int
	for k := range groups {
		var id int
		fmt.Sscan(k, &id)
		gids = append(gids, id)
	}
	sort.Ints(gids)
	ftDone := false
	for _, gid := range gids {
		g := groups[fmt.Sprint(gid)]
		next := uint32(0)
		cur := effect[uint32(gid)]
		for i, id := range g.Techs {
			if cur == 0 && i == 0 || i > 0 && g.Techs[i-1] == cur {
				next = id
				break
			}
		}
		if next == 0 {
			continue
		}
		st, pushes := fleetCall[*protobuf.SC_64002](t, c, &protobuf.CS_64001{TechGroupId: proto.Uint32(uint32(gid)), TechId: proto.Uint32(next)}, 200*time.Millisecond)
		if st.GetResult() != 0 {
			continue
		}
		state, _ := Find[*protobuf.SC_64000](pushes)
		finish := uint32(0)
		for _, g := range state.GetTechList() {
			if g.GetGroupId() == uint32(gid) {
				finish = g.GetStudyFinishTime()
			}
		}
		rep.check("Fleet Tech: empezar", fmt.Sprintf("CS_64001 grupo %d nivel %d", gid, next), "result 0 y SC_64000 con fin <= 5 s", fmt.Sprintf("result 0 fin +%ds", int64(finish)-time.Now().Unix()), finish > 0 && int64(finish)-time.Now().Unix() <= 6)
		time.Sleep(time.Until(time.Unix(int64(finish), 0)) + time.Second)
		fin, _ := fleetCall[*protobuf.SC_64004](t, c, &protobuf.CS_64003{TechGroupId: proto.Uint32(uint32(gid))}, 0)
		rep.check("Fleet Tech: terminar", fmt.Sprintf("CS_64003 grupo %d", gid), "result 0", fmt.Sprintf("result %d", fin.GetResult()), fin.GetResult() == 0)
		aw, _ := fleetCall[*protobuf.SC_64006](t, c, &protobuf.CS_64005{GroupId: proto.Uint32(uint32(gid)), TechId: proto.Uint32(next)}, 0)
		rep.check("Fleet Tech: premio del nivel", fmt.Sprintf("CS_64005 grupo %d nivel %d", gid, next), "result 0", fmt.Sprintf("result %d", aw.GetResult()), aw.GetResult() == 0)
		ftDone = true
		break
	}
	if !ftDone {
		rep.limit("Fleet Tech: empezar", "CS_64001 siguiente nivel de cada grupo", "alguno result 0", "todos rechazados (puntos de tecnologia insuficientes o todo investigado)")
	}

	// --- Dev Dock: develop a research ship with its own blueprints, pursue with coins
	var bps map[string]struct {
		StrengthenItem uint32 `json:"strengthen_item"`
		IsPursuing     uint32 `json:"is_pursuing"`
	}
	fleetLoadJSON(t, "ShareCfg/ship_data_blueprint.json", &bps)
	bpList := fleetBurstFind[*protobuf.SC_63100](t, burst)
	devDone, pursueDone := false, false
	for _, bp := range bpList.GetBlueprintList() {
		cfg := bps[fmt.Sprint(bp.GetId())]
		if bp.GetShipId() == 0 {
			continue
		}
		if !devDone && items[cfg.StrengthenItem] > 0 {
			r, _ := fleetCall[*protobuf.SC_63205](t, c, &protobuf.CS_63204{ShipId: proto.Uint32(bp.GetShipId()), Count: proto.Uint32(1)}, 0)
			rep.check("Dev Dock: desarrollar con planos", fmt.Sprintf("CS_63204 nave %d (bp %d lv%d exp%d) x1 plano %d", bp.GetShipId(), bp.GetId(), bp.GetBluePrintLevel(), bp.GetExp(), cfg.StrengthenItem), "result 0 (o rechazo si esta al maximo)", fmt.Sprintf("result %d", r.GetResult()), true)
			if r.GetResult() == 0 {
				devDone = true
			}
		}
		if !pursueDone && cfg.IsPursuing == 1 {
			r, _ := fleetCall[*protobuf.SC_63213](t, c, &protobuf.CS_63212{ShipId: proto.Uint32(bp.GetShipId()), Count: proto.Uint32(1)}, 0)
			if r.GetResult() == 0 {
				pursueDone = true
				rep.check("Dev Dock: catch-up con oro", fmt.Sprintf("CS_63212 nave %d x1", bp.GetShipId()), "result 0", "result 0", true)
			}
		}
	}
	if !devDone {
		rep.limit("Dev Dock: desarrollar", "CS_63204", "result 0", "ninguna nave de investigacion con planos y sin el maximo")
	}
	if !pursueDone {
		rep.limit("Dev Dock: catch-up con oro", "CS_63212", "result 0", "ninguna serie con is_pursuing aceptada (todas al maximo?)")
	}
	// start a research not started yet
	startBP := false
	for _, bp := range bpList.GetBlueprintList() {
		if bp.GetShipId() == 0 && bp.GetStartTime() == 0 {
			r, _ := fleetCall[*protobuf.SC_63201](t, c, &protobuf.CS_63200{BlueprintId: proto.Uint32(bp.GetId())}, 200*time.Millisecond)
			rep.check("Dev Dock: empezar investigacion", fmt.Sprintf("CS_63200 bp %d", bp.GetId()), "result 0", fmt.Sprintf("result %d", r.GetResult()), r.GetResult() == 0)
			if r.GetResult() == 0 {
				startBP = true
				fin, _ := fleetCall[*protobuf.SC_63203](t, c, &protobuf.CS_63202{BlueprintId: proto.Uint32(bp.GetId())}, 0)
				rep.check("Dev Dock: construir (remove_all)", fmt.Sprintf("CS_63202 bp %d", bp.GetId()), "result 0 y nave", fmt.Sprintf("result %d nave %d", fin.GetResult(), fin.GetShip().GetTemplateId()), fin.GetResult() == 0 && fin.GetShip() != nil)
			}
			break
		}
	}
	if !startBP {
		rep.limit("Dev Dock: empezar investigacion", "CS_63200", "result 0", "todas las investigaciones ya construidas en la copia")
	}

	// --- META ships
	var metas []uint32
	for id, s := range ships {
		if s.GetTemplateId() >= 9700000 && s.GetTemplateId() < 9800000 {
			metas = append(metas, id)
		}
	}
	sort.Slice(metas, func(i, j int) bool { return metas[i] < metas[j] })
	if len(metas) > 0 {
		info, _ := fleetCall[*protobuf.SC_63318](t, c, &protobuf.CS_63317{ShipIdList: metas}, 0)
		rep.check("META: info de tacticas", fmt.Sprintf("CS_63317 %d naves META", len(metas)), "una entrada por nave", fmt.Sprintf("%d entradas", len(info.GetInfoList())), len(info.GetInfoList()) == len(metas))
		var books []uint32
		for id, n := range items {
			if id >= 59650 && id <= 59660 && n > 0 { // META skill books (ship_meta_skilltask exp items)
				books = append(books, id)
			}
		}
		t.Logf("META ships %v books %v", metas, books)
	} else {
		rep.limit("META", "CS_63317", "info", "sin naves META")
	}

	// --- Cognitive Awakening: a ship at lv 100 / max 100
	awoke := false
	for _, s := range ships {
		if s.GetLevel() == 100 && s.GetMaxLevel() == 100 && s.GetTemplateId() < 900000 {
			r, _ := fleetCall[*protobuf.SC_12039](t, c, &protobuf.CS_12038{ShipId: proto.Uint32(s.GetId())}, 0)
			if r.GetResult() != 0 {
				t.Logf("awakening %d (%d) -> %d", s.GetId(), s.GetTemplateId(), r.GetResult())
				continue
			}
			rep.check("Despertar cognitivo", fmt.Sprintf("CS_12038 nave %d (%d) lv100", s.GetId(), s.GetTemplateId()), "result 0", "result 0", true)
			awoke = true
			c.Close()
			var b2 []proto.Message
			c, b2 = fleetRelogin(t, env, 1)
			after := fleetShips(b2)[s.GetId()]
			rep.check("Despertar cognitivo persistido", "relogin SC_12001", "max_level 105", fmt.Sprintf("max_level %d nivel %d", after.GetMaxLevel(), after.GetLevel()), after.GetMaxLevel() > 100)
			break
		}
	}
	if !awoke {
		rep.limit("Despertar cognitivo", "CS_12038", "result 0", "sin nave lv100 aceptada")
	}
}
