//go:build !core

package game

// El tope de Specialized Core que recibe el juego (capa, local_corecap.go).

import (
	"slices"
	"testing"
	"time"
)

// TestLocal_CoreCap_ElJuegoSinTope: con specialized_cores.json prendido, el
// juego recibe por tablas un tope de urpt_chapter_max que no alcanza (al
// retirar naves, CalcDestoryRes recortaba a 5000 lo que el servidor daba
// entero); apagado, el juego queda con el suyo.
func TestLocal_CoreCap_ElJuegoSinTope(t *testing.T) {
	for _, caso := range []struct {
		nombre string
		config string
		tope   bool
	}{
		{"prendido", `{"enabled": true}`, true},
		{"apagado", `{"enabled": false}`, false},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			if !enProcesoAparte(t, map[string]*string{"specialized_cores.json": texto(caso.config)}) {
				return
			}
			fila, ok := ClientDerived(time.Now())["gameset"]["urpt_chapter_max"]
			if !caso.tope {
				if ok {
					t.Fatalf("apagado, el juego recibe %v", fila)
				}
				return
			}
			got, _ := fila["description"].([]uint32)
			if !slices.Equal(got, []uint32{specializedCoreCap[0], specializedCoreClientCap}) {
				t.Fatalf("urpt_chapter_max %v, se esperaba [%d %d]", fila, specializedCoreCap[0], specializedCoreClientCap)
			}
		})
	}
}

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
