//go:build !core

package game

// Lo que la capa le manda al juego en sus tablas (ClientDerived, lo
// que da `client-tables`) tiene que tener el tipo de la tabla del cliente: el Lua
// del juego no lo convierte (el usage_arg de los libros META mandado
// como lista; MetaQuickTacticsLayer hace tonumber y se cae con nil).

import (
	"encoding/json"
)

// tipoJSON es la clase de un valor como lo ve el Lua del juego.
func tipoJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil || len(raw) == 0 {
		return "?"
	}
	switch raw[0] {
	case '"':
		return "texto"
	case '[', '{':
		return "tabla"
	case 't', 'f':
		return "bool"
	case 'n':
		return "nil"
	}
	return "número"
}

