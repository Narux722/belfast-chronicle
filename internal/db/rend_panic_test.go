package db

import (
	"context"
	"testing"
	"time"
)

// TestMotor_Panico_NoDejaLaTransaccionAbierta: un pánico dentro de una
// transacción la deshace. Sin eso quedaba abierta con el candado de
// escritura tomado, y cada transacción siguiente esperaba el tope y fallaba:
// el servidor seguía andando sin poder guardar nada.
func TestMotor_Panico_NoDejaLaTransaccionAbierta(t *testing.T) {
	store := abrirPrueba(t)
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE prueba_panico (valor TEXT)`); err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("el pánico no salió de la transacción")
			}
		}()
		store.InTx(ctx, func(tx *Queries) error {
			if _, err := tx.db.ExecContext(ctx, `INSERT INTO prueba_panico (valor) VALUES ('a medias')`); err != nil {
				t.Fatal(err)
			}
			panic("a propósito")
		})
	}()
	inicio := time.Now()
	if err := store.InTx(ctx, func(tx *Queries) error {
		_, err := tx.db.ExecContext(ctx, `INSERT INTO prueba_panico (valor) VALUES ('entera')`)
		return err
	}); err != nil {
		t.Fatalf("la transacción siguiente a un pánico: %v", err)
	}
	if tardo := time.Since(inicio); tardo > time.Second {
		t.Errorf("la transacción siguiente esperó %s: el candado seguía tomado", tardo)
	}
	var filas int
	var valor string
	if err := store.Queries.db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(valor) FROM prueba_panico`).Scan(&filas, &valor); err != nil || filas != 1 || valor != "entera" {
		t.Fatalf("%d filas, %q (%v): lo escrito antes del pánico tenía que deshacerse", filas, valor, err)
	}
}
