package game

// Oráculos y pruebas de las casillas de munición y las cajas del mapa.

import (
	"strconv"
)

// listaLua es una tabla Lua normalizada (mapa "1", "2"... o lista) en orden.
func listaLua(v any) []any {
	switch lista := v.(type) {
	case []any:
		return lista
	case map[string]any:
		var out []any
		for i := 1; ; i++ {
			e, ok := lista[strconv.Itoa(i)]
			if !ok {
				return out
			}
			out = append(out, e)
		}
	}
	return nil
}

