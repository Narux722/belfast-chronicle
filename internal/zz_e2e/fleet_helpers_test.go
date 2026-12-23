package e2e

// QA fleet/campaign helpers (fleet QA agent, 2026-11-29). Gated by E2E_ADDR
// (test server) and E2E_DB (its DB copy, for LoginCommander). Scratch: delete
// with the rest of the package when testing is done.

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// fleetSkillMax is a skill's highest level (skill_data_template max_level;
// 10 for one the table doesn't have).
var fleetSkillMax = sync.OnceValue(func() func(uint32) uint32 {
	levels := map[string]struct {
		Max uint32 `json:"max_level"`
	}{}
	if raw, err := os.ReadFile("../../data/EN/ShareCfg/skill_data_template.json"); err == nil {
		_ = json.Unmarshal(raw, &levels)
	}
	return func(id uint32) uint32 {
		if row, ok := levels[fmt.Sprint(id)]; ok && row.Max > 0 {
			return row.Max
		}
		return 10
	}
})

type fleetEnv struct {
	addr string
	db   string
}

func fleetEnvOrSkip(t *testing.T) fleetEnv {
	t.Helper()
	addr := os.Getenv("E2E_ADDR")
	if addr == "" {
		t.Skip("E2E_ADDR not set")
	}
	return fleetEnv{addr: addr, db: os.Getenv("E2E_DB")}
}

// fleetCall sends req and returns the reply as T, failing the test on a
// transport error or a reply of another type.
func fleetCall[T proto.Message](t *testing.T, c *Client, req proto.Message, trail time.Duration) (T, []proto.Message) {
	t.Helper()
	reply, pushes, err := c.Call(req, trail)
	if err != nil {
		var zero T
		t.Fatalf("%s: %v (pushes %v)", Name(req), err, Names(pushes))
		return zero, pushes
	}
	typed, ok := reply.(T)
	if !ok {
		t.Fatalf("%s: reply %s", Name(req), Name(reply))
	}
	return typed, pushes
}

// fleetAwait sends req and reads until a message of type T arrives (for
// replies whose id isn't the request's + 1, e.g. CS_13106 -> SC_13105).
func fleetAwait[T proto.Message](t *testing.T, c *Client, req proto.Message, trail time.Duration) (T, []proto.Message) {
	t.Helper()
	var zero T
	if err := c.Send(req); err != nil {
		t.Fatalf("%s: %v", Name(req), err)
	}
	var pushes []proto.Message
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		msgs := c.Drain(200 * time.Millisecond)
		for i, msg := range msgs {
			if typed, ok := msg.(T); ok {
				pushes = append(pushes, msgs[:i]...)
				pushes = append(pushes, msgs[i+1:]...)
				if trail > 0 {
					pushes = append(pushes, c.Drain(trail)...)
				}
				return typed, pushes
			}
		}
		pushes = append(pushes, msgs...)
	}
	t.Fatalf("%s: no %T within 10s (got %v)", Name(req), zero, Names(pushes))
	return zero, pushes
}

// fleetTry is fleetCall without failing: the reply (nil on error) and pushes.
func fleetTry(c *Client, req proto.Message, trail time.Duration) (proto.Message, []proto.Message, error) {
	return c.Call(req, trail)
}

// fleetRes is a reply's result, 9999 when it has none.
func fleetRes(msg proto.Message) uint32 {
	r, ok := Result(msg)
	if !ok {
		return 9999
	}
	return r
}

// fleetBurstFind finds a message of type T in a login burst.
func fleetBurstFind[T proto.Message](t *testing.T, burst []proto.Message) T {
	t.Helper()
	msg, ok := Find[T](burst)
	if !ok {
		var zero T
		t.Fatalf("login burst without %T", zero)
	}
	return msg
}

// fleetNewAccount creates a fresh account and commander.
func fleetNewAccount(t *testing.T, env fleetEnv, nick string) (*Client, []proto.Message) {
	t.Helper()
	uid := fmt.Sprintf("qa-fleet-%d-%d", time.Now().UnixNano(), os.Getpid())
	c, burst, err := NewAccount(env.addr, uid, nick, 101171)
	if err != nil {
		t.Fatalf("new account: %v", err)
	}
	for _, msg := range burst {
		if r, ok := Result(msg); ok && r != 0 {
			t.Errorf("login burst: %s result %d", Name(msg), r)
		}
	}
	return c, burst
}

// fleetRelogin logs commander id in again (needs E2E_DB).
func fleetRelogin(t *testing.T, env fleetEnv, id uint32) (*Client, []proto.Message) {
	t.Helper()
	if env.db == "" {
		t.Skip("E2E_DB not set")
	}
	c, burst, err := LoginCommander(env.addr, env.db, id)
	if err != nil {
		t.Fatalf("login commander %d: %v", id, err)
	}
	return c, burst
}

// fleetShips maps ship id -> SHIPINFO from a login burst's SC_12001.
func fleetShips(burst []proto.Message) map[uint32]*protobuf.SHIPINFO {
	ships := map[uint32]*protobuf.SHIPINFO{}
	for _, msg := range burst {
		if list, ok := msg.(*protobuf.SC_12001); ok {
			for _, s := range list.GetShiplist() {
				ships[s.GetId()] = s
			}
		}
	}
	return ships
}

// fleetGroups is SC_12101's fleets by id.
func fleetGroups(burst []proto.Message) map[uint32]*protobuf.GROUPINFO_P12 {
	groups := map[uint32]*protobuf.GROUPINFO_P12{}
	if msg, ok := Find[*protobuf.SC_12101](burst); ok {
		for _, g := range msg.GetGroupList() {
			groups[g.GetId()] = g
		}
	}
	return groups
}

// fleetResources is SC_11003's resources by id.
func fleetResources(burst []proto.Message) map[uint32]uint32 {
	res := map[uint32]uint32{}
	if msg, ok := Find[*protobuf.SC_11003](burst); ok {
		for _, r := range msg.GetResourceList() {
			res[r.GetType()] = r.GetNum()
		}
	}
	return res
}

// fleetChapterInfo is the SC_13001 progress of a chapter, nil if absent.
func fleetChapterInfo(burst []proto.Message, id uint32) *protobuf.CHAPTERINFO {
	if msg, ok := Find[*protobuf.SC_13001](burst); ok {
		for _, ch := range msg.GetChapterList() {
			if ch.GetId() == id {
				return ch
			}
		}
	}
	return nil
}

// fleetMap is the client's view of an active sortie.
type fleetMap struct {
	t    *testing.T
	c    *Client
	info *protobuf.CURRENTCHAPTERINFO
	log  []string
	// results of the sortie
	battles   int
	drops     []*protobuf.DROPINFO
	expGained map[uint32]uint32
	newShips  []*protobuf.SHIPINFO
	refusals  []string
	bossDown  bool
	ambushes  int
	lastFinal *protobuf.SC_40004
}

func (m *fleetMap) logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	m.log = append(m.log, line)
	m.t.Log(line)
}

func (m *fleetMap) cell(row, column uint32) *protobuf.CHAPTERCELLINFO_P13 {
	for _, cell := range m.info.CellList {
		if cell.GetPos().GetRow() == row && cell.GetPos().GetColumn() == column {
			return cell
		}
	}
	return nil
}

func (m *fleetMap) merge(cells []*protobuf.CHAPTERCELLINFO_P13) {
	for _, upd := range cells {
		if cell := m.cell(upd.GetPos().GetRow(), upd.GetPos().GetColumn()); cell != nil {
			proto.Reset(cell)
			proto.Merge(cell, upd)
		} else {
			m.info.CellList = append(m.info.CellList, proto.CloneOf(upd))
		}
	}
}

func (m *fleetMap) group(id uint32) *protobuf.GROUPINCHAPTER_P13 {
	for _, g := range m.info.MainGroupList {
		if g.GetId() == id {
			return g
		}
	}
	return nil
}

func fleetIsEnemy(cell *protobuf.CHAPTERCELLINFO_P13) bool {
	if cell == nil || cell.GetItemFlag() == 1 {
		return false
	}
	switch cell.GetItemType() {
	case 4, 5, 6, 8:
		return true
	}
	return false
}

// targets are the active enemy cells, bosses first.
func (m *fleetMap) targets() []*protobuf.CHAPTERCELLINFO_P13 {
	var bosses, others []*protobuf.CHAPTERCELLINFO_P13
	for _, cell := range m.info.CellList {
		if !fleetIsEnemy(cell) {
			continue
		}
		if cell.GetItemType() == 8 {
			bosses = append(bosses, cell)
		} else {
			others = append(others, cell)
		}
	}
	return append(bosses, others...)
}

// fleetGrids are the walkable cells of each chapter (chapter_template grids:
// row, column, walkable, what it holds).
var fleetGrids map[string]struct {
	Grids [][]any `json:"grids"`
}

// reaches is whether group has a way to target that no enemy closes: the game
// doesn't offer a move without one, and the server refuses it.
func (m *fleetMap) reaches(groupID uint32, target *protobuf.CHAPTERCELLINFO_P13) bool {
	m.t.Helper()
	if fleetGrids == nil {
		fleetLoadJSON(m.t, "sharecfgdata/chapter_template.json", &fleetGrids)
	}
	type spot [2]uint32
	open := map[spot]bool{}
	for _, grid := range fleetGrids[fmt.Sprint(m.info.GetId())].Grids {
		if len(grid) < 3 || grid[2] != true && grid[2] != 1.0 {
			continue
		}
		row, _ := grid[0].(float64)
		column, _ := grid[1].(float64)
		open[spot{uint32(row), uint32(column)}] = !fleetIsEnemy(m.cell(uint32(row), uint32(column)))
	}
	goal := spot{target.GetPos().GetRow(), target.GetPos().GetColumn()}
	open[goal] = true
	from := m.group(groupID).GetPos()
	queue := []spot{{from.GetRow(), from.GetColumn()}}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if at == goal {
			return true
		}
		for _, next := range []spot{{at[0] - 1, at[1]}, {at[0] + 1, at[1]}, {at[0], at[1] - 1}, {at[0], at[1] + 1}} {
			if open[next] {
				open[next] = false
				queue = append(queue, next)
			}
		}
	}
	return false
}

func (m *fleetMap) cellStr(cell *protobuf.CHAPTERCELLINFO_P13) string {
	return fmt.Sprintf("(%d,%d) type=%d id=%d flag=%d", cell.GetPos().GetRow(), cell.GetPos().GetColumn(), cell.GetItemType(), cell.GetItemId(), cell.GetItemFlag())
}

// fleetSortie sends CS_13101 and returns the map (nil on a refusal) and the
// raw reply.
func fleetSortie(t *testing.T, c *Client, chapterID uint32, fleet *protobuf.FLEET_INFO, loop uint32) (*fleetMap, *protobuf.SC_13102) {
	t.Helper()
	req := &protobuf.CS_13101{Id: proto.Uint32(chapterID), Fleet: fleet, OperationItem: proto.Uint32(0), LoopFlag: proto.Uint32(loop)}
	reply, _ := fleetCall[*protobuf.SC_13102](t, c, req, 300*time.Millisecond)
	if reply.GetResult() != 0 {
		return nil, reply
	}
	return &fleetMap{t: t, c: c, info: proto.CloneOf(reply.GetCurrentChapter()), expGained: map[uint32]uint32{}}, reply
}

// fleetMainFleet is a FLEET_INFO with one team of ships (SelectFleet).
func fleetMainFleet(teamID uint32, ships []uint32) *protobuf.FLEET_INFO {
	return &protobuf.FLEET_INFO{Id: proto.Uint32(0), MainTeam: []*protobuf.TEAM_INFO{{Id: proto.Uint32(teamID), ShipList: ships}}}
}

// op sends CS_13103.
func (m *fleetMap) op(act, group, arg1, arg2 uint32) *protobuf.SC_13104 {
	m.t.Helper()
	req := &protobuf.CS_13103{Act: proto.Uint32(act), GroupId: proto.Uint32(group), ActArg_1: proto.Uint32(arg1), ActArg_2: proto.Uint32(arg2)}
	reply, _ := fleetCall[*protobuf.SC_13104](m.t, m.c, req, 100*time.Millisecond)
	if reply.GetResult() != 0 {
		m.refusals = append(m.refusals, fmt.Sprintf("op %d group %d args %d,%d -> %d", act, group, arg1, arg2, reply.GetResult()))
	}
	return reply
}

// moveTo moves group to a cell; it applies move_path and map_update.
func (m *fleetMap) moveTo(groupID uint32, row, column uint32) *protobuf.SC_13104 {
	reply := m.op(1, groupID, row, column)
	if reply.GetResult() != 0 {
		return reply
	}
	if path := reply.GetMovePath(); len(path) > 0 {
		last := path[len(path)-1]
		m.group(groupID).Pos = &protobuf.CHAPTERCELLPOS_P13{Row: proto.Uint32(last.GetRow()), Column: proto.Uint32(last.GetColumn())}
	}
	m.merge(reply.GetMapUpdate())
	return reply
}

// statistics are a battle's STATISTICSINFO for the group's ships, full hp,
// the first the MVP.
func (m *fleetMap) statistics(group *protobuf.GROUPINCHAPTER_P13, hp uint32) []*protobuf.STATISTICSINFO {
	var stats []*protobuf.STATISTICSINFO
	for i, ship := range group.GetShipList() {
		stats = append(stats, &protobuf.STATISTICSINFO{
			ShipId: proto.Uint32(ship.GetId()), DamageCause: proto.Uint32(uint32(1000 - i*100)), DamageCaused: proto.Uint32(10),
			HpRest: proto.Uint32(hp), MaxDamageOnce: proto.Uint32(100), ShipGearScore: proto.Uint32(100),
		})
	}
	return stats
}

// battle fights the enemy on the group's cell: CS_40001, CS_40003 with score,
// CS_13106. It returns SC_40004 (nil when refused).
func (m *fleetMap) battle(groupID uint32, score, hp uint32) *protobuf.SC_40004 {
	m.t.Helper()
	group := m.group(groupID)
	cell := m.cell(group.GetPos().GetRow(), group.GetPos().GetColumn())
	var ids []uint32
	for _, s := range group.GetShipList() {
		ids = append(ids, s.GetId())
	}
	begin, _ := fleetCall[*protobuf.SC_40002](m.t, m.c, &protobuf.CS_40001{System: proto.Uint32(1), ShipIdList: ids, Data: proto.Uint32(cell.GetItemId())}, 0)
	if begin.GetResult() != 0 {
		m.refusals = append(m.refusals, fmt.Sprintf("CS_40001 %s -> %d", m.cellStr(cell), begin.GetResult()))
		return nil
	}
	finish, pushes := fleetCall[*protobuf.SC_40004](m.t, m.c, &protobuf.CS_40003{
		System: proto.Uint32(1), Data: proto.Uint32(cell.GetItemId()), Key: proto.Uint32(begin.GetKey()), Score: proto.Uint32(score),
		Statistics: m.statistics(group, hp), TotalTime: proto.Uint32(60),
	}, 400*time.Millisecond)
	if finish.GetResult() != 0 {
		m.refusals = append(m.refusals, fmt.Sprintf("CS_40003 %s -> %d", m.cellStr(cell), finish.GetResult()))
		return finish
	}
	m.battles++
	m.lastFinal = finish
	m.drops = append(m.drops, finish.GetDropInfo()...)
	for _, e := range finish.GetShipExpList() {
		m.expGained[e.GetShipId()] += e.GetExp()
	}
	if ns, ok := Find[*protobuf.SC_12042](pushes); ok {
		m.newShips = append(m.newShips, ns.GetShipList()...)
	}
	win := score > 1
	m.logf("battle %s score %d: drops %s exp %d ships, mvp %d, pushes %v", m.cellStr(cell), score, fleetDrops(finish.GetDropInfo()), len(finish.GetShipExpList()), finish.GetMvp(), Names(pushes))
	// the client's own side (ChapterLevelData:writeBack)
	for _, stat := range m.statistics(group, hp) {
		for _, s := range group.ShipList {
			if s.GetId() == stat.GetShipId() {
				s.HpRant = proto.Uint32(stat.GetHpRest())
			}
		}
	}
	if win {
		if cell.GetItemType() == 8 {
			m.bossDown = true
		}
		if cell.GetItemType() == 5 {
			cell.ItemType = proto.Uint32(0)
			cell.ItemId = proto.Uint32(0)
			cell.ItemFlag = proto.Uint32(0)
		} else {
			cell.ItemFlag = proto.Uint32(1)
		}
	}
	after, _ := fleetAwait[*protobuf.SC_13105](m.t, m.c, &protobuf.CS_13106{Arg: proto.Uint32(0)}, 0)
	m.merge(after.GetMapUpdate())
	if len(after.GetMapUpdate()) > 0 {
		var names []string
		for _, cell := range after.GetMapUpdate() {
			names = append(names, m.cellStr(cell))
		}
		m.logf("  SC_13105 map_update: %s", strings.Join(names, "; "))
	}
	return finish
}

// clear plays the map with group until the boss is down (or maxBattles).
func (m *fleetMap) clear(groupID uint32, maxBattles int) {
	m.t.Helper()
	for m.battles < maxBattles && !m.bossDown {
		targets := m.targets()
		if len(targets) == 0 {
			m.logf("no enemy on the map after %d battles", m.battles)
			return
		}
		moved := false
		for _, target := range targets {
			if !m.reaches(groupID, target) {
				continue
			}
			reply := m.moveTo(groupID, target.GetPos().GetRow(), target.GetPos().GetColumn())
			if reply.GetResult() != 0 {
				continue
			}
			moved = true
			group := m.group(groupID)
			here := m.cell(group.GetPos().GetRow(), group.GetPos().GetColumn())
			if here != nil && here.GetItemType() == 5 && here.GetItemFlag() == 2 {
				m.ambushes++
				ans := m.op(4, groupID, 1, 0)
				m.merge(ans.GetMapUpdate())
				m.logf("ambush at %s, evade -> result %d, now %s", m.cellStr(here), ans.GetResult(), m.cellStr(m.cell(group.GetPos().GetRow(), group.GetPos().GetColumn())))
				here = m.cell(group.GetPos().GetRow(), group.GetPos().GetColumn())
			}
			if fleetIsEnemy(here) {
				if m.battle(groupID, 4, 10000) == nil {
					return
				}
			}
			break
		}
		if !moved {
			m.logf("no enemy reachable (refusals %v)", m.refusals)
			return
		}
	}
}

// fleetDrops formats drops.
func fleetDrops(drops []*protobuf.DROPINFO) string {
	var parts []string
	for _, d := range drops {
		parts = append(parts, fmt.Sprintf("%d:%d x%d", d.GetType(), d.GetId(), d.GetNumber()))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// fleetServerOption is an on/off option of one of the server's files, as the
// profile the server runs with leaves it (its own file when it has one).
func fleetServerOption(t *testing.T, file, key string) bool {
	t.Helper()
	var chosen struct {
		Profile string `json:"profile"`
	}
	path := "server/" + file
	if _, err := os.Stat("../../data/EN/server/profile.json"); err == nil {
		fleetLoadJSON(t, "server/profile.json", &chosen)
		if own := "server/profiles/" + chosen.Profile + "/" + file; chosen.Profile != "" {
			if _, err := os.Stat("../../data/EN/" + own); err == nil {
				path = own
			}
		}
	}
	var options map[string]json.RawMessage
	fleetLoadJSON(t, path, &options)
	return string(options["enabled"]) != "false" && string(options[key]) == "true"
}

// fleetEnhanceable is whether the dock's own enhancing takes a ship: the
// research and META ships grow through their own systems.
func fleetEnhanceable(t *testing.T) func(template uint32) bool {
	t.Helper()
	var blueprints, metas map[string]json.RawMessage
	fleetLoadJSON(t, "ShareCfg/ship_data_blueprint.json", &blueprints)
	fleetLoadJSON(t, "ShareCfg/ship_strengthen_meta.json", &metas)
	return func(template uint32) bool {
		_, blueprint := blueprints[fmt.Sprint(template/10)]
		_, meta := metas[fmt.Sprint(template/10)]
		return !blueprint && !meta
	}
}

// fleetReport collects a test's check lines; printed at the end with
// QA| prefixes to grep. A check that isn't met fails the test.
type fleetReport struct {
	t     *testing.T
	lines []string
}

func (r *fleetReport) check(flow, sent, expected, current string, ok bool) {
	status := "OK"
	if !ok {
		status = "FAIL"
	}
	line := fmt.Sprintf("QA| %s | %s | %s | %s | %s", flow, sent, expected, current, status)
	r.lines = append(r.lines, line)
	if !ok {
		r.t.Error(line)
		return
	}
	r.t.Log(line)
}

// limit records a check that could not be made: the copy lacks the ship, the
// item or the mission it needs. The battery counts these apart, by their
// NOT TESTED.
func (r *fleetReport) limit(flow, sent, expected, current string) {
	r.note(flow, sent, expected, current, "NOT TESTED")
}

// info records what the server answers where there is nothing to demand.
func (r *fleetReport) info(flow, sent, expected, current string) {
	r.note(flow, sent, expected, current, "INFO")
}

func (r *fleetReport) note(flow, sent, expected, current, status string) {
	line := fmt.Sprintf("QA| %s | %s | %s | %s | %s", flow, sent, expected, current, status)
	r.lines = append(r.lines, line)
	r.t.Log(line)
}
