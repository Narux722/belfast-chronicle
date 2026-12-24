package game

// motor: the final reward of a mini-game hub never hands out equipment the
// client can't hold. Upstream gives
// a hub's reward_display as its final reward (CMD_ULTIMATE: "the reward id
// itself names nothing the client has; a guess"). In 11 hubs (activities
// 431, 486, 909, 4255, 4417, 4682, 5202, 5355, 5564, 5803, 50443) that is
// the placeholder [3, 2, 1]: equipment 2, the prologue's "Suffolk (Bullseye
// type)", which has an equip_data_statistics row but no equip_data_template
// one in the 9.3.397 client. The client's AwardInfoLayer and the depot
// (StoreHouseScene → updateEquipment: getConfig("level") - 1) then fail on
// a nil and the game froze, and the depot and the disassembly lists stopped
// drawing. The official final reward (reward: 901605…, a server table the client
// doesn't have) is in server/minigame_stage_drops.json for the ones known; a hub
// left with the placeholder refuses the claim (miniGameFinal).

// clientHoldableDrops are drops without the equipment the client has no
// equip_data_template row for.
func clientHoldableDrops(drops [][]uint32) [][]uint32 {
	var out [][]uint32
	for _, drop := range drops {
		if len(drop) >= 2 && drop[0] == dropTypeEquip {
			if _, ok := equipTemplates[drop[1]]; !ok {
				continue
			}
		}
		out = append(out, drop)
	}
	return out
}
