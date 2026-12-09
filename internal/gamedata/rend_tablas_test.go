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

func rendData(b *testing.B) {
	b.Helper()
	b.Setenv("BELFAST_DATA", "../../data")
	if err := region.Set("EN"); err != nil {
		b.Fatal(err)
	}
}

// BenchmarkRend_Tablas_Gameset: the gameset settings, which many handlers read.
func BenchmarkRend_Tablas_Gameset(b *testing.B) {
	rendData(b)
	for b.Loop() {
		if _, err := Gameset(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkRend_Tablas_ConOverlay: a table with overlay rows on top of the
// client's (item_data_statistics, about 2 750 rows, five rules).
func BenchmarkRend_Tablas_ConOverlay(b *testing.B) {
	rendData(b)
	for b.Loop() {
		if _, err := Table[json.RawMessage]("item_data_statistics"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkRend_Tablas_ConOverlayPrimera: the same table read by a process
// that hasn't read it yet: the file, its overlay and its rules.
func BenchmarkRend_Tablas_ConOverlayPrimera(b *testing.B) {
	rendData(b)
	for b.Loop() {
		Forget()
		if _, err := Table[json.RawMessage]("item_data_statistics"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkRend_Tablas_Descripcion: one gameset setting that holds a list,
// as the handlers read it.
func BenchmarkRend_Tablas_Descripcion(b *testing.B) {
	rendData(b)
	for b.Loop() {
		var value []uint32
		if err := GamesetDescription("urpt_chapter_max", &value); err != nil {
			b.Fatal(err)
		}
	}
}
