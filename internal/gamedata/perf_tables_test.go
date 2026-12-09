package gamedata

// Benchmarks of the data layer: the baseline that later changes are measured
// against. Run alone, without the tests:
//
//	go test ./internal/gamedata/ -run '^$' -bench Rend -benchmem -count 6
//
// They only read data\ (never write it).

import (
	"encoding/json"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

func perfData(b *testing.B) {
	b.Helper()
	b.Setenv("BELFAST_DATA", "../../data")
	if err := region.Set("EN"); err != nil {
		b.Fatal(err)
	}
}

// BenchmarkPerf_Tables_Gameset: the gameset settings, which many handlers read.
func BenchmarkPerf_Tables_Gameset(b *testing.B) {
	perfData(b)
	for b.Loop() {
		if _, err := Gameset(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_Tables_WithOverlay: a table with overlay rows on top of the
// client's (item_data_statistics, about 2 750 rows, five rules).
func BenchmarkPerf_Tables_WithOverlay(b *testing.B) {
	perfData(b)
	for b.Loop() {
		if _, err := Table[json.RawMessage]("item_data_statistics"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_Tables_WithFirstOverlay: the same table read by a process
// that hasn't read it yet: the file, its overlay and its rules.
func BenchmarkPerf_Tables_WithFirstOverlay(b *testing.B) {
	perfData(b)
	for b.Loop() {
		Forget()
		if _, err := Table[json.RawMessage]("item_data_statistics"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerf_Tables_Description: one gameset setting that holds a list,
// as the handlers read it.
func BenchmarkPerf_Tables_Description(b *testing.B) {
	perfData(b)
	for b.Loop() {
		var value []uint32
		if err := GamesetDescription("urpt_chapter_max", &value); err != nil {
			b.Fatal(err)
		}
	}
}
