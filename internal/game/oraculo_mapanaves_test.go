package game

// Oráculos y pruebas de las naves que sueltan las batallas de la campaña.

import (
	"strconv"
	"testing"
)

// topeCliente es la rareza máxima que muestra el award_display de una
// expedición en la tabla del cliente (los "Mystery Ship" con tope), 0 sin
// ninguno.
func topeCliente(t *testing.T, expediciones, virtuales map[string]any, id uint32) uint32 {
	t.Helper()
	fila, _ := expediciones[strconv.Itoa(int(id))].(map[string]any)
	tope := uint32(0)
	for _, e := range listaLua(fila["award_display"]) {
		par := listaLua(e)
		if len(par) < 2 {
			continue
		}
		item, _ := virtuales[strconv.Itoa(int(par[1].(float64)))].(map[string]any)
		switch item["display"] {
		case "Chance to receive SR or lower ships":
			tope = max(tope, 5)
		case "Chance to receive Elite or lower ships":
			tope = max(tope, 4)
		case "Chance to receive R or lower ships":
			tope = max(tope, 3)
		case "Chance to receive Common ships":
			tope = max(tope, 2)
		}
	}
	return tope
}

