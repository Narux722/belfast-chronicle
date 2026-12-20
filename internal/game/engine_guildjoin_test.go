package game

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Guild_JoinPageHasOnlyStoredGuilds: without a build that says
// otherwise, the join page lists and finds the guilds of the database alone,
// and an application goes to them.
func TestEngine_Guild_JoinPageHasOnlyStoredGuilds(t *testing.T) {
	for _, name := range []string{"guildListExt", "guildSearchExt", "guildApplyExt"} {
		defer extDefaults[name]()()
	}
	stored := []*protobuf.GUILD_SIMPLE_INFO{{TechSeat: proto.Uint32(1)}}
	if list := guildListExt(stored, 29); len(list) != 1 || list[0] != stored[0] {
		t.Errorf("the list of the join page was changed: %d guilds", len(list))
	}
	if found := guildSearchExt(100001, "100001"); len(found) != 0 {
		t.Errorf("the search finds %d guilds that are not stored", len(found))
	}
	if handled, err := guildApplyExt(nil, nil, &protobuf.CS_60005{Id: proto.Uint32(100001)}); handled || err != nil {
		t.Errorf("an application was answered apart: %v, %v", handled, err)
	}
}

// TestEngine_Guild_AssaultShipsAreTheMembers: without a build that says
// otherwise, the assault ships are the commanders' alone.
func TestEngine_Guild_AssaultShipsAreTheMembers(t *testing.T) {
	for _, name := range []string{"guildAssaultFleetsExt", "guildSupportShipExt", "guildRecommendedExt", "guildRecommendExt"} {
		defer extDefaults[name]()()
	}
	if lent := guildAssaultFleetsExt(100001); len(lent) != 0 {
		t.Errorf("%d members that are no commanders lend ships", len(lent))
	}
	if guildSupportShipExt(100001, 1, 1) != nil {
		t.Error("a ship nobody has was lent")
	}
	if cells, err := guildRecommendedExt(context.Background(), nil, 100001); len(cells) != 0 || err != nil {
		t.Errorf("%d ships recommended apart (%v)", len(cells), err)
	}
	if handled, err := guildRecommendExt(nil, 100001, 1, 1, true); handled || err != nil {
		t.Errorf("a recommendation was answered apart: %v, %v", handled, err)
	}
}
