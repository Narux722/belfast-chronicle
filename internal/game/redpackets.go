package game

// motor: the Lunar New Year red envelopes (activity type 64, RED_PACKETS):
// the Manjuu Resort of 2022 to 2026 (4218, 4665, 5188, 5779, 50416).
//
// What the client fixes [client: view/activity/backhills/springfestivaltown/
// redpacketlayer.lua and springfestival2026redpacketpage.lua;
// controller/command/activity/activityoperationcommand.lua (RED_PACKETS);
// model/vo/drop.lua (virtual_type 11)]:
//   - data1 is the envelopes to open, data2 the special ones left among them
//     (the page shows min(data1, data2) special and the rest ordinary), data3
//     the special ones there were (data3 - data2 opened ones play the stories
//     of config_client.story at 1, 5, 10 and 15), data1_list [envelopes of the
//     event, opened];
//   - CS_11202 cmd 1 opens one: the client takes one from data1, one from
//     data2 while it has any, adds one to data1_list[2] and shows award_list;
//   - a drop of a virtual_type 11 item (Red Envelope 60023 of 4218 ... 60027 of
//     50416) adds its count to the data1 of the activity of this type that runs:
//     the event's mini-games, log-in and colouring book give them.
//
// What the official server decides, from the EN wiki [wiki EN: Happy Lunar
// New Year 2022 to 2026, "Manjuu Resort"; medium]: "The first 15 envelopes are
// Special envelopes (SP) which contain 8 to 48 gems for a total of 300 gems and
// 888 coins. Subsequent envelopes contain random goods" (a random amount of
// coins and oil, a Wisdom Cube, a random T3 skill book, a Royal Gourmet, a
// random T2 retrofit blueprint); "Open 15 Red Envelopes to get <skin>", "Open
// 25 ... <skin>", "Duplicate skins reward 2000 coins instead". 25 is taken as
// the envelopes of the event (data1_list[1]). How the 300 gems and 888 coins
// split over the 15 and how much an ordinary one gives isn't said: the split
// here is a fixed one within the wiki's bounds, and the
// ordinary amounts are redPacketExtras's.

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	activityTypeRedPackets = 64 // ACTIVITY_TYPE_RED_PACKETS
	vitemTypeRedPacket     = 11
	redPacketSpecial       = 15   // "the first 15 envelopes are Special envelopes"
	redPacketTotal         = 25   // "Open 25 Red Envelopes"
	redPacketSkinCoins     = 2000 // "Duplicate skins reward 2000 coins instead"
)

var errNoRedPacket = refusal{"no red envelope to open", resultFailed}

// redPacketGems and redPacketCoins are what each special envelope holds: 8 to
// 48 gems, 300 in all, and 888 coins in all.
var (
	redPacketGems  = [redPacketSpecial]uint32{8, 8, 12, 12, 16, 16, 18, 20, 20, 22, 24, 28, 28, 20, 48}
	redPacketCoins = [redPacketSpecial]uint32{59, 59, 59, 59, 59, 59, 59, 59, 59, 59, 59, 59, 59, 59, 62}
)

// redPacketExtras are an ordinary envelope's "random amount of coins and oil".
//
// Inferred: the bounds, 200 to 1000 coins and 50 to 200 oil, and that both
// come together.
func redPacketExtras() []*protobuf.DROPINFO {
	return configDrops([][]uint32{
		{dropTypeResource, ResourceGold, 200 + rand.Uint32N(801)},
		{dropTypeResource, ResourceOil, 50 + rand.Uint32N(151)},
	})
}

// redPacketSkins are the skins of 15 and 25 envelopes opened, by activity
// [wiki EN, each year's page]: U-73's New Year's Chemistry 408052 (in 2022 the
// only one, with 25), Fu Shun's The Unbreakable Baozi Heist 501021, Wakatsuki's
// Blue Sparrow Heralding Spring 301882, Long Island's Bring On the Red
// Envelopes! 106015.
var redPacketSkins = map[uint32][2]uint32{
	4218:  {0, 408052},
	4665:  {408052, 501021},
	5188:  {501021, 301882},
	5779:  {501021, 301882},
	50416: {501021, 106015},
}

// redPacketGoods are the ordinary envelope's fixed goods [wiki EN]: a Wisdom
// Cube, a T3 skill book, a Royal Gourmet, a T2 retrofit blueprint.
var redPacketGoods = [][]uint32{
	{20001},
	{16003, 16013, 16023},
	{50005},
	{18002, 18012, 18022, 18032},
}

// redPacketItems are the virtual_type 11 items, by the activity they count
// for (link_id).
var redPacketItems = sync.OnceValue(func() map[uint32]uint32 {
	rows, err := gamedata.Table[struct {
		VirtualType uint32 `json:"virtual_type"`
		LinkID      uint32 `json:"link_id"`
	}]("item_virtual_data_statistics")
	items := map[uint32]uint32{}
	if err != nil {
		return items
	}
	for id, row := range rows {
		if row.VirtualType == vitemTypeRedPacket && row.LinkID != 0 {
			items[id] = row.LinkID
		}
	}
	return items
})

// redPacketStart sets a state nobody touched yet: every special envelope
// left and none opened.
func redPacketStart(state *db.CommanderActivity) {
	if state.Data3 == 0 {
		state.Data2, state.Data3 = redPacketSpecial, redPacketSpecial
	}
	if len(state.Data1List) < 2 {
		state.Data1List = db.IDList{redPacketTotal, 0}
	}
}

// redPacketInfo is the envelopes as the client reads them (it indexes
// data1_list[1] and [2] without a guard).
func redPacketInfo(state db.CommanderActivity, info *protobuf.ACTIVITYINFO) {
	redPacketStart(&state)
	info.Data2, info.Data3 = proto.Uint32(state.Data2), proto.Uint32(state.Data3)
	info.Data1List = state.Data1List
}

// addRedPackets adds an envelope drop to the data1 of the envelopes that run,
// whatever year it is of (runningOfType), or keeps it as a virtual item when
// none do: the next login with some gives it (convertMysteryItems).
func (tx *Tx) addRedPackets(item, count uint32, now time.Time) error {
	config, open := runningOfType(redPacketItems()[item], activityTypeRedPackets, now)
	if !open {
		return tx.AddVirtualItem(item, count)
	}
	state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
	if err != nil {
		return err
	}
	redPacketStart(&state)
	state.Data1 += count
	return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
}

// redPacketOperation is CS_11202 cmd 1: one envelope opened.
func (game *Game) redPacketOperation(client *connection.Client, config activityConfig, req *protobuf.CS_11202) error {
	ctx := context.Background()
	var drops []*protobuf.DROPINFO
	err := game.tx(ctx, client, func(tx *Tx) error {
		if req.GetCmd() != 1 {
			return errActivityUnhandled
		}
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, config)
		if err != nil {
			return err
		}
		redPacketStart(&state)
		if state.Data1 == 0 {
			return errNoRedPacket
		}
		state.Data1--
		if state.Data2 > 0 {
			opened := state.Data3 - state.Data2 // special ones opened before this
			state.Data2--
			drops = configDrops([][]uint32{
				{dropTypeResource, ResourceFreeGem, redPacketGems[min(opened, redPacketSpecial-1)]},
				{dropTypeResource, ResourceGold, redPacketCoins[min(opened, redPacketSpecial-1)]},
			})
		} else {
			goods := redPacketGoods[rand.IntN(len(redPacketGoods))]
			drops = configDrops([][]uint32{{dropTypeItem, goods[rand.IntN(len(goods))], 1}})
			drops = append(drops, redPacketExtras()...)
		}
		state.Data1List[1]++
		// the skins of 15 and 25 opened, 2000 coins for one the commander has
		if skins, ok := redPacketSkins[config.ID]; ok {
			var skin uint32
			switch state.Data1List[1] {
			case redPacketSpecial:
				skin = skins[0]
			case redPacketTotal:
				skin = skins[1]
			}
			if skin != 0 {
				owned, err := ownedSkins(tx.ctx, tx.Queries, tx.commanderID, time.Now())
				if err != nil {
					return err
				}
				if end, has := owned[skin]; has && end == 0 {
					drops = mergeDrop(drops, dropTypeResource, ResourceGold, redPacketSkinCoins)
				} else {
					drops = append(drops, configDrops([][]uint32{{dropTypeSkin, skin, 1}})...)
				}
			}
		}
		if err := tx.grantDrops(drops); err != nil {
			return err
		}
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if refused(err) {
		return game.refuseActivityOperation(client, req, config, true, err)
	}
	if err != nil {
		return err
	}
	return client.Send(&protobuf.SC_11203{Result: result(nil), AwardList: drops})
}
