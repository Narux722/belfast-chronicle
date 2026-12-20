//go:build !core

package game

// The exercise season of the census's bots (exercise_bots.json "census" and
// "ladder", the bots of bot_census.json).
//
// Each bot has a season ceiling: the score a season should leave it at, read
// off a curve by its place among the bots by fleet power (the strongest the
// highest), drawn so that the ranks a standing also gates have about as many
// bots above their score as the standing they ask for. At every refill of
// the exercise attempts (three a day) a bot fights its five exercises against
// rivals near it in the standings, the ones above first, as a commander's
// are drawn. The two fleets' measured power decides each fight. A bot only
// scores when it wins, and how much is sized so that the wins its fleet
// should get leave it at its ceiling by the season's end: more wins than
// expected and it runs ahead, fewer and it falls behind, a refill lost whole
// adds nothing. A score never goes down, as a commander's doesn't. Within a
// refill each bot plays at its own moment, so the standings move through the
// day.
//
// Nothing is stored. A season is a function of its start, the census and
// these settings: the server plays the refills gone by again when it starts
// (a few milliseconds) and the rest as the clock reaches them, the same
// every time. A new season starts from zero.
//
// The fleet a bot shows is one of its set, the next one at every refill.
//
//	"ladder": {"luck": 0.7, "luck_cap": 2, "progress": 0.8, "pool": 8,
//	           "ceiling": [[0, 2600], [0.024, 2200], ..., [1, 40]]}

import (
	"cmp"
	"encoding/json"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

type exerciseLadderConfig struct {
	Comment json.RawMessage `json:"_comment"`
	// the season ceiling by strength: [share of the bots above, score]
	// points, a straight line between two of them
	Ceiling [][2]float64 `json:"ceiling"`
	// how the season's score spreads over its refills: the share reached by
	// refill w of n is (w/n)^progress (below 1, more at the start, as a
	// commander's wins are worth more at the lower ranks). 0 for 0.8
	Progress float64 `json:"progress"`
	// how much of a refill's score depends on its fights: 1 all of it (five
	// defeats add nothing), 0 none (left out for 0.7)
	Luck *float64 `json:"luck"`
	// the most a refill adds, in times what was expected of it. 0 for 2
	LuckCap float64 `json:"luck_cap"`
	// how many standings around a bot its rivals are drawn from, the ones
	// above first. 0 for twice the rivals of a list
	Pool int `json:"pool"`
}

const (
	// censusRivalOffset plus a census bot's number is its rival number, the
	// one exerciseBotBase is added to: above the ids the file's own bots use
	censusRivalOffset = 500_000
	// ladderCarry is how many refills of attempts a bot that didn't play
	// keeps (the attempts cap at two refills)
	ladderCarry = 2
)

// ladderCeilingDefault leaves about 10 bots of 450 above the last rank's
// score, 50 above the one before, 100 above the next: the standings those
// ranks ask for.
var ladderCeilingDefault = [][2]float64{
	{0, 2600}, {0.024, 2200}, {0.11, 1900}, {0.22, 1650}, {0.33, 1450}, {0.44, 1250}, {0.55, 1050},
	{0.64, 850}, {0.72, 700}, {0.80, 550}, {0.87, 400}, {0.91, 300}, {0.94, 200}, {0.97, 100}, {1, 40},
}

type ladderBot struct {
	bot     *censusBot
	ceiling float64
	score   float64
	carry   []float64 // the season's share of the refills it has not played yet
}

// ladderEvent is a bot's play of a refill: when, and what it added.
type ladderEvent struct {
	at   int64
	bot  int
	gain float64
}

type ladder struct {
	census                  *census
	ceiling                 [][2]float64
	progress, luck, luckCap float64
	pool                    int

	mu      sync.Mutex
	season  int64   // the season's start, 0 before the first look
	end     int64   // the season's end
	windows []int64 // the season's refills
	bots    []ladderBot
	played  int // the refills whose plays are made
	events  []ladderEvent
	next    int   // the first event that hasn't happened yet
	last    int64 // the last look's time
	order   []int // the bots, best first
	rows    []db.ListExerciseStandingsRow
}

// exerciseLadder is the census's ladder, nil without the census.
var exerciseLadder atomic.Pointer[ladder]

// censusRivalID is a census bot's rival id.
func censusRivalID(n uint32) uint32 { return exerciseBotBase + censusRivalOffset + n }

// setExerciseLadder turns the census's bots into exercise rivals (none with
// a nil census).
func setExerciseLadder(census *census, config exerciseLadderConfig) {
	if census == nil {
		exerciseLadder.Store(nil)
		return
	}
	exerciseLadder.Store(newLadder(census, config))
}

func newLadder(census *census, config exerciseLadderConfig) *ladder {
	l := &ladder{census: census, ceiling: ladderCeilingDefault, progress: 0.8, luck: 0.7, luckCap: 2, pool: exerciseRivalPoolDefault}
	if points := config.Ceiling; len(points) >= 2 {
		sorted := slices.IsSortedFunc(points, func(a, b [2]float64) int {
			return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(b[1], a[1]))
		})
		if sorted && points[0][0] == 0 && points[len(points)-1][0] == 1 {
			l.ceiling = points
		} else {
			exerciseBotWarning("ladder.ceiling goes from share 0 to share 1, the scores never rising: using the default")
		}
	}
	if config.Progress > 0 {
		l.progress = config.Progress
	}
	if config.Luck != nil {
		l.luck = min(max(*config.Luck, 0), 1)
	}
	if config.LuckCap >= 1 {
		l.luckCap = config.LuckCap
	}
	if config.Pool > 0 {
		l.pool = config.Pool
	}
	byPower := slices.Clone(census.bots)
	slices.SortStableFunc(byPower, func(a, b *censusBot) int { return cmp.Compare(b.power, a.power) })
	l.bots = make([]ladderBot, len(census.bots))
	at := make(map[uint32]int, len(census.bots))
	for i, bot := range census.bots {
		l.bots[i].bot = bot
		at[bot.n] = i
	}
	for place, bot := range byPower {
		share := 0.0
		if len(byPower) > 1 {
			share = float64(place) / float64(len(byPower)-1)
		}
		l.bots[at[bot.n]].ceiling = l.ceilingAt(share)
	}
	return l
}

// ceilingAt is the ceiling of a bot with that share of the bots above it.
func (l *ladder) ceilingAt(share float64) float64 {
	for i := 1; i < len(l.ceiling); i++ {
		low, high := l.ceiling[i-1], l.ceiling[i]
		if share <= high[0] {
			if high[0] == low[0] {
				return high[1]
			}
			return low[1] + (high[1]-low[1])*(share-low[0])/(high[0]-low[0])
		}
	}
	return l.ceiling[len(l.ceiling)-1][1]
}

// fleetAt is the fleet the bot shows during refill w of a season.
func (bot *censusBot) fleetAt(w int) *censusFleet {
	return bot.fleets[(int(bot.n)+max(w, 0))%len(bot.fleets)]
}

// begin starts a season over.
func (l *ladder) begin(season time.Time) {
	l.season, l.end = season.Unix(), season.Add(exerciseSeasonLength).Unix()
	l.windows = l.windows[:0]
	for at := season; at.Unix() < l.end; at = nextExerciseReset(at) {
		l.windows = append(l.windows, at.Unix())
	}
	for i := range l.bots {
		l.bots[i].score, l.bots[i].carry = 0, l.bots[i].carry[:0]
	}
	l.played, l.events, l.next, l.rows = 0, l.events[:0], 0, nil
	l.sort()
}

// advance brings the season up to now: the plays that happened are added,
// the refills that began are played.
func (l *ladder) advance(now time.Time) {
	unix := now.Unix()
	if season := periodStart(now, exerciseSeasonLength); l.season != season.Unix() || unix < l.last {
		l.begin(season)
	}
	l.last = unix
	changed := false
	for {
		for l.next < len(l.events) && l.events[l.next].at <= unix {
			event := l.events[l.next]
			l.bots[event.bot].score += event.gain
			l.next++
			changed = true
		}
		if l.next < len(l.events) || l.played >= len(l.windows) || l.windows[l.played] > unix {
			break
		}
		if changed {
			l.sort()
			changed = false
		}
		l.play(l.played)
		l.played++
	}
	if changed || l.rows == nil {
		l.sort()
	}
}

// sort orders the bots: by score, the stronger first among equals, then by
// number.
func (l *ladder) sort() {
	if len(l.order) != len(l.bots) {
		l.order = make([]int, len(l.bots))
		for i := range l.order {
			l.order[i] = i
		}
	}
	slices.SortStableFunc(l.order, func(a, b int) int {
		one, other := &l.bots[a], &l.bots[b]
		return cmp.Or(
			cmp.Compare(math.Round(other.score), math.Round(one.score)),
			cmp.Compare(other.bot.power, one.bot.power),
			cmp.Compare(one.bot.n, other.bot.n),
		)
	})
	rows := make([]db.ListExerciseStandingsRow, len(l.order))
	for place, i := range l.order {
		bot := &l.bots[i]
		rows[place] = db.ListExerciseStandingsRow{ID: censusRivalID(bot.bot.n), Name: bot.bot.name, Level: bot.bot.level, Score: int64(math.Round(bot.score))}
	}
	l.rows = rows
}

// seasonNumber numbers the seasons, by their start. What a season draws comes
// from its number, not from its start, which moves with the server's clock
// ("$ day"): the season goes on as it was.
func seasonNumber(start int64) uint64 {
	return uint64((start - mondayReference()) / int64(exerciseSeasonLength/time.Second))
}

// play makes the bots' plays of refill w, from the standings as they are
// when it begins: each bot that plays it (its activity) fights the attempts
// it has against rivals drawn around its place, and adds what its wins are
// worth at a moment of its own within the refill.
func (l *ladder) play(w int) {
	start, end := l.windows[w], l.end
	if w+1 < len(l.windows) {
		end = l.windows[w+1]
	}
	number := seasonNumber(l.season)
	count := float64(len(l.windows))
	step := math.Pow(float64(w+1)/count, l.progress) - math.Pow(float64(w)/count, l.progress)
	place := make([]int, len(l.bots))
	for at, i := range l.order {
		place[i] = at
	}
	l.events, l.next = l.events[:0], 0
	for i := range l.bots {
		bot := &l.bots[i]
		random := rand.New(rand.NewPCG(number, uint64(w)<<32|uint64(bot.bot.n)))
		bot.carry = append(bot.carry, bot.ceiling*step)
		if len(bot.carry) > ladderCarry {
			bot.carry = bot.carry[len(bot.carry)-ladderCarry:]
		}
		if bot.bot.activity < 100 && random.IntN(100) >= bot.bot.activity {
			continue
		}
		at := start + random.Int64N(max(end-start, 1))
		own := float64(bot.bot.fleetAt(w).power + l.census.attackBonus)
		won, expected := 0, 0.0
		for range exerciseRefillCount * len(bot.carry) {
			rival := l.rival(place[i], random)
			if rival < 0 {
				break
			}
			chance := 1 / (1 + math.Pow(10, (float64(l.bots[rival].bot.fleetAt(w).power)-own)/400))
			expected += chance
			if random.Float64() < chance {
				won++
			}
		}
		pending := 0.0
		for _, share := range bot.carry {
			pending += share
		}
		bot.carry = bot.carry[:0]
		ratio := min(l.luckCap, float64(won)/max(expected, 0.5))
		l.events = append(l.events, ladderEvent{at: at, bot: i, gain: pending * ((1 - l.luck) + l.luck*ratio)})
	}
	slices.SortStableFunc(l.events, func(a, b ladderEvent) int { return cmp.Compare(a.at, b.at) })
}

// rival draws a rival for the bot at place: one of the pool standings just
// above it, the ones below taking the places the top leaves empty (pickRivals).
// -1 when it is alone.
func (l *ladder) rival(place int, random *rand.Rand) int {
	above := min(l.pool, place)
	below := min(l.pool-above, len(l.order)-1-place)
	if above+below <= 0 {
		return -1
	}
	if pick := random.IntN(above + below); pick < above {
		return l.order[place-1-pick]
	} else {
		return l.order[place+1+pick-above]
	}
}

// exerciseLadderRows are the census's bots' standings at now, best first
// (nil without the census). The slice is shared: it is not to be changed.
func exerciseLadderRows(now time.Time) []db.ListExerciseStandingsRow {
	l := exerciseLadder.Load()
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.advance(now)
	return l.rows
}

// ladderBotOf is the census bot of a rival id and its score and fleet at
// now, false for anyone else.
func ladderBotOf(id uint32, now time.Time) (*censusBot, uint32, *censusFleet, bool) {
	l := exerciseLadder.Load()
	if l == nil || id <= exerciseBotBase+censusRivalOffset {
		return nil, 0, nil, false
	}
	bot := l.census.byNumber[id-exerciseBotBase-censusRivalOffset]
	if bot == nil {
		return nil, 0, nil, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.advance(now)
	score := uint32(0)
	for i := range l.bots {
		if l.bots[i].bot == bot {
			score = uint32(math.Round(l.bots[i].score))
			break
		}
	}
	return bot, score, bot.fleetAt(l.played - 1), true
}

// isLadderBot tells whether a rival id is a census bot's.
func isLadderBot(id uint32) bool {
	l := exerciseLadder.Load()
	return l != nil && id > exerciseBotBase+censusRivalOffset && l.census.byNumber[id-exerciseBotBase-censusRivalOffset] != nil
}

// ladderTarget is a census bot as an exercise rival (Rival.New) at now, with
// the fleet it shows in this refill and the ships' levels; false for anyone
// else.
func ladderTarget(standings exerciseStandings, id uint32, now time.Time) (*protobuf.TARGETINFO, uint32, bool) {
	bot, score, fleet, ok := ladderBotOf(id, now)
	if !ok {
		return nil, 0, false
	}
	info := &protobuf.TARGETINFO{
		Id:      proto.Uint32(id),
		Level:   proto.Uint32(bot.level),
		Name:    proto.String(bot.name),
		Score:   proto.Uint32(score),
		Rank:    proto.Uint32(standings.rank(id)),
		Display: bot.fleets[0].display(),
	}
	info.VanguardShipList, info.MainShipList = fleet.shipsFor(censusRivalOffset + bot.n)
	return info, fleet.levels, true
}

// ladderDisplay is a census bot's portrait: the flagship of its first fleet,
// whichever it shows now. False for anyone else.
func ladderDisplay(id uint32, _ time.Time) (*protobuf.DISPLAYINFO, bool) {
	if !isLadderBot(id) {
		return nil, false
	}
	return exerciseLadder.Load().census.byNumber[id-exerciseBotBase-censusRivalOffset].fleets[0].display(), true
}
