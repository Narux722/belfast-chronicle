//go:build !core

package game

// Carga de los JSON de la capa:
// cada función en sus cuatro estados.
//
//   - encendido: el JSON real con "enabled": true;
//   - apagado: el JSON real con "enabled": false;
//   - ausente: sin el archivo;
//   - roto: un JSON con un error de sintaxis.
//
// Apagado, ausente y roto dejan la función apagada; roto, además, con su
// error (devuelto por el cargador, que loadGameData registra como
// "LocalConfig", o registrado por el propio cargador).

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// conEnabled es el JSON real de server\<nombre> con "enabled" cambiado (los
// números quedan como están: json.Number).
func conEnabled(t *testing.T, nombre string, on bool) *string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", nombre))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("%s: %v", nombre, err)
	}
	m["enabled"] = on
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return texto(string(out))
}

var jsonRoto = texto(`{"enabled": tru`)

