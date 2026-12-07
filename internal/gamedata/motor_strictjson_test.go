package gamedata

import (
	"strings"
	"testing"
)

// TestMotor_JSONEstricto: DecodeStrict lee un archivo de configuración, deja
// pasar las claves de nota ("_comment", a cualquier profundidad) y rechaza
// una clave que la estructura no tiene, nombrándola.
func TestMotor_JSONEstricto(t *testing.T) {
	type opcion struct {
		Enabled bool `json:"enabled"`
		Count   int  `json:"count"`
	}
	type config struct {
		Enabled bool              `json:"enabled"`
		Options map[string]opcion `json:"options"`
		List    []opcion          `json:"list"`
	}
	var bien config
	err := DecodeStrict([]byte(`{"_comment": "una nota", "enabled": true,
		"options": {"a": {"_comment": ["otra", "nota"], "enabled": true, "count": 3}},
		"list": [{"_nota": 1, "count": 2}]}`), &bien)
	if err != nil || !bien.Enabled || bien.Options["a"].Count != 3 || len(bien.List) != 1 || bien.List[0].Count != 2 {
		t.Fatalf("un archivo bien escrito: %v, %+v", err, bien)
	}
	for nombre, texto := range map[string]string{
		"arriba":     `{"enabled": true, "enabeld": true}`,
		"en un mapa": `{"options": {"a": {"cuont": 3}}}`,
		"en lista":   `{"list": [{"count": 1, "extra": 2}]}`,
	} {
		var mal config
		err := DecodeStrict([]byte(texto), &mal)
		if err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Errorf("clave mal escrita %s: %v, se esperaba el rechazo", nombre, err)
		}
	}
	var roto config
	if err := DecodeStrict([]byte(`{"enabled": tru`), &roto); err == nil {
		t.Error("un JSON roto pasó")
	}
}
