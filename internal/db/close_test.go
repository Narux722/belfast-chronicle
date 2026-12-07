package db

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMotor_Cierre: al cerrar, lo escrito pasa del registro de escritura al
// archivo de la base, que queda sola, y al reabrir está todo.
func TestMotor_Cierre(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "belfast.db")
	store, err := Open(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.conn.Exec("CREATE TABLE algo (n INTEGER)"); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 200; n++ {
		if _, err := store.conn.Exec("INSERT INTO algo VALUES (?)", n); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(ruta + "-wal"); err != nil || info.Size() == 0 {
		t.Fatalf("antes de cerrar no hay registro de escritura (%v): la prueba no prueba nada", err)
	}
	ocupada, err := store.Close()
	if err != nil || ocupada {
		t.Fatalf("cierre: ocupada %v, error %v", ocupada, err)
	}
	if info, err := os.Stat(ruta + "-wal"); err == nil && info.Size() != 0 {
		t.Fatalf("después de cerrar quedan %d bytes en el registro de escritura", info.Size())
	}
	otra, err := Open(ruta)
	if err != nil {
		t.Fatal(err)
	}
	var filas int
	if err := otra.conn.QueryRow("SELECT count(*) FROM algo").Scan(&filas); err != nil {
		t.Fatal(err)
	}
	otra.Close()
	if filas != 200 {
		t.Fatalf("al reabrir hay %d filas, van 200", filas)
	}
}
