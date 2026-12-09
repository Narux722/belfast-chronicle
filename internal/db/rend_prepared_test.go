package db

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

func abrirPrueba(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "prueba.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.conn.Close() })
	return store
}

// guardadas dice cuántas sentencias preparadas guarda la base y si una es la
// de ese texto.
func guardadas(store *Store, texto string) (int, bool) {
	_, esta := store.stmts.bySQL.Load(texto)
	return int(store.stmts.count.Load()), esta
}

// TestRend_SQL_SentenciasPreparadas: las consultas corren por una sentencia
// preparada una vez por texto, fuera y dentro de una transacción, y dan lo
// mismo que sin ella: una transacción ve lo que escribió y no deja nada si se
// deshace, las sentencias sirven para todas las transacciones que siguen sin
// acumularse, siguen andando después de un cambio del esquema, un texto con
// varias sentencias corre entero sin guardarse y uno que no se puede preparar
// da el error de la consulta.
func TestRend_SQL_SentenciasPreparadas(t *testing.T) {
	store := abrirPrueba(t)
	ctx := context.Background()
	q := store.Queries
	const (
		insertar = `INSERT INTO prueba_rend (valor) VALUES (?)`
		contar   = `SELECT COUNT(*) FROM prueba_rend`
		listar   = `SELECT id, valor FROM prueba_rend WHERE id > ? ORDER BY id`
	)
	cuenta := func(db DBTX) int {
		t.Helper()
		var n int
		if err := db.QueryRowContext(ctx, contar).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := q.db.ExecContext(ctx, `CREATE TABLE prueba_rend (id INTEGER PRIMARY KEY, valor TEXT)`); err != nil {
		t.Fatal(err)
	}
	antes, _ := guardadas(store, insertar)
	for i := range 50 {
		if _, err := q.db.ExecContext(ctx, insertar, fmt.Sprint("fila ", i)); err != nil {
			t.Fatal(err)
		}
	}
	if n, esta := guardadas(store, insertar); !esta || n != antes+1 {
		t.Fatalf("50 veces el mismo texto: %d sentencias guardadas (había %d), la del texto: %v", n, antes, esta)
	}
	if n := cuenta(q.db); n != 50 {
		t.Fatalf("%d filas, esperaba 50", n)
	}
	filas, err := q.db.QueryContext(ctx, listar, 45)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int
	for filas.Next() {
		var id int
		var valor string
		if err := filas.Scan(&id, &valor); err != nil {
			t.Fatal(err)
		}
		if valor != fmt.Sprint("fila ", id-1) {
			t.Errorf("fila %d: %q", id, valor)
		}
		ids = append(ids, id)
	}
	if err := filas.Close(); err != nil || fmt.Sprint(ids) != "[46 47 48 49 50]" {
		t.Fatalf("lista: %v (%v)", ids, err)
	}

	// una transacción ve lo que escribió, con los mismos textos, y deshecha no deja nada
	deshacer := errors.New("deshacer")
	err = store.InTx(ctx, func(tx *Queries) error {
		for range 3 {
			if _, err := tx.db.ExecContext(ctx, insertar, "en la transacción"); err != nil {
				return err
			}
		}
		if n := cuenta(tx.db); n != 53 {
			t.Errorf("dentro de la transacción: %d filas, esperaba 53", n)
		}
		return deshacer
	})
	if !errors.Is(err, deshacer) {
		t.Fatal(err)
	}
	if n := cuenta(q.db); n != 50 {
		t.Fatalf("después de deshacer: %d filas, esperaba 50", n)
	}

	// muchas transacciones con los mismos textos: las sentencias no se acumulan
	estables, _ := guardadas(store, insertar)
	for i := range 300 {
		if err := store.InTx(ctx, func(tx *Queries) error {
			if _, err := tx.db.ExecContext(ctx, insertar, "otra"); err != nil {
				return err
			}
			if n := cuenta(tx.db); n != 51+i {
				t.Errorf("transacción %d: %d filas", i, n)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := guardadas(store, insertar); n != estables {
		t.Errorf("300 transacciones dejaron %d sentencias guardadas, había %d", n, estables)
	}

	// un cambio del esquema: las sentencias guardadas siguen andando
	if _, err := q.db.ExecContext(ctx, `ALTER TABLE prueba_rend ADD COLUMN extra INTEGER NOT NULL DEFAULT 7`); err != nil {
		t.Fatal(err)
	}
	if _, err := q.db.ExecContext(ctx, insertar, "después del cambio"); err != nil {
		t.Fatalf("la sentencia guardada después de un cambio del esquema: %v", err)
	}
	if n := cuenta(q.db); n != 351 {
		t.Fatalf("%d filas, esperaba 351", n)
	}

	// varias sentencias en un texto: corren todas y el texto no se guarda
	const dos = `INSERT INTO prueba_rend (valor) VALUES ('a'); INSERT INTO prueba_rend (valor) VALUES ('b')`
	if _, err := q.db.ExecContext(ctx, dos); err != nil {
		t.Fatal(err)
	}
	if err := store.InTx(ctx, func(tx *Queries) error {
		_, err := tx.db.ExecContext(ctx, dos)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n := cuenta(q.db); n != 355 {
		t.Errorf("dos sentencias en un texto, fuera y dentro de una transacción: %d filas, esperaba 355", n)
	}
	if _, esta := guardadas(store, dos); esta {
		t.Error("se guardó un texto con dos sentencias")
	}

	// un texto que no se puede preparar: el error de la consulta, y no se guarda
	const mala = `SELECT nada FROM tabla_que_no_existe WHERE id = ?`
	if _, err := q.db.ExecContext(ctx, mala, 1); err == nil {
		t.Error("una consulta a una tabla que no existe no dio error")
	}
	var nada int
	if err := q.db.QueryRowContext(ctx, mala, 1).Scan(&nada); err == nil {
		t.Error("una consulta a una tabla que no existe no dio error (una fila)")
	}
	if err := store.InTx(ctx, func(tx *Queries) error {
		_, err := tx.db.QueryContext(ctx, mala, 1)
		return err
	}); err == nil {
		t.Error("una consulta a una tabla que no existe no dio error (en una transacción)")
	}
	if _, esta := guardadas(store, mala); esta {
		t.Error("se guardó un texto que no se puede preparar")
	}
	// y la base sigue andando después de esos errores
	if n := cuenta(q.db); n != 355 {
		t.Errorf("después de los errores: %d filas", n)
	}
}

// TestRend_SQL_PreparadasALaVez: lecturas y transacciones a la vez por las
// mismas sentencias guardadas dan la cuenta justa.
func TestRend_SQL_PreparadasALaVez(t *testing.T) {
	store := abrirPrueba(t)
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE prueba_rend (id INTEGER PRIMARY KEY, valor TEXT)`); err != nil {
		t.Fatal(err)
	}
	const (
		insertar = `INSERT INTO prueba_rend (valor) VALUES (?)`
		contar   = `SELECT COUNT(*) FROM prueba_rend`
	)
	var grupo sync.WaitGroup
	errores := make(chan error, 16)
	for range 16 {
		grupo.Add(1)
		go func() {
			defer grupo.Done()
			for range 25 {
				if err := store.InTx(ctx, func(tx *Queries) error {
					if _, err := tx.db.ExecContext(ctx, insertar, "x"); err != nil {
						return err
					}
					var n int
					return tx.db.QueryRowContext(ctx, contar).Scan(&n)
				}); err != nil {
					errores <- err
					return
				}
				var n int
				if err := store.Queries.db.QueryRowContext(ctx, contar).Scan(&n); err != nil {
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
	var n int
	if err := store.Queries.db.QueryRowContext(ctx, contar).Scan(&n); err != nil || n != 400 {
		t.Fatalf("%d filas (%v), esperaba 400", n, err)
	}
}

// TestRend_SQL_TopeDeSentencias: las sentencias guardadas tienen un tope, para
// los textos que se escriben para la cantidad de valores que llevan; pasado
// el tope un texto nuevo corre igual, sin guardarse.
func TestRend_SQL_TopeDeSentencias(t *testing.T) {
	store := abrirPrueba(t)
	ctx := context.Background()
	inicial, _ := guardadas(store, "")
	for i := inicial; i < maxStatements+10; i++ {
		var uno int
		if err := store.Queries.db.QueryRowContext(ctx, fmt.Sprintf("SELECT %d", i)).Scan(&uno); err != nil || uno != i {
			t.Fatalf("texto %d: %d, %v", i, uno, err)
		}
	}
	if n, _ := guardadas(store, ""); n != maxStatements {
		t.Fatalf("%d sentencias guardadas, el tope es %d", n, maxStatements)
	}
}

// BenchmarkRend_SQL_EscritoresALaVez: transacciones cortas que escriben,
// desde cuatro lugares a la vez, como los pedidos de un cliente y el trabajo
// de fondo del servidor. El tiempo es el de una transacción.
func BenchmarkRend_SQL_EscritoresALaVez(b *testing.B) {
	store, err := Open(filepath.Join(b.TempDir(), "prueba.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer store.conn.Close()
	ctx := context.Background()
	if _, err := store.Queries.db.ExecContext(ctx, `CREATE TABLE prueba_rend (id INTEGER PRIMARY KEY, valor INTEGER)`); err != nil {
		b.Fatal(err)
	}
	if _, err := store.Queries.db.ExecContext(ctx, `INSERT INTO prueba_rend (id, valor) VALUES (1, 0)`); err != nil {
		b.Fatal(err)
	}
	b.SetParallelism(4)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if err := store.InTx(ctx, func(tx *Queries) error {
				_, err := tx.db.ExecContext(ctx, `UPDATE prueba_rend SET valor = valor + 1 WHERE id = 1`)
				return err
			}); err != nil {
				b.Error(err)
				return
			}
		}
	})
}
