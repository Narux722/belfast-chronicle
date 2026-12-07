package gamedata

// El conteo de filas cambiadas del log de arranque.

import (
	"encoding/json"
	"testing"
)

// TestMotor_Overrides_Conteo: una regla que solo agrega filas (el overlay) no
// cuenta como cambio de las filas que no toca; una con Set cuenta las suyas.
func TestMotor_Overrides_Conteo(t *testing.T) {
	raw := []byte(`{"1": {"id": 1, "a": 1}, "2": {"id": 2, "a": 2}, "3": {"id": 3, "a": 3}}`)
	overlay := Rule{Comment: "overlay", Add: map[string]json.RawMessage{"4": json.RawMessage(`{"id": 4, "a": 4}`)}, replace: true}
	set := Rule{IDs: []uint32{2}, Set: map[string]json.RawMessage{"a": json.RawMessage(`20`)}}
	_, added, changed, err := applyRules("prueba", raw, []Rule{overlay})
	if err != nil || added != 1 || changed != 0 {
		t.Errorf("solo el overlay: %d agregadas, %d cambiadas (%v); se esperaba 1 y 0", added, changed, err)
	}
	out, added, changed, err := applyRules("prueba", raw, []Rule{overlay, set})
	if err != nil || added != 1 || changed != 1 {
		t.Errorf("overlay y un set: %d agregadas, %d cambiadas (%v); se esperaba 1 y 1", added, changed, err)
	}
	var rows map[string]map[string]int
	if json.Unmarshal(out, &rows) != nil || rows["2"]["a"] != 20 || rows["4"]["a"] != 4 {
		t.Errorf("filas: %s", out)
	}
}
