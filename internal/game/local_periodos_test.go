//go:build !core

package game

// Semanas y meses guardados como instantes: un cambio de zona del
// reloj del servidor ("$ day" corre días enteros) no los vuelve a empezar.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/region"
)

// TestMotor_PeriodosConCambioDeZona: la semana y el mes guardados con la zona
// de antes siguen siendo los de hoy después de correr un día (un miércoles a
// mitad de mes), y dejan de serlo una semana o un mes después.
func TestMotor_PeriodosConCambioDeZona(t *testing.T) {
	anterior := gamedata.Zone()
	t.Cleanup(func() { region.SetZone(anterior) })
	base := -60
	region.SetZone(region.ShiftedZone(region.ClockName(base), base, 0))
	ahora, err := time.Parse(time.RFC3339, "2026-12-16T12:00:00Z") // miércoles
	if err != nil {
		t.Fatal(err)
	}
	semana, mes := periodStart(ahora, week).Unix(), startOfMonth(ahora).Unix()
	if !sameWeekAs(semana, ahora) || !sameMonthAs(mes, ahora) {
		t.Fatal("sin cambio de zona, la semana o el mes guardados no son los de hoy")
	}
	region.SetZone(region.ShiftedZone(region.ClockName(base), base, 86400))
	if !sameWeekAs(semana, ahora) || !sameMonthAs(mes, ahora) {
		t.Error("un día corrido volvió a empezar la semana o el mes")
	}
	if sameWeekAs(semana, ahora.AddDate(0, 0, 7)) || sameMonthAs(mes, ahora.AddDate(0, 1, 0)) {
		t.Error("una semana o un mes después siguen siendo los mismos")
	}
	if sameWeekAs(0, ahora) || sameMonthAs(0, ahora) {
		t.Error("nunca guardado cuenta como este período")
	}
}
