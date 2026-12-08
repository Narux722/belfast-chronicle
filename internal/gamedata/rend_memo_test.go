package gamedata

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// gamesetEn escribe un gameset de una sola clave en una carpeta de datos nueva
// y la devuelve.
func gamesetEn(t *testing.T, valor string) string {
	t.Helper()
	dir := t.TempDir()
	tabla := filepath.Join(dir, "EN", "ShareCfg")
	if err := os.MkdirAll(tabla, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tabla, "gameset.json"), []byte(`{"prueba":{"key_value":`+valor+`}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestRend_Gameset_LoGuardadoYSuOlvido: el gameset queda guardado para la
// carpeta de datos de la que se leyó. Las tablas no cambian con el servidor
// andando (cambiar datos, reglas o rotación pide reiniciar), así que un
// archivo reescrito no se ve hasta que alguien lo pide con Forget, que es lo
// que hacen las pruebas que reescriben datos; otra carpeta de datos se lee
// siempre de nuevo.
func TestRend_Gameset_LoGuardadoYSuOlvido(t *testing.T) {
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Forget)
	leer := func() uint32 {
		t.Helper()
		valores, err := Gameset()
		if err != nil {
			t.Fatal(err)
		}
		return valores["prueba"]
	}
	dir := gamesetEn(t, "1")
	t.Setenv("BELFAST_DATA", dir)
	Forget()
	if got := leer(); got != 1 {
		t.Fatalf("primera lectura: %d, esperaba 1", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "EN", "ShareCfg", "gameset.json"), []byte(`{"prueba":{"key_value":2}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := leer(); got != 1 {
		t.Errorf("archivo reescrito sin Forget: %d, lo guardado tenía que seguir en 1", got)
	}
	Forget()
	if got := leer(); got != 2 {
		t.Errorf("después de Forget: %d, esperaba el valor nuevo, 2", got)
	}
	// otra carpeta de datos: se lee de ella, sin Forget
	t.Setenv("BELFAST_DATA", gamesetEn(t, "3"))
	if got := leer(); got != 3 {
		t.Errorf("otra carpeta de datos: %d, esperaba 3", got)
	}
	// y al volver a la primera no queda lo de la otra
	t.Setenv("BELFAST_DATA", dir)
	if got := leer(); got != 2 {
		t.Errorf("de vuelta en la primera carpeta: %d, esperaba 2", got)
	}
}
