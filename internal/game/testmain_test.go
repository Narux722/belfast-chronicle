package game

// Ayudas comunes de las pruebas unitarias del paquete.
//
//   - TestMain copia data\ a una carpeta temporal (BELFAST_DATA), así las
//     pruebas pueden cambiar los JSON de server\ sin tocar los reales, y carga
//     los datos una sola vez (región EN, loadGameData).
//   - nuevaBase abre una base temporal con las migraciones; nunca la real.
//   - nuevoComandante crea un comandante como CS_10024.
//   - conConfig cambia un JSON de la capa durante una prueba y lo recarga.
//   - enProcesoAparte corre la prueba en otro proceso con sus propios JSON,
//     para lo que se lee una sola vez (sync.OnceValue).
//   - clienteFalso y enviados capturan lo que un handler manda.
//   - tablaCliente y tablaMotor leen una tabla del cliente (oráculos) y la
//     misma tabla como la cargó el motor.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protocol"
	"github.com/ggmolly/belfast/internal/region"
)

// datosReales es data\ del repo, relativo a internal\game (donde corre go test).
const datosReales = "../../data"

// envHijo lleva, a la prueba que corre en otro proceso, los JSON de server\
// que tiene que ver (enProcesoAparte): archivo -> contenido, null = ausente.
const envHijo = "BELFAST_PRUEBA_HIJO"

// envPadre lleva, a esa prueba, la copia de data\ del proceso que la corre:
// sus tablas se enlazan en lugar de copiarse otra vez (son 90 MB por proceso).
const envPadre = "BELFAST_PRUEBA_PADRE"

var (
	// datosPrueba es la copia de data\ que usan las pruebas (BELFAST_DATA).
	datosPrueba string
	// esHijo dice si este proceso es una prueba corrida por enProcesoAparte.
	esHijo bool
	// cargaDatos es cuánto tardó loadGameData, para la prueba de humo.
	cargaDatos time.Duration
)

func TestMain(m *testing.M) {
	os.Exit(correrPruebas(m))
}

func correrPruebas(m *testing.M) int {
	// las comisiones urgentes salen al azar después de una batalla: apagadas,
	// para que los avisos de una batalla sean siempre los mismos (la prueba
	// de las urgentes las prende)
	urgentCommissionRoll = func() bool { return false }
	dir, err := os.MkdirTemp("", "belfast-pruebas-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "TestMain:", err)
		return 1
	}
	defer os.RemoveAll(dir)
	if err := copiarDatos(datosReales, dir, os.Getenv(envPadre)); err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: copia de data:", err)
		return 1
	}
	// BELFAST_PRUEBA_ROTACION: otro event_rotation.json para la copia (probar
	// una propuesta de rotaciones sin tocar la real; T10)
	if otra := os.Getenv("BELFAST_PRUEBA_ROTACION"); otra != "" {
		if err := copiarArchivo(otra, filepath.Join(dir, "EN", "server", "event_rotation.json")); err != nil {
			fmt.Fprintln(os.Stderr, "TestMain: BELFAST_PRUEBA_ROTACION:", err)
			return 1
		}
	}
	datosPrueba = dir
	if raw := os.Getenv(envHijo); raw != "" {
		esHijo = true
		var archivos map[string]*string
		if err := json.Unmarshal([]byte(raw), &archivos); err != nil {
			fmt.Fprintln(os.Stderr, "TestMain:", envHijo, err)
			return 1
		}
		for nombre, contenido := range archivos {
			if err := escribirServer(nombre, contenido); err != nil {
				fmt.Fprintln(os.Stderr, "TestMain:", err)
				return 1
			}
		}
	}
	os.Setenv("BELFAST_DATA", dir)
	if err := region.Set("EN"); err != nil {
		fmt.Fprintln(os.Stderr, "TestMain:", err)
		return 1
	}
	inicio := time.Now()
	if err := loadGameData(); err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: loadGameData:", err)
		return 1
	}
	cargaDatos = time.Since(inicio)
	return m.Run()
}

// copiarDatos copia versions.json y la región EN de data\ a dst. Los JSON de
// las tablas no cambian en las pruebas, pero se copian igual: un enlace duro
// compartiría el archivo con el real. Con padre (la copia de otro proceso de
// pruebas), las tablas se enlazan a las de esa copia, que no es la real, y
// solo server\ se copia, porque es lo que cada proceso reescribe.
func copiarDatos(src, dst, padre string) error {
	if err := copiarArchivo(filepath.Join(src, "versions.json"), filepath.Join(dst, "versions.json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	base := filepath.Join(src, "EN")
	return filepath.WalkDir(base, func(ruta string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, ruta)
		if err != nil {
			return err
		}
		destino := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(destino, 0o755)
		}
		if padre != "" && esTabla(rel) && os.Link(filepath.Join(padre, rel), destino) == nil {
			return nil
		}
		return copiarArchivo(ruta, destino)
	})
}

// esTabla dice si un archivo de data\ (ruta relativa) es una tabla del
// juego: las de ShareCfg y sharecfgdata, que ninguna prueba escribe.
func esTabla(rel string) bool {
	partes := strings.Split(filepath.ToSlash(rel), "/")
	return len(partes) == 3 && (partes[1] == "ShareCfg" || partes[1] == "sharecfgdata")
}

func copiarArchivo(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// rutaServer es un JSON de server\ en la copia de las pruebas.
func rutaServer(nombre string) (string, error) {
	if nombre == "" || strings.ContainsAny(nombre, `/\`) || strings.Contains(nombre, "..") {
		return "", fmt.Errorf("conConfig: %q no es un archivo de server\\", nombre)
	}
	return filepath.Join(datosPrueba, "EN", "server", nombre), nil
}

// escribirServer escribe un JSON de server\ en la copia (nil: lo borra).
func escribirServer(nombre string, contenido *string) error {
	ruta, err := rutaServer(nombre)
	if err != nil {
		return err
	}
	if contenido == nil {
		if err := os.Remove(ruta); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return os.WriteFile(ruta, []byte(*contenido), 0o644)
}

// texto es un contenido de conConfig; ausente borra el archivo.
func texto(s string) *string { return &s }

var ausente *string

// hoyDelServidor es la fecha de hoy en el reloj del servidor, como la escribe
// `events use`: la de Windows va adelantada a la zona del servidor de 00:00 a
// 04:00 (UTC-3 frente a UTC-7) y una rotación activada "hoy" quedaba cerrada
// hasta su medianoche (cinco pruebas fallaban a esa hora).
func hoyDelServidor() string {
	return time.Now().In(gamedata.Zone()).Format(time.DateOnly)
}

// conConfig cambia server\<nombre> durante la prueba, lo vuelve a leer con
// cargar (la función que lo lee; nil si no hace falta) y devuelve su error. Al
// terminar deja el archivo como estaba y lo vuelve a leer. Lo que se lee una
// sola vez (sync.OnceValue) necesita enProcesoAparte.
func conConfig(t *testing.T, nombre string, contenido *string, cargar func() error) error {
	t.Helper()
	ruta, err := rutaServer(nombre)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(ruta)
	existia := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := escribirServer(nombre, contenido); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if existia {
			os.WriteFile(ruta, original, 0o644)
		} else {
			os.Remove(ruta)
		}
		gamedata.Forget() // lo guardado de las tablas se leyó con el archivo cambiado
		if cargar != nil {
			cargar()
		}
	})
	gamedata.Forget() // una regla del archivo puede tocar una tabla ya leída
	if cargar == nil {
		return nil
	}
	return cargar()
}

// enProcesoAparte corre la prueba en otro proceso cuyo server\ tiene estos
// archivos (nil: ausente) desde el arranque, así lo que se lee una sola vez
// los ve. En el proceso de la prueba devuelve false (la prueba termina ahí);
// en el otro, true: la prueba sigue con sus comprobaciones. Con -short se saltea.
//
//	if !enProcesoAparte(t, map[string]*string{"chapter_stars.json": texto(`{"enabled":false}`)}) {
//		return
//	}
func enProcesoAparte(t *testing.T, archivos map[string]*string) bool {
	t.Helper()
	if esHijo {
		return true
	}
	if testing.Short() {
		t.Skip("corre en otro proceso: solo en la suite completa (sin -short)")
	}
	raw, err := json.Marshal(archivos)
	if err != nil {
		t.Fatal(err)
	}
	var partes []string
	for _, parte := range strings.Split(t.Name(), "/") {
		partes = append(partes, "^"+regexp.QuoteMeta(parte)+"$")
	}
	cmd := exec.Command(os.Args[0], "-test.run="+strings.Join(partes, "/"), "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), envHijo+"="+string(raw), envPadre+"="+datosPrueba)
	salida, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("la prueba en otro proceso falló (%v):\n%s", err, salida)
	}
	if !strings.Contains(string(salida), "--- PASS: "+t.Name()) {
		t.Fatalf("la prueba en otro proceso no corrió:\n%s", salida)
	}
	return false
}

// nuevaBase abre una base vacía en una carpeta temporal, con las migraciones.
func nuevaBase(t testing.TB) *db.Store {
	t.Helper()
	return abrirBase(t, filepath.Join(t.TempDir(), "belfast.db"))
}

// abrirBase abre la base de ruta (con las migraciones) y la cierra al final de
// la prueba; ruta tiene que estar en una carpeta temporal.
func abrirBase(t testing.TB, ruta string) *db.Store {
	t.Helper()
	store, err := db.Open(ruta)
	if err != nil {
		t.Fatal(err)
	}
	// db.Store no tiene Close: la conexión se cierra
	// por reflexión, si no Windows no deja borrar la carpeta temporal
	t.Cleanup(func() {
		conn := reflect.ValueOf(store).Elem().FieldByName("conn")
		(*sql.DB)(conn.UnsafePointer()).Close()
	})
	return store
}

// nuevoJuego es un Game sobre una base nueva.
func nuevoJuego(t testing.TB) *Game {
	t.Helper()
	return &Game{DB: nuevaBase(t)}
}

var cuentasPrueba atomic.Uint32

// nuevoComandante crea un comandante como CS_10024 (cuenta nueva, nave
// inicial Laffey, registrado en registrado) y devuelve su fila.
func nuevoComandante(t testing.TB, store *db.Store, registrado time.Time) db.Commander {
	t.Helper()
	ctx := context.Background()
	var commander db.Commander
	err := store.InTx(ctx, func(queries *db.Queries) error {
		var err error
		commander, err = queries.CreateCommander(ctx, db.CreateCommanderParams{
			AccountID:    1000 + cuentasPrueba.Add(1),
			Name:         "Prueba",
			StarterShip:  101171,
			RegisteredAt: registrado.Unix(),
		})
		if err != nil {
			return err
		}
		return StartCommander(ctx, queries, commander)
	})
	if err != nil {
		t.Fatal(err)
	}
	return commander
}

// enTx corre fn como un pedido sin cliente (Game.commit): con las misiones y
// lo que se aplica después, y devuelve el Tx y los pushes de progreso.
func enTx(t testing.TB, game *Game, commanderID uint32, fn func(tx *Tx) error) (*Tx, []proto.Message) {
	t.Helper()
	tx, progress, err := game.commit(context.Background(), commanderID, fn)
	if err != nil {
		t.Fatal(err)
	}
	return tx, progress
}

// clienteFalso es un cliente sin conexión: lo que el handler manda queda en
// sus búferes (ver enviados). Alcanza para los handlers que solo responden y
// empujan; los que usan la conexión (Run, Disconnect con cierre) no.
func clienteFalso(commanderID uint32) *connection.Client {
	return &connection.Client{CommanderID: commanderID, AccountID: 1}
}

// enviado es un mensaje que el servidor mandó, ya decodificado.
type enviado struct {
	ID  int
	Msg proto.Message
}

// enviados decodifica lo que el cliente falso tiene para mandar, en el orden
// en que saldría (connection.Client.flush: respuestas con sus pushes, los
// pushes que quedan y los de después de la respuesta). Lee los búferes no
// exportados por reflexión: si connection los cambia, esto falla en voz alta.
func enviados(t *testing.T, client *connection.Client) []enviado {
	t.Helper()
	v := reflect.ValueOf(client).Elem()
	var raw []byte
	for _, campo := range []string{"writeBuffer", "pushBuffer", "trailBuffer"} {
		f := v.FieldByName(campo)
		if !f.IsValid() {
			t.Fatalf("connection.Client ya no tiene %s: actualizar enviados", campo)
		}
		raw = append(raw, f.Bytes()...)
	}
	var salida []enviado
	for len(raw) > 0 {
		largo, err := protocol.FrameSize(raw)
		if err != nil || largo > len(raw) {
			t.Fatalf("marco inválido: %v", err)
		}
		frame := raw[:largo]
		raw = raw[largo:]
		id := protocol.ParseHeader(frame).ID
		payload := frame[protocol.HeaderSize:]
		if frame[2] == 0x01 {
			t.Fatalf("SC_%d comprimido: no soportado en las pruebas", id)
		}
		proto0 := protocol.ServerMessage(id)
		if proto0 == nil {
			t.Fatalf("SC_%d desconocido", id)
		}
		msg := proto0.ProtoReflect().New().Interface()
		if err := proto.Unmarshal(payload, msg); err != nil {
			t.Fatalf("SC_%d: %v", id, err)
		}
		salida = append(salida, enviado{ID: id, Msg: msg})
	}
	return salida
}

// primero devuelve el primer mensaje SC_<id> que el cliente tiene para
// mandar, o falla.
func primero[M proto.Message](t *testing.T, client *connection.Client, id int) M {
	t.Helper()
	for _, e := range enviados(t, client) {
		if e.ID == id {
			return e.Msg.(M)
		}
	}
	t.Fatalf("no se mandó SC_%d (se mandó %v)", id, idsEnviados(t, client))
	var cero M
	return cero
}

// idsEnviados son los SC que el cliente tiene para mandar, en orden.
func idsEnviados(t *testing.T, client *connection.Client) []int {
	t.Helper()
	var ids []int
	for _, e := range enviados(t, client) {
		ids = append(ids, e.ID)
	}
	return ids
}

// tablasCliente es la carpeta con las tablas del cliente en JSON, para los
// oráculos: BELFAST_TABLAS_CLIENTE o, por defecto, .client/tables en la raíz
// del repo (fuera de git).
func tablasCliente() string {
	if dir := os.Getenv("BELFAST_TABLAS_CLIENTE"); dir != "" {
		return dir
	}
	return filepath.Join("..", "..", ".client", "tables")
}

// fuenteLuaCliente es la carpeta con el Lua del cliente, para las pruebas que
// leen una función suya: BELFAST_FUENTE_CLIENTE o, por defecto, .client/lua en
// la raíz del repo (fuera de git).
func fuenteLuaCliente() string {
	if dir := os.Getenv("BELFAST_FUENTE_CLIENTE"); dir != "" {
		return dir
	}
	return filepath.Join("..", "..", ".client", "lua")
}

// tablaCliente lee una tabla del cliente 9.3.397 para los oráculos:
// datos\ (sharecfgdata) manda sobre arm64\ (scripts64, lo que carga el
// juego). Devuelve id -> fila normalizada (ver normalizar). Sin las tablas,
// la prueba se saltea.
func tablaCliente(t *testing.T, nombre string) map[string]any {
	t.Helper()
	dir := tablasCliente()
	if raw, err := os.ReadFile(filepath.Join(dir, "datos", nombre+".json")); err == nil {
		var partes map[string]any
		if err := json.Unmarshal(raw, &partes); err != nil {
			t.Fatalf("tabla del cliente %s: %v", nombre, err)
		}
		filas := map[string]any{}
		for _, parte := range partes { // una o más pg.base (weapon_property_1..3)
			switch p := normalizar(parte).(type) {
			case map[string]any:
				for k, v := range p {
					filas[k] = v
				}
			}
		}
		return filas
	}
	raw, err := os.ReadFile(filepath.Join(dir, "arm64", nombre+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("sin la tabla del cliente %s en %s", nombre, dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	var filas any
	if err := json.Unmarshal(raw, &filas); err != nil {
		t.Fatalf("tabla del cliente %s: %v", nombre, err)
	}
	m, _ := normalizar(filas).(map[string]any)
	return m
}

// tablaMotor es la tabla como la carga el motor (con overlay y reglas de la
// capa), normalizada como tablaCliente.
func tablaMotor(t *testing.T, nombre string) map[string]any {
	t.Helper()
	tabla, err := gamedata.Table[json.RawMessage](nombre)
	if err != nil {
		t.Fatal(err)
	}
	filas := map[string]any{}
	for id, raw := range tabla {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("tabla del motor %s fila %d: %v", nombre, id, err)
		}
		filas[fmt.Sprint(id)] = normalizar(v)
	}
	return filas
}

// normalizar deja una tabla del cliente y una del motor comparables:
// las listas son mapas con claves "1".."n" (Lua no
// distingue {} de []), los números son float64 y los nil no están.
func normalizar(v any) any {
	switch x := v.(type) {
	case []any:
		m := make(map[string]any, len(x))
		for i, e := range x {
			if e != nil {
				m[fmt.Sprint(i+1)] = normalizar(e)
			}
		}
		return m
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			if e != nil {
				m[k] = normalizar(e)
			}
		}
		return m
	}
	return v
}

// diferenciasFilas compara dos tablas normalizadas y describe hasta max
// diferencias (filas que faltan o sobran y filas distintas), ordenadas.
func diferenciasFilas(motor, cliente map[string]any, max int) []string {
	var out []string
	for k := range cliente {
		if _, ok := motor[k]; !ok {
			out = append(out, "falta en el motor: "+k)
		}
	}
	for k, v := range motor {
		c, ok := cliente[k]
		if !ok {
			out = append(out, "sobra en el motor: "+k)
		} else if !igualNormal(v, c) {
			out = append(out, "distinta: "+k)
		}
	}
	sort.Strings(out)
	if len(out) > max {
		out = append(out[:max], fmt.Sprintf("... y %d más", len(out)-max))
	}
	return out
}

// igualNormal compara dos valores normalizados con tolerancia en los
// flotantes (el cliente vuelca 0.91200000000000003 donde el motor tiene 0.912).
func igualNormal(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			if w, ok := y[k]; !ok || !igualNormal(v, w) {
				return false
			}
		}
		return true
	case float64:
		y, ok := b.(float64)
		if !ok {
			return false
		}
		d := x - y
		if d < 0 {
			d = -d
		}
		m := x
		if m < 0 {
			m = -m
		}
		return x == y || d <= 1e-9*m
	}
	return reflect.DeepEqual(a, b)
}

// fecha es un instante fijo en UTC para las pruebas (el reloj nunca es el real).
func fecha(anio int, mes time.Month, dia, hora, minuto int) time.Time {
	return time.Date(anio, mes, dia, hora, minuto, 0, 0, time.UTC)
}

// recursos son los recursos del comandante.
func recursos(t *testing.T, game *Game, commanderID uint32) map[uint32]uint32 {
	t.Helper()
	rows, err := game.DB.ListResources(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	m := map[uint32]uint32{}
	for _, r := range rows {
		m[r.ResourceID] = r.Amount
	}
	return m
}

// diaTienda es un día fijo de las pruebas que compran o abren actividades.
var diaTienda = fecha(2026, 12, 1, 12, 0)

// conValor cambia una configuración leída una vez (una variable func)
// durante la prueba.
func conValor[T any](t *testing.T, v *func() T, valor T) {
	t.Helper()
	antes := *v
	*v = func() T { return valor }
	t.Cleanup(func() { *v = antes })
}

// conVariable deja una variable del paquete en un valor mientras dura la
// prueba (un punto de extensión con una función de la prueba, por ejemplo).
func conVariable[T any](t *testing.T, v *T, valor T) {
	t.Helper()
	antes := *v
	*v = valor
	t.Cleanup(func() { *v = antes })
}
