package game

// Oráculos y pruebas del mapa de campaña:
// lo que el cliente calcula o lee del mapa, con su código portado y citado,
// contra el motor.

import (
	"strconv"
)

// elementoLua es el elemento i (desde 1) de una tabla Lua normalizada (un
// mapa "1", "2"... o una lista), si está.
func elementoLua(v any, i int) (float64, bool) {
	switch lista := v.(type) {
	case map[string]any:
		n, ok := lista[strconv.Itoa(i)].(float64)
		return n, ok
	case []any:
		if i <= len(lista) {
			n, ok := lista[i-1].(float64)
			return n, ok
		}
	}
	return 0, false
}

// beneficioDeItem es ActivityBuff.GetBenefitCondition para un "desc": el
// ítem de su benefit_condition (un número), 0 sin él.
func beneficioDeItem(fila map[string]any) float64 {
	switch v := fila["benefit_condition"].(type) {
	case string:
		n, err := strconv.Atoi(v)
		if err == nil {
			return float64(n)
		}
	case float64:
		return v
	}
	return 0
}

