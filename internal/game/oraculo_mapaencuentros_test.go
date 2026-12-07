package game

// Oráculos y pruebas de los encuentros del mapa.

import (
	"math"
)

// tasaEmboscadaCliente es Chapter:getAmbushRate portado de
// chapterleveldata.lua sobre la fila del cliente.
func tasaEmboscadaCliente(fila map[string]any, reconocimiento, reduccion float64, pasos, row, column int) float64 {
	ratio, _ := fila["investigation_ratio"].(float64)
	term := ratio / (ratio + reconocimiento) / 4
	extraCasilla, extraEtapa := 0.0, 0.0
	for _, e := range listaLua(fila["ambush_ratio_extra"]) {
		v := listaLua(e)
		switch len(v) {
		case 1:
			extraEtapa = v[0].(float64) / 10000
		case 3:
			if int(v[0].(float64)) == row && int(v[1].(float64)) == column {
				extraCasilla = v[2].(float64) / 10000
			}
		}
	}
	extra := extraCasilla + extraEtapa
	tasa := 0.05 + term*math.Max(float64(pasos-1), 0) + extra
	if extra == 0 {
		tasa -= reduccion
	}
	return math.Min(math.Max(tasa, 0), 1)
}

