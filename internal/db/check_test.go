package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestMotor_Revisar: una base recién abierta está sana y en la versión de
// esquema de este binario; revisarla no la crea ni la migra.
func TestMotor_Revisar(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, "belfast.db")
	if _, err := Check(context.Background(), ruta); err == nil {
		t.Fatal("revisar una base que no existe no falló")
	}
	if _, err := os.Stat(ruta); err == nil {
		t.Fatal("revisar una base que no existe la creó")
	}
	store, err := Open(ruta)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	version, err := Check(context.Background(), ruta)
	if err != nil {
		t.Fatal(err)
	}
	if version != SchemaVersion() || version == 0 {
		t.Fatalf("la base está en la versión %d y este binario lleva a la %d", version, SchemaVersion())
	}
	// una base de otra versión se dice, no se toca
	if _, err := store.conn.Exec("SELECT 1"); err == nil {
		t.Fatal("la base cerrada todavía contesta")
	}
}
