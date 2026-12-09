package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_CatInFleetOfChallenge: a cat that commands fleet 1 can also go
// in the Extreme Challenge fleet (102), because the client looks at the
// regular fleets and the challenge ones separately; before, the server
// refused it and the cat did not stay in the challenge fleet. Inside each
// set it stays in a single fleet, and removing it from 102 does not remove
// it from 1.
func TestEngine_CatInFleetOfChallenge(t *testing.T) {
	var template uint32
	for id := range meowfficerTemplates {
		template = id
		break
	}
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	var theCat uint32
	inTx(t, game, c.ID, func(tx *Tx) error {
		row, err := tx.CreateMeowfficer(tx.ctx, db.CreateMeowfficerParams{CommanderID: c.ID, TemplateID: template})
		theCat = row.ID
		return err
	})
	// the challenge screen saves its fleets before its cats
	for _, fleet := range []uint32{fleetChallenge, fleetChallengeSubmarine} {
		client := fakeClient(c.ID)
		if err := game.handleUpdateFleet(client, &protobuf.CS_12102{Id: proto.Uint32(fleet)}); err != nil {
			t.Fatal(err)
		}
		if r := firstOne[*protobuf.SC_12103](t, client, 12103).GetResult(); r != 0 {
			t.Fatalf("fleet %d: SC_12103 result %d", fleet, r)
		}
	}
	equip := func(fleet, id uint32) uint32 {
		t.Helper()
		client := fakeClient(c.ID)
		req := &protobuf.CS_25006{Groupid: proto.Uint32(fleet), Pos: proto.Uint32(1), Commanderid: proto.Uint32(id)}
		if err := game.handleEquipMeowfficer(client, req); err != nil {
			t.Fatal(err)
		}
		return firstOne[*protobuf.SC_25007](t, client, 25007).GetResult()
	}
	withCat := func() map[uint32]bool {
		t.Helper()
		list, err := fleetList(context.Background(), game.DB.Queries, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		with := map[uint32]bool{}
		for _, group := range list.GetGroupList() {
			for _, cat := range group.GetCommanders() {
				if cat.GetId() == theCat {
					with[group.GetId()] = true
				}
			}
		}
		return with
	}
	if r := equip(fleetRegular, theCat); r != 0 {
		t.Fatalf("the cat in fleet 1: result %d", r)
	}
	if r := equip(fleetChallenge, theCat); r != 0 {
		t.Errorf("fleet 1's cat in the challenge fleet: result %d", r)
	}
	if r := equip(2, theCat); r == 0 {
		t.Error("the same cat stayed in fleets 1 and 2")
	}
	if r := equip(fleetChallengeSubmarine, theCat); r == 0 {
		t.Error("the same cat stayed in both challenge fleets")
	}
	if with := withCat(); !with[fleetRegular] || !with[fleetChallenge] || len(with) != 2 {
		t.Errorf("SC_12101 has the cat in fleets %v, expected 1 and 102", with)
	}
	if r := equip(fleetChallenge, 0); r != 0 {
		t.Fatalf("removing the cat from the challenge fleet: result %d", r)
	}
	if with := withCat(); !with[fleetRegular] || len(with) != 1 {
		t.Errorf("after removing it from 102, SC_12101 has it in %v; only 1 was expected", with)
	}
}
