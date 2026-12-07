package game

// How long each cycle of a delegation takes with the character's timed
// statuses (motor, buff audit of 2026-12-06): the client works it out in
// IslandProductTimeHelper.CalculateTimeToProductFormula and shows those
// times; belfast left the statuses out (gifts and meals: "For 8 hours,
// increases all stats by 3%", "increases working speed by 5%"). Ported as
// the client has it:
//   - the SHIP_ATTR statuses (type 1, type_use [[attribute, %], ...]) still
//     running, by end time: up to each end, the formula's attribute raised
//     by the % of the statuses not ended yet, read as a stat grade; while the
//     grade is the same as without them the list stops (the client breaks
//     out of the loop), else the span adds the grade's effect difference;
//   - the SHIP_PRODUCT_RATIO statuses (102, type_use [[sites], %]) of the
//     site, by end time: a span per end, the % of the statuses (less what
//     the client takes off as it goes: the running sum of the ended ones,
//     subtracted at each new end);
//   - both lists merged span by span while both have spans (the longer
//     one's rest is dropped), or the one there is;
//   - each cycle spends its workload over the spans at
//     base_efficiency × (1 + (grade effect + span % + skill + abilities) %),
//     the spans' time used up across cycles, the rest at the plain speed.

import (
	"cmp"
	"encoding/json"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// IslandBuffType.SHIP_ATTR
const islandBuffShipAttr = 1

// productionSpan is a stretch of time at an extra speed (%).
type productionSpan struct {
	length int64
	add    float64
}

// statGradeID is the island_chara_att row a stat value falls in
// (IslandShip:GetAttrGradeByValue), the last one above them all.
func statGradeID(value uint32) uint32 {
	ids := sortedKeys(productionGrades)
	if len(ids) == 0 {
		return 0
	}
	for _, id := range ids {
		grade := productionGrades[id]
		if len(grade.Range) == 2 && grade.Range[0] <= value && value <= grade.Range[1] {
			return id
		}
	}
	return ids[len(ids)-1]
}

// runningStatuses are a character's statuses of a type still running
// (IslandShip:GetVaildStatusByType), by end time then id.
func runningStatuses(ship *protobuf.PB_ISLAND_SHIP, buffType uint32, now time.Time) []*protobuf.PB_ISLAND_BUFF {
	var out []*protobuf.PB_ISLAND_BUFF
	for _, status := range ship.GetBuffList() {
		if islandBuffs[status.GetId()].BuffType == buffType && statusValid(status, now) {
			out = append(out, status)
		}
	}
	slices.SortFunc(out, func(a, b *protobuf.PB_ISLAND_BUFF) int {
		return cmp.Or(cmp.Compare(statusEnd(a), statusEnd(b)), cmp.Compare(a.GetId(), b.GetId()))
	})
	return out
}

// attrStatusSpans are the SHIP_ATTR statuses' spans for a formula's
// attribute (CalculateTimeToProductFormula's var_18_22).
func attrStatusSpans(ship *protobuf.PB_ISLAND_SHIP, attribute uint32, now time.Time) []productionSpan {
	statuses := runningStatuses(ship, islandBuffShipAttr, now)
	type step struct {
		length int64
		count  int
	}
	var steps []step
	at, count := now.Unix(), len(statuses)
	for _, status := range statuses {
		if end := statusEnd(status); at != end {
			steps = append(steps, step{max(end-at, 0), count})
			at = end
		}
		count--
	}
	value := shipStat(ship, attribute)
	grade := statGradeID(value)
	base := float64(productionGrades[grade].Effect)
	var spans []productionSpan
	for _, s := range steps {
		sum := 0.0
		for i := len(statuses) - 1; i >= len(statuses)-s.count; i-- {
			var effects [][]float64
			if json.Unmarshal(islandBuffs[statuses[i].GetId()].TypeUse, &effects) != nil {
				continue
			}
			for _, effect := range effects {
				if len(effect) >= 2 && uint32(effect[0]) == attribute {
					sum += effect[1]
				}
			}
		}
		raised := statGradeID(uint32(math.Floor(float64(value) * (1 + sum*0.01))))
		if raised == grade {
			break
		}
		spans = append(spans, productionSpan{length: s.length, add: float64(productionGrades[raised].Effect) - base})
	}
	return spans
}

// speedStatusSpans are the SHIP_PRODUCT_RATIO statuses' spans at a site
// (var_18_36).
func speedStatusSpans(ship *protobuf.PB_ISLAND_SHIP, place uint32, now time.Time) []productionSpan {
	var statuses []*protobuf.PB_ISLAND_BUFF
	var values []float64
	total := 0.0
	for _, status := range runningStatuses(ship, islandBuffShipProductRatio, now) {
		var use []json.RawMessage
		var places []uint32
		var value float64
		if json.Unmarshal(islandBuffs[status.GetId()].TypeUse, &use) != nil || len(use) < 2 ||
			json.Unmarshal(use[0], &places) != nil || json.Unmarshal(use[1], &value) != nil || !slices.Contains(places, place) {
			continue
		}
		statuses = append(statuses, status)
		values = append(values, value)
		total += value
	}
	var spans []productionSpan
	at, ended := now.Unix(), 0.0
	for i, status := range statuses {
		if end := statusEnd(status); at != end {
			total -= ended
			spans = append(spans, productionSpan{length: max(end-at, 0), add: total})
			at = end
		}
		ended += values[i]
	}
	return spans
}

// mergeSpans adds two span lists up span by span while both have spans, or
// is the one there is.
func mergeSpans(a, b []productionSpan) []productionSpan {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	var out []productionSpan
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		length := min(a[i].length, b[j].length)
		out = append(out, productionSpan{length: length, add: a[i].add + b[j].add})
		a[i].length -= length
		b[j].length -= length
		if a[i].length <= 0 {
			i++
		}
		if b[j].length <= 0 {
			j++
		}
	}
	return out
}

// statusCycleTimes are count cycles of a formula at a site with the
// character's statuses; bonus is the grade effect plus skill plus
// abilities, base the grade effect alone.
func statusCycleTimes(ship *protobuf.PB_ISLAND_SHIP, workload float64, attribute, place, count uint32, extra float64, now time.Time) []uint32 {
	grade := float64(productionGrades[statGradeID(shipStat(ship, attribute))].Effect)
	spans := mergeSpans(speedStatusSpans(ship, place, now), attrStatusSpans(ship, attribute, now))
	base := float64(productionBaseEfficiency)
	times := make([]uint32, count)
	for c := range times {
		left, total := workload, int64(0)
		for k := range spans {
			speed := base * (1 + 0.01*(grade+spans[k].add+extra))
			need := int64(math.Floor(left / speed))
			if need <= spans[k].length {
				spans[k].length -= need
				total += need
				left = 0
				break
			}
			total += spans[k].length
			left -= float64(spans[k].length) * speed
			spans[k].length = 0
		}
		if left > 0 {
			total += int64(math.Floor(left / (base * (1 + 0.01*(grade+extra)))))
		}
		times[c] = uint32(total)
	}
	return times
}

// IslandBuffType.SHIP_PRODUCT_EXTRA: a skill's [[sites], amount, chance %]
// ("When performing work at Sweetscent Orchard, there is a 6% chance of
// getting additional output each time work is done", island_chara_skill).
// The client never reads it: the server rolls it, once a cycle.
const islandBuffShipProductExtra = 101

// productExtra is a character's extra output chances at a site: the
// amount and chance (%) of each of its unlocked skills' SHIP_PRODUCT_EXTRA
// effects there.
func productExtra(ship *protobuf.PB_ISLAND_SHIP, place uint32) [][2]float64 {
	if ship == nil {
		return nil
	}
	config := productionCharas[ship.GetId()]
	if config.SkillUnlock > ship.GetBreakLv() {
		return nil
	}
	effects := productionSkills[config.SkillID].SkillEffect
	level := max(ship.GetSkillLv(), 1)
	if int(level) > len(effects) {
		return nil
	}
	var out [][2]float64
	for _, id := range effects[level-1] {
		buff, ok := productionBuffs[id]
		if !ok || buff.BuffType != islandBuffShipProductExtra {
			continue
		}
		var use []json.RawMessage
		var places []uint32
		var amount, chance float64
		if json.Unmarshal(buff.TypeUse, &use) != nil || len(use) < 3 || json.Unmarshal(use[0], &places) != nil ||
			json.Unmarshal(use[1], &amount) != nil || json.Unmarshal(use[2], &chance) != nil || !slices.Contains(places, place) {
			continue
		}
		out = append(out, [2]float64{amount, chance})
	}
	return out
}

// placeOfArea is the production site (build id) an appointment area is in.
func (state *islandState) placeOfArea(area *protobuf.PB_ISLAND_APPOINT_AREA) uint32 {
	for _, build := range state.public().GetBuildList() {
		for _, other := range build.GetAppointList() {
			if other == area {
				return build.GetId()
			}
		}
	}
	return 0
}

// rollProductExtra is the extra output of one cycle: each effect's amount
// when its chance comes up (roll nil: at random).
func rollProductExtra(extras [][2]float64, roll func() float64) uint32 {
	if roll == nil {
		roll = rand.Float64
	}
	total := uint32(0)
	for _, e := range extras {
		if roll()*100 < e[1] {
			total += uint32(e[0])
		}
	}
	return total
}
