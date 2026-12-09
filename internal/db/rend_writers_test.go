package db

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestRend_SQL_EscritoresEnFila: las transacciones de este proceso escriben
// de a una, sin pisarse: mientras una corre ninguna otra empezó, las
// escrituras sueltas esperan su turno igual, y todas terminan con la cuenta
// justa.
func TestRend_SQL_EscritoresEnFila(t *testing.T) {
	store := abrirPrueba(t)
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE prueba_fila (id INTEGER PRIMARY KEY, valor INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Queries.db.ExecContext(ctx, `INSERT INTO prueba_fila (id, valor) VALUES (1, 0)`); err != nil {
		t.Fatal(err)
	}
	var dentro, juntas atomic.Int32
	var grupo sync.WaitGroup
	errores := make(chan error, 64)
	for i := range 12 {
		grupo.Add(1)
		go func() {
			defer grupo.Done()
			for range 20 {
				if i%4 == 3 { // una escritura suelta, fuera de una transacción
					if _, err := store.Queries.db.ExecContext(ctx, `UPDATE prueba_fila SET valor = valor + 1 WHERE id = 1`); err != nil {
						errores <- err
						return
					}
					continue
				}
				if err := store.InTx(ctx, func(tx *Queries) error {
					if dentro.Add(1) > 1 {
						juntas.Add(1)
					}
					defer dentro.Add(-1)
					_, err := tx.db.ExecContext(ctx, `UPDATE prueba_fila SET valor = valor + 1 WHERE id = 1`)
					return err
				}); err != nil {
					errores <- err
					return
				}
			}
		}()
	}
	grupo.Wait()
	close(errores)
	for err := range errores {
		t.Fatal(err)
	}
	if n := juntas.Load(); n != 0 {
		t.Errorf("%d veces hubo dos transacciones adentro a la vez", n)
	}
	var valor int
	if err := store.Queries.db.QueryRowContext(ctx, `SELECT valor FROM prueba_fila WHERE id = 1`).Scan(&valor); err != nil || valor != 240 {
		t.Fatalf("valor %d (%v), esperaba 240", valor, err)
	}
}

// TestRend_SQL_ElTurnoNoEsperaParaSiempre: una transacción empezada dentro de
// otra no puede entrar nunca (la de afuera tiene el candado de escritura).
// El turno no la deja colgada: pasado su tope sigue sin él, y es SQLite el
// que la rechaza, como antes.
func TestRend_SQL_ElTurnoNoEsperaParaSiempre(t *testing.T) {
	if testing.Short() {
		t.Skip("espera el tope de SQLite para el candado (5 s)")
	}
	store := abrirPrueba(t)
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE prueba_fila (valor INTEGER)`); err != nil {
		t.Fatal(err)
	}
	tope := turnWait
	turnWait = 200 * time.Millisecond
	defer func() { turnWait = tope }()
	inicio := time.Now()
	var errAdentro error
	err := store.InTx(ctx, func(tx *Queries) error {
		if _, err := tx.db.ExecContext(ctx, `INSERT INTO prueba_fila (valor) VALUES (1)`); err != nil {
			return err
		}
		errAdentro = store.InTx(ctx, func(otra *Queries) error {
			_, err := otra.db.ExecContext(ctx, `INSERT INTO prueba_fila (valor) VALUES (2)`)
			return err
		})
		return nil
	})
	if err != nil {
		t.Fatalf("la transacción de afuera: %v", err)
	}
	if errAdentro == nil {
		t.Error("una transacción dentro de otra entró: tenía que rechazarla SQLite")
	}
	if tardo := time.Since(inicio); tardo > 20*time.Second {
		t.Errorf("tardó %s: el turno la dejó esperando de más", tardo)
	}
	var filas int
	if err := store.Queries.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM prueba_fila`).Scan(&filas); err != nil || filas != 1 {
		t.Fatalf("%d filas (%v), esperaba solo la de afuera", filas, err)
	}
}
