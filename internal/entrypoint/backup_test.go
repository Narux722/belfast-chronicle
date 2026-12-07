package entrypoint

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/region"
)

// TestMotor_Backup: `belfast backup --to <carpeta>` deja, con la base abierta
// por un servidor, la base en un solo archivo que abre, las configuraciones
// del servidor con sus subcarpetas y el binario; no pisa una copia anterior, y
// con --only-db deja la base sola.
func TestMotor_Backup(t *testing.T) {
	dir := t.TempDir()
	datos := filepath.Join(dir, "data")
	t.Setenv("BELFAST_DATA", datos)
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	for ruta, texto := range map[string]string{
		"EN/server/uno.json":         `{"enabled": true}`,
		"EN/server/overlay/dos.json": `{"1": {}}`,
		"EN/ShareCfg/tabla.json":     `{}`,
	} {
		archivo := filepath.Join(datos, filepath.FromSlash(ruta))
		if err := os.MkdirAll(filepath.Dir(archivo), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(archivo, []byte(texto), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := filepath.Join(dir, "cache", "belfast.db")
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(base) // queda abierta, como con el servidor corriendo
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	destino := filepath.Join(dir, "copia")
	lineas, err := runBackup(base, destino, false)
	if err != nil {
		t.Fatalf("%v (%v)", err, lineas)
	}
	if len(lineas) != 3 {
		t.Fatalf("el comando dijo %d cosas, van 3: %v", len(lineas), lineas)
	}
	copia, err := sql.Open("sqlite", "file:"+filepath.Join(destino, "belfast.db")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	var tablas int
	err = copia.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table'").Scan(&tablas)
	copia.Close()
	if err != nil || tablas == 0 {
		t.Fatalf("la copia de la base no abre o está vacía: %d tablas, %v", tablas, err)
	}
	for _, ruta := range []string{"server/uno.json", "server/overlay/dos.json"} {
		if _, err := os.Stat(filepath.Join(destino, filepath.FromSlash(ruta))); err != nil {
			t.Fatalf("falta %s en la copia: %v", ruta, err)
		}
	}
	if _, err := os.Stat(filepath.Join(destino, "ShareCfg")); err == nil {
		t.Fatal("la copia se llevó las tablas del juego: van solo las configuraciones del servidor")
	}
	binario, _ := os.Executable()
	if info, err := os.Stat(filepath.Join(destino, filepath.Base(binario))); err != nil || info.Size() == 0 {
		t.Fatalf("falta el binario en la copia: %v", err)
	}

	// una copia no pisa otra
	if _, err := runBackup(base, destino, false); err == nil {
		t.Fatal("una segunda copia en la misma carpeta no falló")
	}

	sola := filepath.Join(dir, "sola")
	lineas, err = runBackup(base, sola, true)
	if err != nil || len(lineas) != 1 {
		t.Fatalf("--only-db: %v, %v", err, lineas)
	}
	entradas, err := os.ReadDir(sola)
	if err != nil || len(entradas) != 1 || entradas[0].Name() != "belfast.db" {
		t.Fatalf("--only-db dejó %v (%v)", entradas, err)
	}
}
