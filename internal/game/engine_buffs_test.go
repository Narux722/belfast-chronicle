package game

// The buffs earned as a drop (type 24) stay in their activity, as the client
// adds them [client: model/vo/drop.lua AddItemCase [DROP_TYPE_BUFF]:
// ActivityBuff(act_id, id, now + max_time) if the activity did not end;
// model/vo/activity.lua reads them from ACTIVITYINFO.buff_list].

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Buffs_Save: claiming Atelier Yumia's buff 300201 (act_id 50065,
// max_time 0, the client's) with its activity open leaves it in 50065's
// buff_list in SC_11200; with the activity closed it is not saved.
func TestEngine_Buffs_Save(t *testing.T) {
	buff, ok := activityBuffTemplates()[300201]
	if !ok || buff.activity != 50065 || buff.maxTime != 0 {
		t.Fatalf("300201: %+v (ok %v), the client says act_id 50065 and max_time 0", buff, ok)
	}
	const act = 50065
	old, existed := activityConfigs[act]
	defer func() {
		if existed {
			activityConfigs[act] = old
		} else {
			delete(activityConfigs, act)
		}
	}()
	game := newGame(t)
	c := newTestCommander(t, game.DB, dayShop)
	claim := func() {
		inTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeBuff), Id: proto.Uint32(300201), Number: proto.Uint32(1)}})
		})
	}
	buffsOf := func() []*protobuf.BENEFITBUFF {
		reply, err := game.activityList(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range reply.GetActivityList() {
			if info.GetId() == act {
				return info.GetBuffList()
			}
		}
		return nil
	}

	// closed: the client does not add it, the server neither
	activityConfigs[act] = activityConfig{ID: act, Type: old.Type, Time: gamedata.Window{Start: time.Unix(1, 0), End: time.Unix(2, 0)}}
	claim()
	activityConfigs[act] = activityConfig{ID: act, Type: old.Type, ConfigID: old.ConfigID, Time: gamedata.Window{Always: true}}
	if got := buffsOf(); len(got) != 0 {
		t.Fatalf("with the activity closed %v was saved", got)
	}

	// open: it stays in its buff_list with now + max_time
	before := uint32(time.Now().Unix())
	claim()
	got := buffsOf()
	if len(got) != 1 || got[0].GetId() != 300201 || got[0].GetTimestamp() < before || got[0].GetTimestamp() > uint32(time.Now().Unix()) {
		t.Fatalf("50065's buff_list = %v, 300201 with the claim's moment was expected", got)
	}
}
