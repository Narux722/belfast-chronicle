package game

// The Custom Challenge of the boss battle events (SYSTEM_ACT_BOSS_SP 15): the EX
// stage's boss with the abilities one gives it, for a score.
//
// What the client fixes [client: extraenemy_challenge_template, which
// activity_event_worldboss's extrachallenge_id names; worldboss_bufflist;
// view/activity/worldboss/activitybossbuffselectlayer.lua; model/vo/
// activityvos/activitybossactivity.lua; mod/battle/command/gate/
// battlegateactbosssp.lua]: the abilities one can choose, sent with CS_40001 as
// data2, how much each one adds to the score (bonus) and that the page keeps the
// last ones chosen (data2_list); the scores that have a reward and which
// (ex_challenge_target, ex_challenge_reward); that data1 is the best score, which
// SC_26033 brings.
//
// The score is the server's. The notices say what it is made of, how long the
// battle took and the abilities chosen (JP, 2025-01-16), and the parameters are
// the table's (score_pt [5000, 300, 0.36, 0, 0.04, 10.5]). The players had the
// formula of the EX rankings before it, with a 5000 and a 0.36 of its own:
// (5000 / (time + 50)^0.36 - power^0.6) × 10 [W CN: 各类计算公式]. This one is
//
//	5000 / (seconds + 300)^0.36 × (1 - 0.04 × ships sunk) × 10.5 × (1 + abilities)
//
// which gives the four scores measured in recordings of the official game, of two
// events, 7, 8, 21 and 8 points above by the seconds their clocks show: 10626
// (+66 %, 45 s, none sunk), 9527 (+61 %, 83 s, one), 11994 (+99 %, 63 s, one) and
// 11436 (+96 %, 54 s, two). A mark is 250 points. The fourth parameter, a 0, isn't
// known. Inferred: that it is rounded.
//
// A reward is given after the battle whose score reaches its mark, once [W EN:
// Reflections of the Oasis § Custom Challenge Rewards]. Only a battle won scores.

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	actBossBuffs = 0xB0FF3406 // data2_list: place -> the ability chosen (a key-value list, the row has no such column)
	actBossBest  = 0xB0FF3407 // 1 -> the best score, data1 (the row's was the damage of an earlier version)
)

// extraenemy_challenge_template row
type bossChallenge struct {
	Stage   uint32     `json:"ex_challenge_enemy"`
	Score   []float64  `json:"score_pt"`
	Buffs   []uint32   `json:"ex_challenge_buff"`
	Targets []uint32   `json:"ex_challenge_target"`
	Rewards [][]uint32 `json:"ex_challenge_reward"`
}

var bossChallenges = sync.OnceValue(func() map[uint32]bossChallenge {
	rows, err := gamedata.Table[bossChallenge]("extraenemy_challenge_template")
	if err != nil {
		return nil
	}
	return rows
})

// bossChallengeBonus is what each ability adds to the score (worldboss_bufflist).
var bossChallengeBonus = sync.OnceValue(func() map[uint32]float64 {
	rows, err := gamedata.Table[struct {
		Bonus json.RawMessage `json:"bonus"`
	}]("worldboss_bufflist")
	if err != nil {
		return nil
	}
	bonus := make(map[uint32]float64, len(rows))
	for id, row := range rows {
		var text string
		if json.Unmarshal(row.Bonus, &text) != nil {
			text = string(row.Bonus)
		}
		if value, err := strconv.ParseFloat(text, 64); err == nil {
			bonus[id] = value
		}
	}
	return bonus
})

// chosen are the abilities of a list one can choose, each once.
func (challenge bossChallenge) chosen(buffs []uint32) []uint32 {
	var valid []uint32
	for _, buff := range buffs {
		if slices.Contains(challenge.Buffs, buff) && !slices.Contains(valid, buff) {
			valid = append(valid, buff)
		}
	}
	return valid
}

// score is a won battle's.
func (challenge bossChallenge) score(seconds, sunk uint32, buffs []uint32) uint32 {
	params := challenge.Score
	if len(params) < 6 {
		return 0
	}
	bonus := 1.0
	for _, buff := range buffs {
		bonus += bossChallengeBonus()[buff]
	}
	base := params[0] / math.Pow(float64(seconds)+params[1], params[2])
	return uint32(math.Round(max(base*(1-params[4]*float64(sunk))*params[5]*bonus, 0)))
}

// rewardsBetween are the rewards of the marks above best up to score.
func (challenge bossChallenge) rewardsBetween(best, score uint32) [][]uint32 {
	var rewards [][]uint32
	for i, target := range challenge.Targets {
		if target > best && target <= score && i < len(challenge.Rewards) {
			rewards = append(rewards, challenge.Rewards[i])
		}
	}
	return rewards
}

// keepChallengeBuffs keeps the abilities a battle starts with, for its score and
// as the page's last ones.
func (tx *Tx) keepChallengeBuffs(boss actBossStage, buffs []uint32) error {
	if err := tx.DeleteActivityKeyValueList(tx.ctx, tx.commanderID, boss.page.ID, actBossBuffs); err != nil {
		return err
	}
	for i, buff := range bossChallenges()[boss.config.ExtraChallenge].chosen(buffs) {
		if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, boss.page.ID, actBossBuffs, uint32(i+1), buff); err != nil {
			return err
		}
	}
	return nil
}

// settleChallenge scores a battle won and gives the rewards of the marks it
// reaches for the first time.
func (tx *Tx) settleChallenge(boss actBossStage, req *protobuf.CS_40003) (uint32, []*protobuf.DROPINFO, error) {
	lists, err := activityKeyValues(tx.ctx, tx.Queries, tx.commanderID)
	if err != nil {
		return 0, nil, err
	}
	kept, challenge := lists[boss.page.ID], bossChallenges()[boss.config.ExtraChallenge]
	sunk := uint32(0)
	for _, stat := range req.GetStatistics() {
		if stat.GetHpRest() == 0 {
			sunk++
		}
	}
	score, best := challenge.score(req.GetTotalTime(), sunk, challengeBuffs(kept)), challengeBest(kept)
	if score <= best {
		return score, nil, nil
	}
	if err := tx.SetActivityKeyValue(tx.ctx, tx.commanderID, boss.page.ID, actBossBest, 1, score); err != nil {
		return 0, nil, err
	}
	drops := resolveMysteryDrops(configDrops(challenge.rewardsBetween(best, score)))
	return score, drops, tx.grantDrops(drops)
}

// challengeBuffs are the abilities last chosen, in their order.
func challengeBuffs(lists map[uint32][]*protobuf.KEYVALUE_P11) []uint32 {
	entries := slices.SortedFunc(slices.Values(lists[actBossBuffs]), func(a, b *protobuf.KEYVALUE_P11) int {
		return int(a.GetKey()) - int(b.GetKey())
	})
	buffs := make([]uint32, 0, len(entries))
	for _, entry := range entries {
		buffs = append(buffs, entry.GetValue())
	}
	return buffs
}

// challengeBest is the best score, 0 without any.
func challengeBest(lists map[uint32][]*protobuf.KEYVALUE_P11) uint32 {
	for _, entry := range lists[actBossBest] {
		return entry.GetValue()
	}
	return 0
}

// challengeInfo puts the challenge in the page's SC_11200 entry.
func challengeInfo(info *protobuf.ACTIVITYINFO, lists map[uint32][]*protobuf.KEYVALUE_P11) {
	info.Data1, info.Data2List = proto.Uint32(challengeBest(lists)), challengeBuffs(lists)
}
