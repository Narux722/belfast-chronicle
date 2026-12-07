//go:build !core

package game

import (
	"testing"
)

// TestLocal_Afinidad_Secretaria: lo que gana la secretaria principal en dos
// períodos (2,00 en el motor) pasa por el multiplicador de la capa.
func TestLocal_Afinidad_Secretaria(t *testing.T) {
	antes, despues := secretariaTrasDosPeriodos(t)
	if esperado := min(antes+localAffinityGain(200), secretaryAffinityCap); despues != esperado {
		t.Errorf("secretaria: %d -> %d, se esperaba %d", antes, despues, esperado)
	}
}
