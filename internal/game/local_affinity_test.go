//go:build !core

package game

import "testing"

// TestLocal_Afinidad_PorTres: con affinity.json la ganancia se multiplica y el
// juego ve los regalos multiplicados.
func TestLocal_Afinidad_PorTres(t *testing.T) {
	if affinityLayer() <= 1 {
		t.Skip("capa de afinidad apagada")
	}
	if got := localAffinityGain(100); got != uint32(100*affinityLayer()) {
		t.Errorf("ganancia de 100: %d", got)
	}
	filas := map[string]map[string]map[string]any{}
	clientSyncRows(func(table, key, field string, value any) {
		if filas[table] == nil {
			filas[table] = map[string]map[string]any{}
		}
		if filas[table][key] == nil {
			filas[table][key] = map[string]any{}
		}
		filas[table][key][field] = value
	})
	arg, ok := filas["item_data_statistics"]["180002"]["usage_arg"].([]uint32)
	if !ok || len(arg) != 2 || arg[1] != localAffinityGain(100) {
		t.Errorf("regalo 180002 en el juego: %v", filas["item_data_statistics"]["180002"])
	}
}

// TestLocal_Afinidad_Secretaria: lo que gana la secretaria principal en dos
// períodos (2,00 en el motor) pasa por el multiplicador de la capa.
func TestLocal_Afinidad_Secretaria(t *testing.T) {
	antes, despues := secretariaTrasDosPeriodos(t)
	if esperado := min(antes+localAffinityGain(200), secretaryAffinityCap); despues != esperado {
		t.Errorf("secretaria: %d -> %d, se esperaba %d", antes, despues, esperado)
	}
}
