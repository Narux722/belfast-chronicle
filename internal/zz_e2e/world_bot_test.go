package e2e

// Operation Siren QA (2026-11-29): a protocol "bot" that plays the world the
// way the client's WSCommand:OpInteractive does (an autoactivate event
// anywhere first, then what stands under the active fleet, else a move to
// the next thing to interact with), keeping its own copy of the map from the
// server's replies and pushes so it can be diffed against a fresh CS_33106.
// Scratch QA code: delete with the rest of zz_e2e.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// World attachment types (WorldMapAttachment.Type*).
const (
	wsTypeBox       = 2
	wsTypeEnemy     = 6
	wsTypeBoss      = 8
	wsTypeEnemyAI   = 12
	wsTypeFleet     = 13
	wsTypeTransport = 17
	wsTypeEvent     = 22
	wsTypeTrap      = 23
)

// World ops (WorldConst.OpReq*).
const (
	wsOpMove        = 1
	wsOpBox         = 2
	wsOpRound       = 8
	wsOpSub         = 9
	wsOpEvent       = 10
	wsOpDiscover    = 12
	wsOpTransport   = 13
	wsOpRetreat     = 14
	wsOpTask        = 18
	wsOpMaintenance = 20
	wsOpVision      = 21
	wsOpPressing    = 25
	wsOpJumpOut     = 26
	wsOpEnterPort   = 27
	wsOpCatSalvage  = 28
	wsOpSwitchFleet = 29
	wsOpSkipBattle  = 99
)

const wsSystemWorld = 51

// wsEffect / wsEvent are the client table rows the bot needs.
type wsEffect struct {
	ID           uint32            `json:"id"`
	EffectType   uint32            `json:"effect_type"`
	Params       []json.RawMessage `json:"effect_paramater"`
	AutoActivate uint32            `json:"autoactivate"`
	EffectiveNum uint32            `json:"effective_num"`
}

type wsEvent struct {
	ID       uint32   `json:"id"`
	IsGuide  uint32   `json:"is_guide"`
	Effect   []uint32 `json:"effect"`
	Obstacle uint32   `json:"obstacle"`
}

var wsTables = sync.OnceValues(func() (map[string]wsEffect, error) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "EN", "sharecfgdata", "world_effect_data.json"))
	if err != nil {
		return nil, err
	}
	effects := map[string]wsEffect{}
	err = json.Unmarshal(raw, &effects)
	return effects, err
})

var wsEvents = sync.OnceValues(func() (map[string]wsEvent, error) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "EN", "sharecfgdata", "world_event_data.json"))
	if err != nil {
		return nil, err
	}
	events := map[string]wsEvent{}
	err = json.Unmarshal(raw, &events)
	return events, err
})

func wsEffectOf(id uint32) (wsEffect, bool) {
	effects, err := wsTables()
	if err != nil {
		return wsEffect{}, false
	}
	e, ok := effects[fmt.Sprint(id)]
	return e, ok
}

func wsEventOf(id uint32) (wsEvent, bool) {
	events, err := wsEvents()
	if err != nil {
		return wsEvent{}, false
	}
	e, ok := events[fmt.Sprint(id)]
	return e, ok
}

type wsCell = [2]uint32

// wsBot is a client of the world.
type wsBot struct {
	t   *testing.T
	c   *Client
	out *os.File

	mapID, templateID, entrance uint32
	cells                       map[wsCell][]*protobuf.WORLDITEMINFO
	fleets                      map[uint32]wsCell
	fleetShips                  map[uint32][]uint32
	subFleet                    uint32
	active                      uint32
	round                       uint32
	power, extra                uint32

	unreachable map[wsCell]bool
	skipped     map[wsCell]int
	// Problems are what the run found refused or inconsistent.
	Problems []string
	// Ops counts the ops sent by act, and Refused the refused ones.
	Ops, Refused map[uint32]int
	Battles      int
	BattleRefuse int
	Drops        []*protobuf.DROPINFO
	Maps         []uint32
	// Tasks are the world tasks (id -> TASK_INFO) as the pushes leave them.
	Tasks    map[uint32]*protobuf.TASK_INFO
	Achieved int
	switched map[uint32]int
}

func newWSBot(t *testing.T, c *Client, out *os.File) *wsBot {
	return &wsBot{t: t, c: c, out: out, cells: map[wsCell][]*protobuf.WORLDITEMINFO{}, fleets: map[uint32]wsCell{},
		fleetShips: map[uint32][]uint32{}, unreachable: map[wsCell]bool{}, skipped: map[wsCell]int{},
		Ops: map[uint32]int{}, Refused: map[uint32]int{}, Tasks: map[uint32]*protobuf.TASK_INFO{}, switched: map[uint32]int{}}
}

func (b *wsBot) logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	b.t.Log(line)
	if b.out != nil {
		fmt.Fprintln(b.out, time.Now().Format("15:04:05.000"), line)
	}
}

func (b *wsBot) problem(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	b.Problems = append(b.Problems, line)
	b.logf("PROBLEM: %s", line)
}

// setWorld reads a WORLDINFO.
func (b *wsBot) setWorld(w *protobuf.WORLDINFO) {
	if w == nil {
		return
	}
	b.mapID = w.GetMapId()
	b.entrance = w.GetEnterMapId()
	b.round = w.GetRound()
	b.power, b.extra = w.GetActionPower(), w.GetActionPowerExtra()
	for _, m := range w.GetChapterList() {
		if m.GetRandomId() == b.mapID {
			b.templateID = m.GetTemplateId()
		}
	}
	b.fleets = map[uint32]wsCell{}
	b.fleetShips = map[uint32][]uint32{}
	b.subFleet = 0
	b.Tasks = map[uint32]*protobuf.TASK_INFO{}
	for _, task := range w.GetTaskList() {
		b.Tasks[task.GetId()] = task
	}
	for i, g := range w.GetGroupList() {
		var ships []uint32
		for _, s := range g.GetShipList() {
			ships = append(ships, s.GetId())
		}
		b.fleetShips[g.GetId()] = ships
		pos := g.GetPos()
		if pos.GetRow() > 1000 || pos.GetColumn() > 1000 {
			b.subFleet = g.GetId()
			continue
		}
		b.fleets[g.GetId()] = wsCell{pos.GetRow(), pos.GetColumn()}
		if i == 0 || b.active == 0 {
			b.active = g.GetId()
		}
	}
	if _, ok := b.fleets[b.active]; !ok {
		for id := range b.fleets {
			b.active = id
			break
		}
	}
}

// setMap reads a MAPINFO (the whole map).
func (b *wsBot) setMap(m *protobuf.MAPINFO) {
	b.cells = map[wsCell][]*protobuf.WORLDITEMINFO{}
	b.mapID = m.GetId().GetRandomId()
	b.templateID = m.GetId().GetTemplateId()
	b.applyPos(m.GetPosList())
}

// applyPos is WorldProxy:UpdateMapAttachmentCells plus the fleets' cells.
func (b *wsBot) applyPos(list []*protobuf.WORLDPOSINFO) {
	for _, p := range list {
		cell := wsCell{p.GetPos().GetRow(), p.GetPos().GetColumn()}
		var items []*protobuf.WORLDITEMINFO
		for _, it := range p.GetItemList() {
			if it.GetItemType() == wsTypeFleet {
				b.fleets[it.GetItemId()] = cell
				continue
			}
			items = append(items, it)
		}
		if len(items) == 0 {
			delete(b.cells, cell)
		} else {
			b.cells[cell] = items
		}
	}
}

func wsAlive(it *protobuf.WORLDITEMINFO) bool {
	switch it.GetItemType() {
	case wsTypeEvent:
		return true
	case wsTypeEnemy, wsTypeBoss, wsTypeEnemyAI:
		return it.GetItemFlag() != 1 && it.GetItemData() != 0
	case wsTypeTransport:
		return it.GetItemData() > 0
	}
	return it.GetItemFlag() != 1
}

func wsEnemy(t uint32) bool { return t == wsTypeEnemy || t == wsTypeBoss || t == wsTypeEnemyAI }

// eventEffect is the event's next effect, if any.
func wsNextEffect(it *protobuf.WORLDITEMINFO) (wsEffect, bool) {
	if it.GetItemType() != wsTypeEvent || len(it.GetEffectList()) == 0 {
		return wsEffect{}, false
	}
	return wsEffectOf(it.GetEffectList()[0])
}

func wsSign(it *protobuf.WORLDITEMINFO) bool {
	if it.GetItemType() != wsTypeEvent {
		return false
	}
	ev, _ := wsEventOf(it.GetItemId())
	return ev.IsGuide == 1
}

// interactive is CheckInteractive: an autoactivate event anywhere, else the
// alive interactive attachment under the active fleet.
func (b *wsBot) interactive() (wsCell, *protobuf.WORLDITEMINFO) {
	keys := b.sortedCells()
	for _, cell := range keys {
		for _, it := range b.cells[cell] {
			if e, ok := wsNextEffect(it); ok && e.AutoActivate > 0 {
				return cell, it
			}
		}
	}
	at := b.fleets[b.active]
	for _, it := range b.cells[at] {
		if !wsAlive(it) {
			continue
		}
		switch t := it.GetItemType(); {
		case t == wsTypeEvent:
			if wsSign(it) {
				return at, nil
			}
			if e, ok := wsNextEffect(it); ok && e.EffectiveNum <= 1 {
				return at, it
			}
		case wsEnemy(t), t == wsTypeBox:
			return at, it
		}
	}
	return at, nil
}

func (b *wsBot) sortedCells() []wsCell {
	keys := make([]wsCell, 0, len(b.cells))
	for k := range b.cells {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	return keys
}

// target is the nearest cell with something to interact with.
func (b *wsBot) target(allowSigns bool) (wsCell, bool) {
	from := b.fleets[b.active]
	best, bestD := wsCell{}, 1<<30
	for _, cell := range b.sortedCells() {
		if b.unreachable[cell] || cell == from || b.skipped[cell] > 2 {
			continue
		}
		for _, it := range b.cells[cell] {
			ok := false
			switch t := it.GetItemType(); {
			case t == wsTypeEvent:
				if e, has := wsNextEffect(it); has && e.EffectiveNum <= 1 && (allowSigns || !wsSign(it)) {
					ok = true
				}
			case wsEnemy(t) || t == wsTypeBox:
				ok = wsAlive(it)
			}
			if !ok {
				continue
			}
			d := max(wsAbs(int(cell[0])-int(from[0])), wsAbs(int(cell[1])-int(from[1])))
			if d < bestD {
				best, bestD = cell, d
			}
		}
	}
	return best, bestD < 1<<30
}

func wsAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// op sends a CS_33103 and applies the reply; it returns the reply.
func (b *wsBot) op(act, group, arg1, arg2 uint32, cells ...wsCell) (*protobuf.SC_33104, error) {
	req := &protobuf.CS_33103{Act: proto.Uint32(act), GroupId: proto.Uint32(group), ActArg_1: proto.Uint32(arg1), ActArg_2: proto.Uint32(arg2)}
	for _, c := range cells {
		req.PosList = append(req.PosList, &protobuf.CHAPTERCELLPOS_P33{Row: proto.Uint32(c[0]), Column: proto.Uint32(c[1])})
	}
	b.Ops[act]++
	reply, pushes, err := b.c.Call(req, 150*time.Millisecond)
	if err != nil {
		return nil, err
	}
	r := reply.(*protobuf.SC_33104)
	b.applyPushes(pushes)
	if r.GetResult() != 0 {
		b.Refused[act]++
		return r, nil
	}
	b.applyPos(r.GetPosList())
	for _, a := range r.GetAiActList() {
		b.applyPos(a.GetPosList())
	}
	b.Drops = append(b.Drops, r.GetDropList()...)
	if r.GetId() != nil && r.GetId().GetRandomId() != 0 && (act == wsOpTransport || act == wsOpJumpOut || act == wsOpEvent) {
		if dest := r.GetId().GetRandomId(); dest != b.mapID {
			b.logf("  map switch %d -> %d (template %d, entrance %d), AP %d+%d", b.mapID, dest, r.GetId().GetTemplateId(), r.GetEnterMapId(), r.GetActionPower(), r.GetActionPowerExtra())
			b.mapID, b.templateID, b.entrance = dest, r.GetId().GetTemplateId(), r.GetEnterMapId()
			b.Maps = append(b.Maps, dest)
			if err := b.loadMap(); err != nil {
				return r, err
			}
		}
	}
	if act == wsOpTransport || act == wsOpJumpOut {
		b.power, b.extra = r.GetActionPower(), r.GetActionPowerExtra()
	}
	return r, nil
}

func (b *wsBot) applyPushes(pushes []proto.Message) {
	for _, m := range pushes {
		switch p := m.(type) {
		case *protobuf.SC_33105:
			b.applyPos(p.GetPosList())
		case *protobuf.SC_33203:
			for _, task := range p.GetUpdateList() {
				if _, ok := b.Tasks[task.GetId()]; !ok {
					b.logf("  task %d accepted (progress %d)", task.GetId(), task.GetProgress())
				} else {
					b.logf("  task %d progress %d", task.GetId(), task.GetProgress())
				}
				b.Tasks[task.GetId()] = task
			}
		case *protobuf.SC_33204:
			for _, id := range p.GetDeleteList() {
				b.logf("  task %d deleted", id)
				delete(b.Tasks, id)
			}
		case *protobuf.SC_33601:
			b.Achieved += len(p.GetTargetList())
		}
	}
}

// loadMap is CS_33106 for the active map.
func (b *wsBot) loadMap() error {
	reply, _, err := b.c.Call(&protobuf.CS_33106{Id: proto.Uint32(b.mapID)}, 0)
	if err != nil {
		return err
	}
	r := reply.(*protobuf.SC_33107)
	if r.GetResult() != 0 {
		b.problem("CS_33106 map %d result %d", b.mapID, r.GetResult())
		return nil
	}
	b.setMap(r.GetMap())
	b.unreachable = map[wsCell]bool{}
	b.skipped = map[wsCell]int{}
	b.logf("  map %d template %d: %d cells with attachments, %d land, %d discovered, flags %v", b.mapID, b.templateID, len(b.cells), len(r.GetMap().GetLandList()), len(r.GetMap().GetCellList()), r.GetMap().GetStateFlag())
	return nil
}

// fullState is CS_33000 type 1 (ReqWorldForServer).
func (b *wsBot) fullState() (*protobuf.SC_33001, error) {
	reply, _, err := b.c.Call(&protobuf.CS_33000{Type: proto.Uint32(1)}, 0)
	if err != nil {
		return nil, err
	}
	return reply.(*protobuf.SC_33001), nil
}

// checkConsistency diffs the bot's map with a fresh CS_33106.
func (b *wsBot) checkConsistency(label string) {
	reply, _, err := b.c.Call(&protobuf.CS_33106{Id: proto.Uint32(b.mapID)}, 0)
	if err != nil {
		b.problem("%s: CS_33106 %v", label, err)
		return
	}
	r := reply.(*protobuf.SC_33107)
	if r.GetResult() != 0 {
		b.problem("%s: CS_33106 result %d", label, r.GetResult())
		return
	}
	fresh := newWSBot(b.t, nil, nil)
	fresh.setMap(r.GetMap())
	describe := func(items []*protobuf.WORLDITEMINFO) string {
		var parts []string
		for _, it := range items {
			parts = append(parts, fmt.Sprintf("%d:%d/f%d/d%d/e%v", it.GetItemType(), it.GetItemId(), it.GetItemFlag(), it.GetItemData(), it.GetEffectList()))
		}
		sort.Strings(parts)
		return strings.Join(parts, ",")
	}
	diffs := 0
	seen := map[wsCell]bool{}
	for cell, items := range b.cells {
		seen[cell] = true
		if a, f := describe(items), describe(fresh.cells[cell]); a != f {
			diffs++
			if diffs <= 5 {
				b.problem("%s: cell %v local [%s] server [%s]", label, cell, a, f)
			}
		}
	}
	for cell, items := range fresh.cells {
		if !seen[cell] {
			diffs++
			if diffs <= 5 {
				b.problem("%s: cell %v local [] server [%s]", label, cell, describe(items))
			}
		}
	}
	for id, cell := range fresh.fleets {
		if b.fleets[id] != cell {
			b.problem("%s: fleet %d local %v server %v", label, id, b.fleets[id], cell)
		}
	}
	if diffs > 5 {
		b.problem("%s: %d cells differ in all", label, diffs)
	}
}

// battle fights the enemy under the active fleet: CS_40001 then CS_40003
// with score (4 S, 0 D) and every ship left at hp (1/10000 of... the client
// sends hp_rest as the ship's hp rate in 1/10000, WriteBack's bp).
func (b *wsBot) battle(enemy *protobuf.WORLDITEMINFO, score, hp uint32) (*protobuf.SC_40004, []proto.Message, error) {
	ships := b.fleetShips[b.active]
	b.Battles++
	reply, _, err := b.c.Call(&protobuf.CS_40001{System: proto.Uint32(wsSystemWorld), ShipIdList: ships, Data: proto.Uint32(enemy.GetItemId())}, 0)
	if err != nil {
		return nil, nil, err
	}
	begin := reply.(*protobuf.SC_40002)
	if begin.GetResult() != 0 {
		b.BattleRefuse++
		b.problem("CS_40001 enemy %d (type %d) at %v result %d", enemy.GetItemId(), enemy.GetItemType(), b.fleets[b.active], begin.GetResult())
		return nil, nil, nil
	}
	req := &protobuf.CS_40003{System: proto.Uint32(wsSystemWorld), Data: proto.Uint32(enemy.GetItemId()), Key: proto.Uint32(begin.GetKey()),
		Score: proto.Uint32(score), TotalTime: proto.Uint32(60), BotPercentage: proto.Uint32(0), ExtraParam: proto.Uint32(0),
		AutoBefore: proto.Uint32(0), AutoSwitchTime: proto.Uint32(0), AutoAfter: proto.Uint32(0), BossHp: proto.Uint32(5000)}
	for _, id := range ships {
		req.Statistics = append(req.Statistics, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), DamageCause: proto.Uint32(1000), DamageCaused: proto.Uint32(100), HpRest: proto.Uint32(hp), MaxDamageOnce: proto.Uint32(500), ShipGearScore: proto.Uint32(100)})
	}
	end, pushes, err := b.c.Call(req, 300*time.Millisecond)
	if err != nil {
		return nil, nil, err
	}
	finish := end.(*protobuf.SC_40004)
	if finish.GetResult() != 0 {
		b.BattleRefuse++
		b.problem("CS_40003 enemy %d result %d", enemy.GetItemId(), finish.GetResult())
		return finish, pushes, nil
	}
	b.applyPushes(pushes)
	b.Drops = append(b.Drops, finish.GetDropInfo()...)
	return finish, pushes, nil
}

// step plays one OpInteractive; false when there is nothing left to do.
func (b *wsBot) step() (bool, error) {
	if b.round%2 == 1 {
		r, err := b.op(wsOpRound, b.active, 0, 0)
		if err != nil {
			return false, err
		}
		if r.GetResult() != 0 {
			b.problem("round op result %d", r.GetResult())
		}
		b.round++
		return true, nil
	}
	cell, it := b.interactive()
	if it != nil {
		switch t := it.GetItemType(); {
		case t == wsTypeEvent:
			e, _ := wsNextEffect(it)
			arg1 := uint32(0)
			if e.EffectType == 27 && len(e.Params) >= 2 {
				var options [][]uint32
				_ = json.Unmarshal(e.Params[1], &options)
				if len(options) > 0 && len(options[0]) == 2 {
					arg1 = options[0][1]
				}
			}
			r, err := b.op(wsOpEvent, b.active, arg1, 0, cell)
			if err != nil {
				return false, err
			}
			b.logf("event %d at %v effect %d (type %d, auto %d) -> result %d, %d cells, drops %d", it.GetItemId(), cell, e.ID, e.EffectType, e.AutoActivate, r.GetResult(), len(r.GetPosList()), len(r.GetDropList()))
			if r.GetResult() != 0 {
				b.problem("event %d effect %d (type %d) at %v refused %d", it.GetItemId(), e.ID, e.EffectType, cell, r.GetResult())
				// the client would stop asking (triggered): drop it locally
				b.dropItem(cell, it)
			} else if len(r.GetPosList()) > 1 {
				// the map changed (walls taken away, a story stage in):
				// the cells a move was refused to may be reachable now
				b.unreachable = map[wsCell]bool{}
			}
			return true, nil
		case wsEnemy(t):
			finish, _, err := b.battle(it, 4, 8000)
			if err != nil {
				return false, err
			}
			if finish == nil || finish.GetResult() != 0 {
				b.dropItem(cell, it)
				return true, nil
			}
			b.logf("battle enemy %d (type %d) at %v: exp ships %d, player exp %d, drops %v, hp drops %d", it.GetItemId(), t, cell, len(finish.GetShipExpList()), finish.GetPlayerExp(), wsDrops(finish.GetDropInfo()), len(finish.GetHpDropInfo()))
			// the client's WriteBack: the enemy is beaten (the push may
			// put it back with flag 1)
			for _, e := range b.cells[cell] {
				if e == it && wsAlive(e) && e.GetItemFlag() != 1 {
					b.problem("enemy %d at %v still alive after a won battle (flag %d data %d)", e.GetItemId(), cell, e.GetItemFlag(), e.GetItemData())
					b.dropItem(cell, it)
				}
			}
			return true, nil
		case t == wsTypeBox:
			r, err := b.op(wsOpBox, b.active, 0, 0)
			if err != nil {
				return false, err
			}
			b.logf("box %d at %v -> result %d drops %v", it.GetItemId(), cell, r.GetResult(), wsDrops(r.GetDropList()))
			if r.GetResult() != 0 {
				b.problem("box %d at %v refused %d", it.GetItemId(), cell, r.GetResult())
				b.dropItem(cell, it)
			}
			return true, nil
		}
	}
	to, ok := b.target(false)
	if !ok {
		if to, ok = b.target(true); !ok {
			return false, nil
		}
		// a sign: the client triggers it on a click (the guide), as an event
		for _, it := range b.cells[to] {
			if wsSign(it) {
				if b.fleets[b.active] == to {
					break
				}
			}
		}
	}
	from := b.fleets[b.active]
	r, err := b.op(wsOpMove, b.active, to[0], to[1])
	if err != nil {
		return false, err
	}
	if r.GetResult() != 0 {
		b.logf("move %v -> %v refused %d", from, to, r.GetResult())
		b.unreachable[to] = true
		return true, nil
	}
	path := r.GetMovePath()
	if len(path) > 0 {
		end := path[len(path)-1]
		b.fleets[b.active] = wsCell{end.GetRow(), end.GetColumn()}
	}
	b.round++
	b.logf("move fleet %d %v -> %v (%d steps), now at %v", b.active, from, to, len(path), b.fleets[b.active])
	if b.fleets[b.active] != to {
		b.skipped[to]++
	}
	// a sign under the fleet: ask for it once as the guide would
	for _, it := range b.cells[b.fleets[b.active]] {
		if wsSign(it) && len(it.GetEffectList()) > 0 {
			e, _ := wsNextEffect(it)
			r, err := b.op(wsOpEvent, b.active, 0, 0, b.fleets[b.active])
			if err != nil {
				return false, err
			}
			b.logf("sign event %d effect %d (type %d) -> result %d", it.GetItemId(), e.ID, e.EffectType, r.GetResult())
			if r.GetResult() != 0 {
				b.skipped[b.fleets[b.active]] = 10
			}
			break
		}
	}
	return true, nil
}

func (b *wsBot) dropItem(cell wsCell, it *protobuf.WORLDITEMINFO) {
	b.cells[cell] = slices.DeleteFunc(b.cells[cell], func(x *protobuf.WORLDITEMINFO) bool { return x == it })
	if len(b.cells[cell]) == 0 {
		delete(b.cells, cell)
	}
}

func wsDrops(drops []*protobuf.DROPINFO) string {
	var parts []string
	for _, d := range drops {
		parts = append(parts, fmt.Sprintf("%d:%d:%d", d.GetType(), d.GetId(), d.GetNumber()))
	}
	return strings.Join(parts, " ")
}

// describeMap lists what is on the map (for the log).
func (b *wsBot) describeMap() string {
	var parts []string
	for _, cell := range b.sortedCells() {
		for _, it := range b.cells[cell] {
			parts = append(parts, fmt.Sprintf("%v %d:%d f%d d%d e%v", cell, it.GetItemType(), it.GetItemId(), it.GetItemFlag(), it.GetItemData(), it.GetEffectList()))
		}
	}
	var fleets []string
	for id, c := range b.fleets {
		fleets = append(fleets, fmt.Sprintf("fleet %d@%v", id, c))
	}
	sort.Strings(fleets)
	return strings.Join(fleets, " ") + " | " + strings.Join(parts, "; ")
}

// wsTask / wsEntrance are the rows of world_task_data and
// world_chapter_colormask the bot needs.
type wsTask struct {
	ID                uint32 `json:"id"`
	Name              string `json:"name"`
	CompleteCondition uint32 `json:"complete_condition"`
	CompleteNum       uint32 `json:"complete_parameter_num"`
	AutoComplete      uint32 `json:"auto_complete"`
}

type wsEntrance struct {
	ID          uint32     `json:"id"`
	Chapter     uint32     `json:"chapter"`
	World       uint32     `json:"world"`
	TaskChapter [][]uint32 `json:"task_chapter"`
	MapTransfer []uint32   `json:"map_transfer"`
	PortIcon    uint32     `json:"port_map_icon"`
	AreaPos     []float64  `json:"area_pos"`
}

type wsTemplate struct {
	Grids [][]json.RawMessage `json:"grids"`
	// the orders the map allows: submarine, detection, maintenance
	// (SVOrderPanel locks the others)
	Orders []uint32 `json:"instruction_available"`
}

var wsTemplateTable = sync.OnceValues(func() (map[string]wsTemplate, error) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "EN", "sharecfgdata", "world_chapter_template.json"))
	if err != nil {
		return nil, err
	}
	rows := map[string]wsTemplate{}
	err = json.Unmarshal(raw, &rows)
	return rows, err
})

// wsOrderAvailable tells whether a map template allows order (0
// submarine, 1 detection, 2 maintenance), as the engine reads
// instruction_available.
func wsOrderAvailable(templateID uint32, order int) bool {
	rows, err := wsTemplateTable()
	if err != nil {
		return true
	}
	orders := rows[fmt.Sprint(templateID)].Orders
	return order >= len(orders) || orders[order] != 0
}

// wsAngle is calcPositionAngle (support/helpers/calculation.lua): the signed
// angle between (x, y) and up.
func wsAngle(x, y float64) float64 {
	n := math.Hypot(x, y)
	if n == 0 {
		return 0
	}
	a := math.Acos(y/n) * 180 / math.Pi
	if x > 0 {
		return a
	}
	return -a
}

// transportPos is WorldMap:CalcTransportPos: the edge cell of the
// destination template's grid that faces the entrance the fleets come from.
func wsTransportPos(templateID, from, to uint32) (wsCell, bool) {
	entrances, err := wsEntranceTable()
	if err != nil {
		return wsCell{}, false
	}
	templates, err := wsTemplateTable()
	if err != nil {
		return wsCell{}, false
	}
	src, dst := entrances[fmt.Sprint(from)], entrances[fmt.Sprint(to)]
	tpl, ok := templates[fmt.Sprint(templateID)]
	if !ok || len(src.AreaPos) < 2 || len(dst.AreaPos) < 2 {
		return wsCell{}, false
	}
	top, bottom, left, right := 1<<30, 0, 1<<30, 0
	for _, g := range tpl.Grids {
		if len(g) < 2 {
			continue
		}
		var r, c int
		_ = json.Unmarshal(g[0], &r)
		_ = json.Unmarshal(g[1], &c)
		top, bottom, left, right = min(top, r), max(bottom, r), min(left, c), max(right, c)
	}
	want := wsAngle(src.AreaPos[0]-dst.AreaPos[0], src.AreaPos[1]-dst.AreaPos[1])
	cr, cc := float64(top+bottom)/2, float64(left+right)/2
	best, bestD := wsCell{}, math.Inf(1)
	try := func(r, c int) {
		if d := math.Abs(wsAngle(float64(c)-cc, cr-float64(r)) - want); d < bestD {
			best, bestD = wsCell{uint32(r), uint32(c)}, d
		}
	}
	for c := left + 1; c <= right-1; c++ {
		try(top, c)
		try(bottom, c)
	}
	for r := top + 1; r <= bottom-1; r++ {
		try(r, left)
		try(r, right)
	}
	return best, !math.IsInf(bestD, 1)
}

var wsTaskTable = sync.OnceValues(func() (map[string]wsTask, error) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "EN", "ShareCfg", "world_task_data.json"))
	if err != nil {
		return nil, err
	}
	rows := map[string]wsTask{}
	err = json.Unmarshal(raw, &rows)
	return rows, err
})

var wsEntranceTable = sync.OnceValues(func() (map[string]wsEntrance, error) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "EN", "ShareCfg", "world_chapter_colormask.json"))
	if err != nil {
		return nil, err
	}
	rows := map[string]wsEntrance{}
	err = json.Unmarshal(raw, &rows)
	return rows, err
})

// submitTasks submits the finished tasks (CS_33207); it returns how many.
func (b *wsBot) submitTasks() (int, error) {
	tasks, err := wsTaskTable()
	if err != nil {
		return 0, err
	}
	n := 0
	ids := make([]uint32, 0, len(b.Tasks))
	for id := range b.Tasks {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		task := b.Tasks[id]
		row := tasks[fmt.Sprint(id)]
		if task.GetSubmiteTime() != 0 || task.GetProgress() < max(row.CompleteNum, 1) {
			continue
		}
		reply, pushes, err := b.c.Call(&protobuf.CS_33207{TaskId: proto.Uint32(id)}, 200*time.Millisecond)
		if err != nil {
			return n, err
		}
		b.applyPushes(pushes)
		r := reply.(*protobuf.SC_33208)
		b.logf("submit task %d %q (cond %d, %d/%d) -> result %d drops %s exp %d", id, row.Name, row.CompleteCondition, task.GetProgress(), row.CompleteNum, r.GetResult(), wsDrops(r.GetDrops()), r.GetExp())
		if r.GetResult() != 0 {
			b.problem("CS_33207 task %d result %d", id, r.GetResult())
			continue
		}
		n++
		b.Drops = append(b.Drops, r.GetDrops()...)
		if t, ok := b.Tasks[id]; ok && t.GetSubmiteTime() == 0 {
			t.SubmiteTime = proto.Uint32(uint32(time.Now().Unix()))
		}
	}
	return n, nil
}

// storyMap is the map an alive task leads to (task_chapter) and its entrance.
func (b *wsBot) storyMap() (mapID, entrance, task uint32) {
	entrances, err := wsEntranceTable()
	if err != nil {
		return 0, 0, 0
	}
	keys := make([]string, 0, len(entrances))
	for k := range entrances {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ids := make([]uint32, 0, len(b.Tasks))
	for id, t := range b.Tasks {
		if t.GetSubmiteTime() == 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		for _, k := range keys {
			e := entrances[k]
			for _, tc := range e.TaskChapter {
				if len(tc) == 2 && tc[0] == id {
					return tc[1], e.ID, id
				}
			}
		}
	}
	return 0, 0, 0
}

// switchFleet makes another normal fleet the active one (OpReqSwitchFleet)
// when the active one has nothing it can reach; false when none helps.
func (b *wsBot) switchFleet() (bool, error) {
	ids := make([]uint32, 0, len(b.fleets))
	for id := range b.fleets {
		if id != b.active {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		if b.switched[id] > 2 {
			continue
		}
		b.switched[id]++
		r, err := b.op(wsOpSwitchFleet, id, 0, 0)
		if err != nil {
			return false, err
		}
		b.logf("switch active fleet %d -> %d: result %d", b.active, id, r.GetResult())
		if r.GetResult() != 0 {
			b.problem("OpReqSwitchFleet to %d refused %d", id, r.GetResult())
			continue
		}
		b.active = id
		b.unreachable = map[wsCell]bool{}
		return true, nil
	}
	return false, nil
}
