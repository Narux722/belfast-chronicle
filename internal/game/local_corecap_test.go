//go:build !core

package game

// El tope de Specialized Core que recibe el juego (capa, local_corecap.go).

import (
	"testing"
	"time"
)

// TestLocal_CoreCap_SinTope: apagada (specialized_cores.json), el tope
// mensual del motor; prendida, sin tope y con limit_list en 0.
func TestLocal_CoreCap_SinTope(t *testing.T) {
	if err := conConfig(t, specializedCoresFile, texto(`{"enabled": false}`), loadSpecializedCores); err != nil {
		t.Fatal(err)
	}
	topeDeCores(t, func(dar func(uint32) uint32, limite func(time.Time) uint32) {
		if err := conConfig(t, specializedCoresFile, texto(`{"enabled": true}`), loadSpecializedCores); err != nil {
			t.Fatal(err)
		}
		if got := dar(7000); got != 7000 {
			t.Errorf("capa prendida: se dieron %d de 7000", got)
		}
		if got := limite(time.Now()); got != 0 {
			t.Errorf("capa prendida: limit_list %d, se manda 0", got)
		}
	})
}
