package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// islandTechsGivingNothing are the technologies without a row in
// island_tech_awards.json, and why.
var islandTechsGivingNothing = map[uint32]string{
	100001:           "the story task that asks for it (10001141) gives the permit",
	islandTechEvents: "the day has an event once it is researched",
}

// islandAbilitiesNotGiven are the abilities nothing gives, by why. The first
// two groups can't be missed; the last is what no table, no script of the client
// and no wiki explains.
var islandAbilitiesNotGiven = map[string][]uint32{
	"of a slot, recipe or request there from the start": {
		12, 91001, 91002, 91003, 91004, 91005, 91006, 91007, 91008, 91009, 91101, 91102, 91103, 91104, 91201, 91202,
		92001, 92002, 92003, 92004, 92011, 92012, 92013, 92014,
		99031, 99041, 99061, 99071, 99081, 99091, 99201, 99203, 99205, 99207, 99211,
		3101001, 3101013, 3101015, 3101016, 3101018, 3401001, 3401002, 3402001, 3502001, 3601001, 3602001, 3603001, 3604001,
		3701001, 3701008, 3701014, 3701019, 3901001, 3901002,
	},
	"of a set meal, which its dishes open (setMealUnlocked)": {
		3601101, 3601102, 3602101, 3602102, 3602103, 3603101, 3603102, 3603103, 3604101, 3604102, 3901101, 3901102, 3901103,
	},
	"of a technology or a recipe the client no longer has":              {3604003, 37120002, 37530201, 37610103},
	"a notice: the pearl trade opens with its task (handleIslandTrade)": {50},
	"of an event's systems":                          {36, 37, 38, 39},
	"the fifth common request: four at most (BWIKI)": {16},
	"no source": {
		12001, 13001, 16001, 16002, 16003, 21003, 21004, 28001, 33001, 34001, 35001, 36001, 38001, 38002, 39001, 39002, 40001, 40002,
	},
}

// islandAbilityAskers are the abilities the island asks for somewhere, with
// where, from the client's tables.
func islandAbilityAskers(t *testing.T) map[uint32]string {
	t.Helper()
	askers := map[uint32]string{}
	ask := func(id uint32, format string, args ...any) {
		if id != 0 {
			askers[id] = fmt.Sprintf(format, args...)
		}
	}
	of := map[[2]uint32]uint32{}
	for id, ability := range productionAbilities {
		of[[2]uint32{ability.Type, ability.Effect}] = id
	}
	for id, formula := range productionFormulas {
		if formula.UnlockType > 0 && id < 7000000 { // from there on, the technologies' own, three of them of ones the client no longer has
			ask(uint32(formula.UnlockType), "formula %d", id)
		}
	}
	for id, slot := range productionSlots {
		if slot.UnlockType != 0 {
			ask(of[[2]uint32{islandAbilitySlot, id}], "slot %d", id)
		}
	}
	for id, animal := range productionAnimals {
		ask(animal.Unlock, "animal %d", id)
	}
	for id, place := range islandPlaces {
		if place.UnlockType != 0 {
			ask(of[[2]uint32{islandAbilityPlace, id}], "site %d", id)
		}
	}
	for id := range islandMaps {
		ask(of[[2]uint32{islandAbilityMap, id}], "scene %d", id)
	}
	for id, restaurant := range islandRestaurants {
		ask(restaurant.AbilityID, "restaurant %d", id)
	}
	for id, assistant := range islandAssistants {
		ask(assistant.UnlockType, "assistant post %d", id)
	}
	for id, gather := range productionGathers {
		ask(gather.AbilityID, "wild resource %d", id)
	}
	for id := range islandFishRods {
		ask(of[[2]uint32{islandAbilityFishingRod, id}], "fishing rod %d", id)
	}
	for id := range islandOrderSlots {
		ask(of[[2]uint32{islandAbilityOrderSlot, id}], "request slot %d", id)
	}
	for id, task := range islandTasks {
		var conditions [][]json.RawMessage
		if json.Unmarshal(task.UnlockCondition, &conditions) != nil {
			continue
		}
		for _, condition := range conditions {
			var kind, ability uint32
			if len(condition) >= 2 && json.Unmarshal(condition[0], &kind) == nil && kind == 3 && json.Unmarshal(condition[1], &ability) == nil {
				ask(ability, "task %d", id)
			}
		}
	}
	for _, table := range []string{"island_shop_goods", "island_shop_normal_template", "island_main_btns"} {
		var rows map[uint32]struct {
			Unlock  json.RawMessage `json:"unlock"`
			Ability uint32          `json:"ability_id"`
		}
		if err := gamedata.Load(table, &rows)(); err != nil {
			t.Fatal(err)
		}
		for id, row := range rows {
			ask(row.Ability, "%s %d", table, id)
			var unlock []uint32
			_ = json.Unmarshal(row.Unlock, &unlock)
			for _, ability := range unlock {
				ask(ability, "%s %d", table, id)
			}
		}
	}
	return askers
}

// TestEngine_Island_AbilitySources: every ability of the island's table has
// where to come from (the start, a technology, a technology's own opening, a
// restaurant's rank, the Fish Book, a task) or why it hasn't, and none of the
// ones something asks for is left without a source.
func TestEngine_Island_AbilitySources(t *testing.T) {
	official(t)
	from := map[uint32][]string{}
	add := func(id uint32, format string, args ...any) { from[id] = append(from[id], fmt.Sprintf(format, args...)) }
	for _, id := range islandStart.abilities {
		add(id, "the start")
	}
	for tech, awards := range productionTechAwards {
		for _, award := range awards {
			if award[0] == dropTypeIslandAbility {
				add(award[1], "technology %d", tech)
			}
		}
	}
	for tech, config := range productionTechs {
		add(uint32(productionFormulas[config.FormulaID].UnlockType), "opening technology %d", tech)
	}
	for _, rank := range islandManageRanks {
		for _, unlock := range rank.AssistantUnlock {
			if len(unlock) >= 2 && unlock[1] != 0 {
				add(unlock[1], "restaurant %d's rank", unlock[0])
			}
		}
	}
	var guide map[uint32]struct {
		Award json.RawMessage `json:"award_unlock"`
	}
	if err := gamedata.Load("island_illustrated_guide", &guide)(); err != nil {
		t.Fatal(err)
	}
	for id, row := range guide {
		var drops [][]uint32
		_ = json.Unmarshal(row.Award, &drops)
		for _, drop := range drops {
			if len(drop) >= 2 && drop[0] == dropTypeIslandAbility {
				add(drop[1], "the book's %d", id)
			}
		}
	}
	reasons := map[uint32]string{}
	for why, ids := range islandAbilitiesNotGiven {
		for _, id := range ids {
			if islandAbilities[id].Type == 0 {
				t.Errorf("ability %d (%s) isn't in the table", id, why)
			}
			reasons[id] = why
		}
	}
	for _, id := range sortedKeys(islandAbilities) {
		switch why := reasons[id]; {
		case len(from[id]) == 0 && why == "":
			t.Errorf("ability %d (type %d, %d) comes from nowhere", id, islandAbilities[id].Type, islandAbilities[id].Effect)
		case len(from[id]) > 0 && why != "":
			t.Errorf("ability %d comes from %v and is listed as not given: %s", id, from[id], why)
		case len(from[id]) > 1:
			t.Errorf("ability %d comes from %v", id, from[id])
		}
	}
	askers := islandAbilityAskers(t)
	if len(askers) < 260 {
		t.Fatalf("only %d abilities are asked for", len(askers))
	}
	for _, id := range sortedKeys(askers) {
		if len(from[id]) == 0 && reasons[id] != "the fifth common request: four at most (BWIKI)" && islandAbilities[id].Effect != 101 {
			t.Errorf("%s asks for ability %d, which nothing gives (%s)", askers[id], id, reasons[id])
		}
	}
}

// TestEngine_Island_TechAwards: every technology gives something or has why it
// doesn't, and what they give exists.
func TestEngine_Island_TechAwards(t *testing.T) {
	for _, id := range sortedKeys(productionTechs) {
		awards, why := productionTechAwards[id], islandTechsGivingNothing[id]
		if (len(awards) == 0) != (why != "") {
			t.Errorf("technology %d gives %v (%q)", id, awards, why)
		}
		if !productionTechs[id].once() {
			t.Errorf("technology %d can be researched again: what it gives then has to be looked at", id)
		}
		for _, award := range awards {
			switch award[0] {
			case dropTypeIslandAbility:
				if islandAbilities[award[1]].Type == 0 {
					t.Errorf("technology %d gives ability %d, which isn't in the table", id, award[1])
				}
			case dropTypeIslandInvitation:
				if _, ok := islandShipConfigs[award[1]]; !ok {
					t.Errorf("technology %d invites %d, who isn't in the table", id, award[1])
				}
			default:
				t.Errorf("technology %d gives %v", id, award)
			}
		}
	}
	// the technology an item's production says it needs is the one that gives
	// its recipe
	recipes := map[uint32][]uint32{}
	for id, formula := range productionFormulas {
		for _, product := range productionPairs(formula.CommissionProduct) {
			recipes[product[0]] = append(recipes[product[0]], id)
		}
	}
	agree := 0
	for _, id := range sortedKeys(islandOrderItems) {
		tech := islandOrderItems[id].TechID
		if len(recipes[id]) != 1 || productionTechs[tech].FormulaID == 0 || id == 3009 || id == 3017 { // Apple Pie and Apple Juice name another's
			continue
		}
		ability := productionFormulas[recipes[id][0]].UnlockType
		if ability <= 0 {
			continue // there from the start, or with its animal or its slot
		}
		agree++
		if !slices.Contains(productionTechAwards[tech], [3]uint32{dropTypeIslandAbility, uint32(ability), 1}) {
			t.Errorf("item %d says technology %d, which doesn't give its recipe (%d)", id, tech, ability)
		}
	}
	if agree < 60 {
		t.Errorf("only %d items name their technology", agree)
	}
	for id := range productionTechAwards {
		if _, ok := productionTechs[id]; !ok {
			t.Errorf("a row for %d, which isn't a technology", id)
		}
	}
}

// researchIslandTech collects a technology just researched, as the client does
// from its page (CS_21505), and is the reply.
func researchIslandTech(t *testing.T, game *Game, commander, tech uint32) (*protobuf.SC_21506, []sentOne) {
	t.Helper()
	const slot = 70201
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		build := state.building(productionPlaceTechnoloy)
		build.AwardList = append(build.AwardList, &protobuf.PB_ISLAND_APPOINT_AREA_AWARD{
			Id: proto.Uint32(slot), FormulaId: proto.Uint32(productionTechs[tech].FormulaID), ShipId: proto.Uint32(islandNpcShipID), Exp: proto.Uint32(0), MainNum: proto.Uint32(0), OtherNum: proto.Uint32(0),
			FormulaDropList: []*protobuf.PB_FORMULA_DROP_INFO{{Id: proto.Uint32(1), Num: proto.Uint32(1)}},
		})
		return nil
	})
	client := fakeClient(commander)
	if err := game.handleIslandDelegationAward(client, &protobuf.CS_21505{BuildId: proto.Uint32(productionPlaceTechnoloy), AreaId: proto.Uint32(slot), Type: proto.Uint32(2)}); err != nil {
		t.Fatal(err)
	}
	reply := firstOne[*protobuf.SC_21506](t, client, 21506)
	if reply.GetResult() != 0 {
		t.Fatalf("technology %d: result %d", tech, reply.GetResult())
	}
	return reply, sentPackets(t, client)
}

// TestEngine_Island_TechOpens: what a technology opens comes with it: the
// abilities in the reply, from which the client opens what they are for, and
// before it the site and the requests, which it only learns from pushes.
func TestEngine_Island_TechOpens(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	read := func(check func(state *islandState)) {
		t.Helper()
		state, err := readIsland(context.Background(), game.DB.Queries, commander)
		if err != nil || state == nil {
			t.Fatal(state, err)
		}
		check(state)
	}
	inTx(t, game, commander, func(tx *Tx) error { _, err := tx.ownIslandOrders(serverNow()); return err })
	read(func(state *islandState) {
		if state.building(602) != nil || state.restaurant(602) != nil || state.orderSlot(102) != nil {
			t.Error("a new island has what its technologies open")
		}
		if state.restaurant(601) == nil || state.restaurant(901) == nil || !state.hasIslandAbility(islandAbilityOrderSlot, 301) {
			t.Error("a new island is without its first restaurants or its first transport job slot")
		}
	})
	pushed := func(sent []sentOne, id int) (found proto.Message) {
		for _, one := range sent {
			if one.ID == 21506 {
				break
			}
			if one.ID == id {
				found = one.Msg
			}
		}
		return found
	}
	for _, c := range []struct {
		tech  uint32
		gives []uint32
		push  int
		check func(state *islandState) bool
	}{
		{520001, []uint32{2009, 17004}, 21519, func(s *islandState) bool { return s.building(602) != nil && s.restaurant(602) != nil }},
		{110101, []uint32{13}, 21407, func(s *islandState) bool { return s.orderSlot(102) != nil }},
		{310301, []uint32{91010, 91011, 91012}, 0, func(s *islandState) bool {
			return slices.ContainsFunc(s.building(101).HandList, func(area *protobuf.PB_ISLAND_HAND_AREA) bool { return area.GetId() == 1012 })
		}},
		{310101, []uint32{99001}, 0, func(s *islandState) bool { return appointArea(s.building(101), 9001) != nil }},
		{430301, []uint32{99032}, 0, func(s *islandState) bool { return appointArea(s.building(102), 9032) != nil }},
		{430302, []uint32{15003, 15004}, 0, func(s *islandState) bool {
			return slices.Contains(appointArea(s.building(102), 9032).PartList, 3) && slices.Contains(appointArea(s.building(102), 9032).PartList, 4)
		}},
		{460001, []uint32{41001}, 0, func(s *islandState) bool { return s.private().FishSys.GetFishRod() == 2 }},
		{500212, []uint32{3101002}, 0, func(s *islandState) bool { return s.formulaUnlocked(101002) }},
		{120001, []uint32{10517}, 0, func(s *islandState) bool { return slices.Contains(s.public().ShipSys.InviteList, 10517) }},
		{islandTechEvents, nil, 21422, func(s *islandState) bool { return s.public().TradeSys.GetTodayEvent() != 0 }},
	} {
		reply, sent := researchIslandTech(t, game, commander, c.tech)
		var gives []uint32
		for _, drop := range reply.DropList {
			gives = append(gives, drop.GetId())
		}
		if !slices.Equal(gives, c.gives) {
			t.Errorf("technology %d gives %v, want %v", c.tech, gives, c.gives)
		}
		if c.push != 0 {
			if push := pushed(sent, c.push); push == nil {
				t.Errorf("technology %d: no SC_%d before the reply", c.tech, c.push)
			} else if event, ok := push.(*protobuf.SC_21422); ok && (event.GetType() != 2 || event.GetTodayEvent() == 0) {
				t.Errorf("technology %d: %v, want the day's event as an unlock", c.tech, event)
			}
		}
		read(func(state *islandState) {
			if !c.check(state) {
				t.Errorf("technology %d didn't open what it gives", c.tech)
			}
		})
	}
}

// TestEngine_Island_TechsOfBefore: an island whose technologies were researched
// before they gave anything gets it all when it is read, once, and no permit for
// a character who already came.
func TestEngine_Island_TechsOfBefore(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.island()
		if err != nil {
			return err
		}
		for id := range productionTechs {
			state.public().Tech.FinishList = append(state.public().Tech.FinishList, id)
		}
		state.public().ShipSys.ShipList = append(state.public().ShipSys.ShipList, newIslandShip(10517, islandShipConfigs[10517], now))
		return nil
	})
	for range 2 {
		inTx(t, game, commander, func(tx *Tx) error {
			state, err := tx.ownIslandOrders(now)
			if err != nil {
				return err
			}
			have := map[uint32]int{}
			for _, id := range state.public().AbilityList {
				have[id]++
			}
			for tech, awards := range productionTechAwards {
				for _, award := range awards {
					if award[0] == dropTypeIslandAbility && have[award[1]] != 1 {
						t.Errorf("technology %d: ability %d is there %d times", tech, award[1], have[award[1]])
					}
				}
			}
			if invited := slices.Sorted(slices.Values(state.public().ShipSys.InviteList)); !slices.Equal(invited, []uint32{20403, 30311, 40303, 50204, 50205, 70104}) {
				t.Errorf("invited %v", invited)
			}
			for id, slot := range productionSlots {
				build := state.building(slot.Place)
				switch slot.Type {
				case productionSlotHand:
					if !slices.ContainsFunc(build.GetHandList(), func(area *protobuf.PB_ISLAND_HAND_AREA) bool { return area.GetId() == id }) {
						t.Errorf("field %d isn't open", id)
					}
				case productionSlotDelegation, productionSlotRanch:
					if appointArea(build, id) == nil {
						t.Errorf("slot %d isn't open", id)
					}
				}
			}
			for id, animal := range productionAnimals {
				if animal.Unlock != 0 && !slices.Contains(appointArea(state.building(102), animal.SlotID).PartList, id) {
					t.Errorf("animal %d isn't on the ranch", id)
				}
			}
			if len(state.public().TradeSys.TradeList) != len(islandRestaurants) || state.private().FishSys.GetFishRod() != 3 {
				t.Errorf("%d restaurants, rod %d", len(state.public().TradeSys.TradeList), state.private().FishSys.GetFishRod())
			}
			return nil
		})
	}
}

// TestEngine_Island_EventsNeedTheirTech: a day begins without a business event
// until the island researched them, and the restaurants' openings start over all
// the same; an island that had them from before keeps them.
func TestEngine_Island_EventsNeedTheirTech(t *testing.T) {
	official(t)
	game := newGame(t)
	commander := newTestCommander(t, game.DB, time.Now()).ID
	now := serverNow()
	inTx(t, game, commander, func(tx *Tx) error {
		state, err := tx.ownIslandOrders(now)
		if err != nil {
			return err
		}
		had := islandOrderExtra{EventDay: startOfDay(now).AddDate(0, 0, -1).Unix()}
		if push, err := state.restaurantsUpdate(&had, now, true); err != nil || push.GetType() != 1 || push.GetTodayEvent() == 0 {
			t.Errorf("an island that had them: %v, %v", push, err)
		}
		extra := islandOrderExtra{}
		push, err := state.restaurantsUpdate(&extra, now, true)
		if err != nil {
			return err
		}
		if push.GetType() != 1 || push.GetTodayEvent() != 0 || push.GetTodayTrade() != 0 {
			t.Errorf("without the technology: %v", push)
		}
		state.public().Tech.FinishList = append(state.public().Tech.FinishList, islandTechEvents)
		if push, err = state.restaurantsUpdate(&extra, now, false); err != nil {
			return err
		}
		if push.GetType() != 2 || push.GetTodayEvent() == 0 {
			t.Errorf("with the technology: %v", push)
		}
		return nil
	})
}

// TestEngine_Island_TransportEfficiency: the time of the job in the EN wiki's
// picture of the transport jobs, with two of the three technologies.
func TestEngine_Island_TransportEfficiency(t *testing.T) {
	cost := []*protobuf.PB_ISLAND_ITEM{
		{Id: proto.Uint32(2802), Num: proto.Uint32(8)}, {Id: proto.Uint32(2011), Num: proto.Uint32(17)}, {Id: proto.Uint32(2702), Num: proto.Uint32(3)},
	}
	state := newIsland(1, 0)
	if got := state.shipLoadTime(cost); got != 4698 {
		t.Errorf("without technologies: %d s, want 4698", got)
	}
	state.gainAbility(25001)
	state.gainAbility(25002)
	if got := state.shipLoadTime(cost); got != 1*3600+10*60+28 {
		t.Errorf("with two: %d s, want 1:10:28", got)
	}
}

// TestEngine_Island_HiveOpensInSight: a beehive a technology opens in the scene
// the commander is on shows at once.
func TestEngine_Island_HiveOpensInSight(t *testing.T) {
	state := newIsland(1, 0)
	islandStartingSites(state)
	drops := []*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeIslandAbility), Id: proto.Uint32(32001), Number: proto.Uint32(1)}}
	state.gainAbility(32001)
	if got := state.openedGathers(drops, 1001, 1); len(got) != 1 || got[0].GetId() != 5 || got[0].GetPushType() != wildPushAdd {
		t.Errorf("on the farm: %v", got)
	}
	if got := state.openedGathers(drops, 1004, 1); len(got) != 0 {
		t.Errorf("on the plains: %v", got)
	}
}
