//go:build !core

package game

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_ShopRotation_RepeatedOneAtATime (a play report: "no extra
// packages should appear if you did not claim the previous one"): with
// dedupe, the rotation's gem packs with the same box and the same price
// (r07: a Limited Build Supplies per event) are sold one at a time. The game
// only sees the first one not sold out: the ones behind are reported bought
// up to their limit. Without dedupe all are seen.
func TestLocal_ShopRotation_RepeatedOneAtATime(t *testing.T) {
	base := shopSchemeConfig{Enabled: true, RotationOnly: true, Permanent: true, NoCountdown: true}
	without, err := buildShopScheme(base, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(without.queues) != 0 {
		t.Errorf("without dedupe there are %d queues", len(without.queues))
	}
	base.Dedupe = true
	state, err := buildShopScheme(base, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// the active rotation's longest queue (r07: the Limited Build Supplies)
	var queue []uint32
	for _, q := range state.queues {
		if len(q) > len(queue) {
			queue = q
		}
	}
	if len(queue) < 2 {
		t.Fatalf("no queue of repeated packs: %v", state.queues)
	}
	// a short rotation (r16) repeats its packs twice at most: the third in line,
	// which has to wait for two, is then a pack of another queue
	if len(queue) == 2 {
		i := slices.IndexFunc(state.queues, func(q []uint32) bool { return !slices.Contains(q, queue[0]) })
		if i < 0 {
			t.Fatalf("no third pack to wait: %v", state.queues)
		}
		queue = append(slices.Clone(queue), state.queues[i][0])
		state.queues = [][]uint32{queue}
	}
	reported := func(reply *protobuf.SC_16105) map[uint32]uint32 {
		m := map[uint32]uint32{}
		for _, info := range reply.GetNormalList() {
			m[info.GetShopId()] = info.GetPayCount()
		}
		return m
	}
	// nothing bought: the first is seen, the others show as sold out
	reply := &protobuf.SC_16105{}
	queuedSoldOut(state, reply)
	m := reported(reply)
	if _, ok := m[queue[0]]; ok {
		t.Errorf("the first (%d) shows as bought: %d", queue[0], m[queue[0]])
	}
	for _, id := range queue[1:] {
		if m[id] != shopTemplate[id].times || m[id] == 0 {
			t.Errorf("%d waiting shows %d purchases (limit %d)", id, m[id], shopTemplate[id].times)
		}
	}
	// the first bought up to its limit: the second is seen
	limit := shopTemplate[queue[0]].times
	reply = &protobuf.SC_16105{NormalList: []*protobuf.SHOPINFO{{ShopId: proto.Uint32(queue[0]), PayCount: proto.Uint32(limit)}}}
	queuedSoldOut(state, reply)
	m = reported(reply)
	if m[queue[0]] != limit {
		t.Errorf("the first's real purchases changed: %d", m[queue[0]])
	}
	if _, ok := m[queue[1]]; ok {
		t.Errorf("with the first bought, the second (%d) is still waiting", queue[1])
	}
	for _, id := range queue[2:] {
		if m[id] != shopTemplate[id].times {
			t.Errorf("%d should still be waiting", id)
		}
	}
}

// TestLocal_ShopRotation_Hidden: the hide packs (the Lv. Pack (Old),
// 60001-60004) are not sold even if they are of the rotation's period.
func TestLocal_ShopRotation_Hidden(t *testing.T) {
	config := shopSchemeConfig{Enabled: true, RotationOnly: true, Permanent: true, NoCountdown: true, Hide: []uint32{60001, 60002, 60003, 60004}}
	state, err := buildShopScheme(config, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range config.Hide {
		if slices.Contains(state.gift, id) {
			t.Errorf("%d is still on sale", id)
		}
	}
}
