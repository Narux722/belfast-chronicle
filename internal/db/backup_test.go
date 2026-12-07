package db

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestMotor_CopiaEnCaliente: una copia hecha mientras otra conexión escribe
// sin parar abre, pasa la comprobación de integridad y es de un solo
// momento: cada transacción (dos filas que van juntas) está entera o no está.
// Al cerrar la base queda en un solo archivo, sin registro de escritura
// pendiente.
func TestMotor_CopiaEnCaliente(t *testing.T) {
	dir := t.TempDir()
	origen := filepath.Join(dir, "belfast.db")
	store, err := Open(origen)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.conn.Exec("CREATE TABLE rafaga (lote INTEGER NOT NULL, parte INTEGER NOT NULL)"); err != nil {
		t.Fatal(err)
	}

	// la ráfaga: cada transacción pone las dos partes de un lote
	var parar atomic.Bool
	var lotes atomic.Int64
	var escritor sync.WaitGroup
	escritor.Add(1)
	go func() {
		defer escritor.Done()
		for lote := int64(1); !parar.Load(); lote++ {
			err := store.InTx(context.Background(), func(q *Queries) error {
				for parte := 1; parte <= 2; parte++ {
					if _, err := q.db.ExecContext(context.Background(), "INSERT INTO rafaga (lote, parte) VALUES (?, ?)", lote, parte); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				t.Errorf("la ráfaga falló en el lote %d: %v", lote, err)
				return
			}
			lotes.Store(lote)
		}
	}()
	for lotes.Load() < 20 { // la copia empieza con la ráfaga en marcha
		time.Sleep(time.Millisecond)
	}
	antes := lotes.Load()
	copia := filepath.Join(dir, "copia", "belfast.db")
	if err := os.MkdirAll(filepath.Dir(copia), 0o755); err != nil {
		t.Fatal(err)
	}
	tam, err := Backup(context.Background(), origen, copia)
	despues := lotes.Load()
	parar.Store(true)
	escritor.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if tam <= 0 {
		t.Fatalf("la copia mide %d bytes", tam)
	}

	leer, err := sql.Open("sqlite", "file:"+copia+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer leer.Close()
	var filas, enteros, mayor int64
	if err := leer.QueryRow("SELECT count(*), count(DISTINCT lote), coalesce(max(lote), 0) FROM rafaga").Scan(&filas, &enteros, &mayor); err != nil {
		t.Fatal(err)
	}
	if filas != 2*enteros {
		t.Fatalf("la copia tiene %d filas de %d lotes: un lote quedó a medias", filas, enteros)
	}
	if enteros != mayor {
		t.Fatalf("la copia tiene %d lotes y el mayor es %d: faltan lotes del medio", enteros, mayor)
	}
	// es de un momento entre el comienzo y el fin de la copia
	if mayor < antes || mayor > despues+1 {
		t.Fatalf("la copia llega al lote %d; al empezar iban %d y al terminar %d", mayor, antes, despues)
	}
	for _, sufijo := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(copia + sufijo); err == nil {
			t.Fatalf("la copia dejó un archivo %s: tiene que ser un solo archivo", sufijo)
		}
	}

	// una copia no pisa otra
	if _, err := Backup(context.Background(), origen, copia); err == nil {
		t.Fatal("una segunda copia sobre el mismo archivo no falló")
	}

	// el cierre deja la base en un solo archivo
	ocupada, err := store.Close()
	if err != nil || ocupada {
		t.Fatalf("cierre: ocupada %v, error %v", ocupada, err)
	}
	if info, err := os.Stat(origen + "-wal"); err == nil && info.Size() != 0 {
		t.Fatalf("después de cerrar quedan %d bytes en el registro de escritura", info.Size())
	}
	// y vuelve a abrir con todo lo escrito
	otra, err := Open(origen)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	if err := otra.conn.QueryRow("SELECT count(DISTINCT lote) FROM rafaga").Scan(&total); err != nil {
		t.Fatal(err)
	}
	otra.Close()
	if total != lotes.Load() {
		t.Fatalf("al reabrir hay %d lotes y se escribieron %d", total, lotes.Load())
	}
}

// TestMotor_CopiaSinMigrar: la copia no aplica migraciones a la base de
// origen, así un binario más nuevo puede copiar la base de un servidor más
// viejo que está corriendo.
func TestMotor_CopiaSinMigrar(t *testing.T) {
	dir := t.TempDir()
	origen := filepath.Join(dir, "vieja.db")
	conn, err := sql.Open("sqlite", "file:"+origen+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec("CREATE TABLE algo (n INTEGER); INSERT INTO algo VALUES (7)"); err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	copia := filepath.Join(dir, "copia.db")
	if _, err := Backup(context.Background(), origen, copia); err != nil {
		t.Fatal(err)
	}
	var version, tablas int
	if err := conn.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table'").Scan(&tablas); err != nil {
		t.Fatal(err)
	}
	if version != 0 || tablas != 1 {
		t.Fatalf("la base de origen cambió: versión %d, %d tablas", version, tablas)
	}
	if _, err := Backup(context.Background(), filepath.Join(dir, "no-existe.db"), filepath.Join(dir, "otra.db")); err == nil {
		t.Fatal("copiar una base que no existe no falló")
	}
	if _, err := os.Stat(filepath.Join(dir, "no-existe.db")); err == nil {
		t.Fatal("copiar una base que no existe la creó")
	}
}
