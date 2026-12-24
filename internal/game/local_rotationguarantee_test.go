//go:build !core

package game

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Rotation_UltraRareGuarantee: every limited construction of the rotations
// with an ultra rare ship at a better rate gives a copy of her every 200 builds, four at
// most (ship_data_create_exchange). Musashi's had no row, and nobody saw the count.
func TestLocal_Rotation_UltraRareGuarantee(t *testing.T) {
	banners := 0
	for _, id := range rotationIDs(t) {
		_, rotation := rotationEntry(t, id)
		for _, event := range rotation.Events {
			for _, activity := range event.Activities {
				if !isActivityBuild(activityConfigs[activity].Type) {
					continue
				}
				var client struct {
					Rates []string `json:"rate_tip"`
				}
				_ = json.Unmarshal(activityClients()[activity], &client)
				for _, line := range client.Rates {
					if !strings.HasPrefix(line, "<color=#ff5e39>") || !strings.Contains(line, "up!") {
						continue
					}
					banners++
					if row := activityBuildExchanges()[activity]; row.Request != 200 || row.Available != 4 || len(row.Ships) == 0 {
						t.Errorf("%s: the banner %d of %s: %+v", id, activity, line, row)
					}
				}
			}
		}
	}
	if banners < 15 {
		t.Errorf("only %d banners with an ultra rare ship", banners)
	}
}

// TestLocal_Rotation_GuaranteeCountsTheBuildsOfBefore: who had built in Musashi's banner
// (4527, r03) before it had its guarantee gets the copies those builds were worth.
func TestLocal_Rotation_GuaranteeCountsTheBuildsOfBefore(t *testing.T) {
	const banner, musashi = 4527, 305101
	openRotation(t, "r03")
	game := newGame(t)
	c := newTestCommander(t, game.DB, time.Now())
	if err := game.DB.SaveActivity(t.Context(), db.SaveActivityParams{CommanderID: c.ID, ActivityID: banner, Data1: 430}); err != nil {
		t.Fatal(err)
	}
	claim := func() *protobuf.SC_11203 {
		t.Helper()
		return operate(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(banner), Cmd: proto.Uint32(2)})
	}
	for n := range 2 {
		reply := claim()
		if reply.GetResult() != 0 || len(reply.GetAwardList()) != 1 || reply.GetAwardList()[0].GetId() != musashi {
			t.Errorf("copy %d with 430 builds: result %d, %v", n+1, reply.GetResult(), reply.GetAwardList())
		}
	}
	if claim().GetResult() == 0 {
		t.Error("430 builds give a third copy")
	}
}
