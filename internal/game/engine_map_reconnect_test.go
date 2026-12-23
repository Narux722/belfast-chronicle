package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Map_SettledAtLogin: a battle whose result the client never asked
// for (the connection dropped as it left the battle) brings its wave and the
// boss as the sortie is loaded at login; a second login changes nothing.
func TestEngine_Map_SettledAtLogin(t *testing.T) {
	official(t)
	ctx := context.Background()
	game := newGame(t)
	cmd := newTestCommander(t, game.DB, time.Now()).ID
	session := stageLaidOut(t, 102, false) // 1-2: two waves of one enemy, then the boss
	for battle := range 2 {
		var enemy *protobuf.CHAPTERCELLINFO_P13
		for _, fleet := range session.fleetsOnMap() {
			if isFleetCell(fleet) {
				enemy = fleet
			}
		}
		if enemy == nil {
			t.Fatalf("no enemy on the map after %d battles", battle)
		}
		// won, and nothing else: what SC_13105 brings is still to come
		enemy.ItemFlag = proto.Uint32(cellFlagDisabled)
		session.info.KillCount = proto.Uint32(session.info.GetKillCount() + 1)
		session.setMarker(markBattles, session.mapFleetBattles()+1)
		if err := session.save(ctx, game.DB.Queries, cmd); err != nil {
			t.Fatal(err)
		}
		told, err := currentChapter(ctx, game.DB.Queries, cmd)
		if err != nil {
			t.Fatal(err)
		}
		again, err := currentChapter(ctx, game.DB.Queries, cmd)
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(told, again) {
			t.Errorf("after %d battles a second login tells another map", battle+1)
		}
		if session, err = loadChapter(ctx, game.DB.Queries, cmd); err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(told.GetCurrentChapter(), session.info) {
			t.Errorf("after %d battles the login tells one map and the server keeps another", battle+1)
		}
		_, boss := session.bossCell()
		if want := battle == 1; boss != want {
			t.Errorf("after %d battles the boss is on the map: %v", battle+1, boss)
		}
	}
}
