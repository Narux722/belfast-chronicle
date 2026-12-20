//go:build !core

package game

// Benchmarks of the bots: what hundreds of them add to the start, to the
// exercise requests and to the memory, next to the few of the file alone.

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// perfCensus is the shipped census, read once.
func perfCensus(b *testing.B) *census {
	b.Helper()
	if err := resetBotCensus(); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { resetBotCensus() })
	census := botCensus()
	if census == nil {
		b.Fatalf("no usable %s", botCensusFile)
	}
	return census
}

// BenchmarkPerf_Bots_Census: reading the census, at the start.
func BenchmarkPerf_Bots_Census(b *testing.B) {
	for b.Loop() {
		if _, err := readBotCensus(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_Bots_SeasonReplay: the standings of a season's last moment
// from nothing, the most a start has to play again.
func BenchmarkPerf_Bots_SeasonReplay(b *testing.B) {
	census := perfCensus(b)
	end := seasonStart().Add(exerciseSeasonLength - time.Second)
	for b.Loop() {
		ladderRows(newLadder(census, exerciseLadderConfig{}), end)
	}
}

// BenchmarkPerf_Bots_LadderLook: a look at the standings a minute after the
// last one, through a season: what the ladder adds to a request.
func BenchmarkPerf_Bots_LadderLook(b *testing.B) {
	l := newLadder(perfCensus(b), exerciseLadderConfig{})
	start := seasonStart()
	at, end := start, start.Add(exerciseSeasonLength)
	for b.Loop() {
		l.mu.Lock()
		l.advance(at)
		l.mu.Unlock()
		if at = at.Add(time.Minute); !at.Before(end) {
			at = start
		}
	}
}

// BenchmarkPerf_Bots_Exercise: the exercise page and the ranking, with the
// file's own bots and with the census's.
func BenchmarkPerf_Bots_Exercise(b *testing.B) {
	raw, err := os.ReadFile(filepath.Join("testdata", "profile", "exercise_bots.json"))
	if err != nil {
		b.Fatal(err)
	}
	if err := writeServer("exercise_bots.json", proto.String(string(raw))); err != nil {
		b.Fatal(err)
	}
	if err := loadExerciseBots(); err != nil {
		b.Fatal(err)
	}
	game := newGame(b)
	commander := newTestCommander(b, game.DB, time.Now())
	census := perfCensus(b)
	run := func(b *testing.B) {
		b.Run("page", func(b *testing.B) {
			for b.Loop() {
				if err := game.handleSeasonInfo(fakeClient(commander.ID), &protobuf.CS_18001{Type: proto.Uint32(0)}); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("ranking", func(b *testing.B) {
			for b.Loop() {
				if err := game.handleArenaRank(fakeClient(commander.ID), &protobuf.CS_18006{Type: proto.Uint32(0)}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	setExerciseLadder(nil, exerciseLadderConfig{})
	b.Run("file", run)
	setExerciseLadder(census, exerciseLadderConfig{})
	b.Cleanup(func() { setExerciseLadder(nil, exerciseLadderConfig{}) })
	b.Run("census", run)
}

// BenchmarkPerf_Bots_Memory: what stays in memory with the census read and a
// whole season of its standings played.
func BenchmarkPerf_Bots_Memory(b *testing.B) {
	inUse := func() uint64 {
		runtime.GC()
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.HeapAlloc
	}
	for b.Loop() {
		before := inUse()
		census, err := readBotCensus()
		if err != nil {
			b.Fatal(err)
		}
		l := newLadder(census, exerciseLadderConfig{})
		ladderRows(l, seasonStart().Add(exerciseSeasonLength-time.Second))
		b.ReportMetric(float64(inUse()-before)/(1<<20), "MB-kept")
		runtime.KeepAlive(l)
	}
}
