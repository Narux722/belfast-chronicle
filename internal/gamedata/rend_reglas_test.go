package gamedata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/ggmolly/belfast/internal/region"
)

// reglasDeAntes es applyRules como era antes de dejar de decodificar y
// reescribir las filas que ninguna regla toca: cada fila numérica pasaba por
// un map y se volvía a escribir, y la tabla entera por json.Marshal. Queda
// acá como referencia: lo que da el camino nuevo tiene que ser el mismo JSON.
func reglasDeAntes(name string, raw []byte, rules []Rule) ([]byte, int, int, error) {
	if len(rules) == 0 {
		return raw, 0, 0, nil
	}
	changed := 0
	byKey := slices.ContainsFunc(rules, func(rule Rule) bool { return len(rule.Keys) > 0 })
	apply := func(key string, id uint32, numeric bool, row map[string]json.RawMessage) {
		touched := false
		for _, rule := range rules {
			if len(rule.Set) > 0 && rule.matches(key, id, numeric, row) {
				for field, value := range rule.Set {
					row[field] = value
				}
				touched = true
			}
		}
		if touched {
			changed++
		}
	}
	added := 0
	var out []byte
	var err error
	if raw[0] == '[' {
		var list []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return raw, 0, 0, nil
		}
		have := map[string]int{}
		for i, row := range list {
			var id uint32
			if json.Unmarshal(row["id"], &id) == nil {
				have[strconv.FormatUint(uint64(id), 10)] = i
			}
		}
		for _, rule := range rules {
			for key, value := range rule.Add {
				var row map[string]json.RawMessage
				index, exists := have[key]
				if (exists && !rule.replace) || json.Unmarshal(value, &row) != nil {
					continue
				}
				if _, ok := row["id"]; !ok {
					row["id"] = json.RawMessage(key)
				}
				if exists {
					list[index] = row
				} else {
					list = append(list, row)
					have[key] = len(list) - 1
				}
				added++
			}
		}
		for _, row := range list {
			var id uint32
			if json.Unmarshal(row["id"], &id) == nil {
				apply(strconv.FormatUint(uint64(id), 10), id, true, row)
			}
		}
		out, err = json.Marshal(list)
	} else {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return raw, 0, 0, nil
		}
		for _, rule := range rules {
			for key, value := range rule.Add {
				if _, have := object[key]; have && !rule.replace {
					continue
				}
				object[key] = value
				added++
			}
		}
		for key, value := range object {
			id, err := strconv.ParseUint(key, 10, 32)
			numeric := err == nil
			if !numeric && !byKey {
				continue
			}
			var row map[string]json.RawMessage
			if json.Unmarshal(value, &row) != nil {
				continue
			}
			apply(key, uint32(id), numeric, row)
			if object[key], err = json.Marshal(row); err != nil {
				return nil, 0, 0, err
			}
		}
		out, err = json.Marshal(object)
	}
	if err != nil {
		return nil, 0, 0, fmt.Errorf("config table %s: overrides: %w", name, err)
	}
	return out, added, changed, nil
}

// mismoJSON dice si dos documentos son el mismo JSON: mismos valores, sin
// mirar el orden de las claves ni los espacios. Los números se comparan como
// están escritos.
func mismoJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	leer := func(raw []byte) any {
		var valor any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&valor); err != nil {
			t.Fatal(err)
		}
		return valor
	}
	return reflect.DeepEqual(leer(a), leer(b))
}

// TestRend_Tablas_ReglasIgualesALasDeAntes: para cada tabla de los datos que
// tiene overlay o reglas, el camino nuevo (solo las filas que una regla toca
// se decodifican y se reescriben) da el mismo JSON que el de antes, con las
// mismas cuentas de filas agregadas y cambiadas.
func TestRend_Tablas_ReglasIgualesALasDeAntes(t *testing.T) {
	if testing.Short() {
		t.Skip("decodifica dos veces cada tabla con reglas")
	}
	if os.Getenv("BELFAST_REND_HIJO") == "" {
		// en un proceso propio: las reglas de las tablas se leen una vez por
		// proceso, y otra prueba pudo haberlas leído de una carpeta de prueba
		hijo := exec.Command(os.Args[0], "-test.run", "^TestRend_Tablas_ReglasIgualesALasDeAntes$", "-test.v")
		hijo.Env = append(os.Environ(), "BELFAST_REND_HIJO=1", "BELFAST_DATA=../../data")
		salida, err := hijo.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, salida)
		}
		for _, linea := range strings.Split(string(salida), "\n") {
			if strings.Contains(linea, "iguales a las de antes") {
				t.Log(strings.TrimSpace(linea))
			}
		}
		return
	}
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	nombres := map[string]bool{}
	for _, sub := range []string{"sharecfgdata", "ShareCfg"} {
		archivos, _ := filepath.Glob(filepath.Join(RegionDir(), sub, "*.json"))
		for _, archivo := range archivos {
			nombres[strings.TrimSuffix(filepath.Base(archivo), ".json")] = true
		}
	}
	if len(nombres) < 100 {
		t.Fatalf("solo %d tablas en %s", len(nombres), RegionDir())
	}
	conReglas, conCambios := 0, 0
	for nombre := range nombres {
		raw, err := rawFile(nombre)
		if err != nil {
			continue
		}
		rules := tableRulesExt(nombre)
		if overlay := overlayRule(nombre); overlay != nil {
			rules = append([]Rule{*overlay}, rules...)
		}
		if len(rules) == 0 {
			continue
		}
		conReglas++
		antes, agregadasAntes, cambiadasAntes, errAntes := reglasDeAntes(nombre, raw, rules)
		ahora, agregadas, cambiadas, err := applyRules(nombre, raw, rules)
		if (err == nil) != (errAntes == nil) {
			t.Errorf("%s: error %v, antes %v", nombre, err, errAntes)
			continue
		}
		if err != nil {
			continue
		}
		if agregadas != agregadasAntes || cambiadas != cambiadasAntes {
			t.Errorf("%s: %d filas agregadas y %d cambiadas, antes %d y %d", nombre, agregadas, cambiadas, agregadasAntes, cambiadasAntes)
		}
		if cambiadas > 0 {
			conCambios++
		}
		if !mismoJSON(t, antes, ahora) {
			t.Errorf("%s: la tabla con sus reglas no es la de antes", nombre)
		}
	}
	if conReglas == 0 {
		t.Fatal("ninguna tabla con overlay o reglas: la prueba no miró nada")
	}
	t.Logf("%d tablas con overlay o reglas (%d con filas cambiadas), iguales a las de antes", conReglas, conCambios)
}

// TestRend_Tablas_ReglasCasosChicos: lo mismo sobre casos armados a mano, con
// lo que el camino nuevo trata distinto: filas que ninguna regla elige por su
// clave, filas elegidas que el where deja afuera, filas que no son objetos,
// claves por nombre, filas agregadas y reemplazadas.
func TestRend_Tablas_ReglasCasosChicos(t *testing.T) {
	bruto := func(texto string) json.RawMessage { return json.RawMessage(texto) }
	tabla := []byte(`{
"1":{"b":1,"a":"x","tipo":1},
"2":{"tipo":2,"a":"y"},
"3":7,
"nombre":{"key_value":5},
"all":[1,2,3],
"10":{"a":"z","tipo":1}
}`)
	casos := map[string][]Rule{
		"solo agrega":        {{Add: map[string]json.RawMessage{"4": bruto(`{"z":1,"a":2}`), "1": bruto(`{"otro":1}`)}}},
		"agrega y reemplaza": {{Add: map[string]json.RawMessage{"4": bruto(`{"z":1,"a":2}`), "1": bruto(`{"otro":1}`)}, replace: true}},
		"set por ids":        {{IDs: []uint32{2, 3, 99}, Set: map[string]json.RawMessage{"a": bruto(`"cambiada"`), "nuevo": bruto(`[1, 2]`)}}},
		"set a todas":        {{Set: map[string]json.RawMessage{"tipo": bruto(`9`)}}},
		"set con where":      {{Where: map[string][]json.RawMessage{"tipo": {bruto(`1`)}}, Set: map[string]json.RawMessage{"a": bruto(`"uno"`)}}},
		"where que no elige": {{IDs: []uint32{1}, Where: map[string][]json.RawMessage{"tipo": {bruto(`5`)}}, Set: map[string]json.RawMessage{"a": bruto(`"no"`)}}},
		"por nombre":         {{Keys: []string{"nombre"}, Set: map[string]json.RawMessage{"key_value": bruto(`6`)}}},
		"varias":             {{Add: map[string]json.RawMessage{"5": bruto(`{"tipo":1,"a":"n"}`)}, replace: true}, {Where: map[string][]json.RawMessage{"tipo": {bruto(`1`)}}, Set: map[string]json.RawMessage{"a": bruto(`"uno"`)}}, {Keys: []string{"nombre", "1"}, Set: map[string]json.RawMessage{"k": bruto(`true`)}}},
	}
	for nombre, rules := range casos {
		antes, agregadasAntes, cambiadasAntes, errAntes := reglasDeAntes("prueba", tabla, rules)
		ahora, agregadas, cambiadas, err := applyRules("prueba", tabla, rules)
		if err != nil || errAntes != nil {
			t.Errorf("%s: error %v, antes %v", nombre, err, errAntes)
			continue
		}
		if agregadas != agregadasAntes || cambiadas != cambiadasAntes {
			t.Errorf("%s: %d agregadas y %d cambiadas, antes %d y %d", nombre, agregadas, cambiadas, agregadasAntes, cambiadasAntes)
		}
		if !mismoJSON(t, antes, ahora) {
			t.Errorf("%s:\n ahora %s\n antes %s", nombre, ahora, antes)
		}
	}
}

// TestRend_Tablas_LoGuardadoYSuOlvido: una tabla queda guardada, con su
// overlay aplicado, para la carpeta de datos de la que se leyó, y lo mismo las
// listas de gameset y el error de una tabla que falta. Nada de eso cambia con
// el servidor andando; quien reescribe los datos debajo de un proceso (las
// pruebas) lo suelta con Forget, y otra carpeta de datos se lee de nuevo.
// Varias lecturas a la vez de la misma tabla la leen una sola vez.
func TestRend_Tablas_LoGuardadoYSuOlvido(t *testing.T) {
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Forget)
	carpeta := func(fila, lista string) string {
		t.Helper()
		dir := t.TempDir()
		tablas := filepath.Join(dir, "EN", "ShareCfg")
		if err := os.MkdirAll(tablas, 0o755); err != nil {
			t.Fatal(err)
		}
		for nombre, cuerpo := range map[string]string{
			"cosa.json":    `{"1":{"id":1,"valor":` + fila + `}}`,
			"gameset.json": `{"lista":{"key_value":0,"description":` + lista + `}}`,
		} {
			if err := os.WriteFile(filepath.Join(tablas, nombre), []byte(cuerpo), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	type fila struct {
		Valor uint32 `json:"valor"`
	}
	leer := func() (uint32, int, []uint32) {
		t.Helper()
		filas, err := Table[fila]("cosa")
		if err != nil {
			t.Fatal(err)
		}
		var lista []uint32
		if err := GamesetDescription("lista", &lista); err != nil {
			t.Fatal(err)
		}
		return filas[1].Valor, len(filas), lista
	}
	dir := carpeta("1", "[1]")
	t.Setenv("BELFAST_DATA", dir)
	Forget()
	if valor, filas, lista := leer(); valor != 1 || filas != 1 || !slices.Equal(lista, []uint32{1}) {
		t.Fatalf("primera lectura: valor %d, %d filas, lista %v", valor, filas, lista)
	}
	if _, err := Table[fila]("falta"); err == nil {
		t.Fatal("una tabla que no está se leyó")
	}

	// se reescriben la tabla y gameset, aparece un overlay y la tabla que faltaba
	escribir := func(ruta, cuerpo string) {
		t.Helper()
		ruta = filepath.Join(dir, "EN", filepath.FromSlash(ruta))
		if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ruta, []byte(cuerpo), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	escribir("ShareCfg/cosa.json", `{"1":{"id":1,"valor":2}}`)
	escribir("ShareCfg/gameset.json", `{"lista":{"key_value":0,"description":[2,2]}}`)
	escribir("server/overlay/cosa.json", `{"7":{"id":7,"valor":7}}`)
	escribir("ShareCfg/falta.json", `{"1":{"id":1,"valor":1}}`)
	if valor, filas, lista := leer(); valor != 1 || filas != 1 || !slices.Equal(lista, []uint32{1}) {
		t.Errorf("archivos reescritos sin Forget: valor %d, %d filas, lista %v; lo guardado tenía que seguir", valor, filas, lista)
	}
	if _, err := Table[fila]("falta"); err == nil {
		t.Error("la tabla que faltaba apareció sin Forget")
	}
	Forget()
	if valor, filas, lista := leer(); valor != 2 || filas != 2 || !slices.Equal(lista, []uint32{2, 2}) {
		t.Errorf("después de Forget: valor %d, %d filas, lista %v; esperaba 2, 2 filas (una del overlay) y [2 2]", valor, filas, lista)
	}
	if _, err := Table[fila]("falta"); err != nil {
		t.Errorf("la tabla que faltaba, después de Forget: %v", err)
	}

	// otra carpeta de datos se lee de ella, y al volver no queda lo de la otra
	t.Setenv("BELFAST_DATA", carpeta("3", "[3]"))
	if valor, filas, lista := leer(); valor != 3 || filas != 1 || !slices.Equal(lista, []uint32{3}) {
		t.Errorf("otra carpeta de datos: valor %d, %d filas, lista %v", valor, filas, lista)
	}
	t.Setenv("BELFAST_DATA", dir)
	if valor, filas, _ := leer(); valor != 2 || filas != 2 {
		t.Errorf("de vuelta en la primera carpeta: valor %d, %d filas", valor, filas)
	}

	// muchas lecturas a la vez de una tabla sin leer: todas dan lo mismo
	Forget()
	var grupo sync.WaitGroup
	valores := make([]uint32, 32)
	for i := range valores {
		grupo.Add(1)
		go func() {
			defer grupo.Done()
			if filas, err := Table[fila]("cosa"); err == nil {
				valores[i] = filas[1].Valor
			}
		}()
	}
	grupo.Wait()
	for i, valor := range valores {
		if valor != 2 {
			t.Fatalf("lectura %d a la vez: %d, esperaba 2", i, valor)
		}
	}
}

// TestRend_Tablas_LasGrandesSeSueltan: al terminar la carga (Trim) las tablas
// de un megabyte o más dejan de estar guardadas, porque la carga ya las
// decodificó en lo que usa el servidor; las chicas siguen. Una grande que se
// vuelve a leer después es una que el servidor pide andando, y queda.
func TestRend_Tablas_LasGrandesSeSueltan(t *testing.T) {
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Forget)
	dir := t.TempDir()
	tablas := filepath.Join(dir, "EN", "ShareCfg")
	if err := os.MkdirAll(tablas, 0o755); err != nil {
		t.Fatal(err)
	}
	relleno := strings.Repeat("x", keptLarge)
	escribir := func(valor string) {
		t.Helper()
		for nombre, cuerpo := range map[string]string{
			"chica.json":  `{"1":{"id":1,"valor":` + valor + `}}`,
			"grande.json": `{"1":{"id":1,"valor":` + valor + `,"relleno":"` + relleno + `"}}`,
		} {
			if err := os.WriteFile(filepath.Join(tablas, nombre), []byte(cuerpo), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	type fila struct {
		Valor uint32 `json:"valor"`
	}
	leer := func(nombre string) uint32 {
		t.Helper()
		filas, err := Table[fila](nombre)
		if err != nil {
			t.Fatal(err)
		}
		return filas[1].Valor
	}
	t.Setenv("BELFAST_DATA", dir)
	Forget()
	escribir("1")
	if chica, grande := leer("chica"), leer("grande"); chica != 1 || grande != 1 {
		t.Fatalf("primera lectura: %d y %d", chica, grande)
	}
	// durante la carga las dos están guardadas
	escribir("2")
	if chica, grande := leer("chica"), leer("grande"); chica != 1 || grande != 1 {
		t.Fatalf("antes de Trim: %d y %d, las dos tenían que seguir guardadas", chica, grande)
	}
	Trim()
	if chica := leer("chica"); chica != 1 {
		t.Errorf("la chica después de Trim: %d, tenía que seguir guardada", chica)
	}
	if grande := leer("grande"); grande != 2 {
		t.Errorf("la grande después de Trim: %d, se tenía que leer de nuevo del archivo", grande)
	}
	// leída después de la carga, la grande queda
	escribir("3")
	if grande := leer("grande"); grande != 2 {
		t.Errorf("la grande leída después de Trim: %d, tenía que quedar guardada", grande)
	}
}

// TestRend_Tablas_LaFilaCambiadaNoTocaLoDemas: una regla que cambia un campo
// de una fila deja los otros campos como estaban, byte por byte. Si al
// reescribir la fila se escaparan los <, > y & de sus textos (lo que hace
// json.Marshal), quien compara la tabla con y sin sus reglas tomaría cada uno
// de esos campos por un cambio: las tablas del juego recibirían campos de más.
func TestRend_Tablas_LaFilaCambiadaNoTocaLoDemas(t *testing.T) {
	const texto = `"<color=#ff5e39>Ultra Rare</color>: 1.2% & más"`
	const anidado = `{"tip":["<a>","b&c"],"n":[1,2.50,3]}`
	tabla := []byte(`{"1":{"id":1,"nombre":` + texto + `,"datos":` + anidado + `,"valor":1},"2":{"id":2,"nombre":` + texto + `}}`)
	rules := []Rule{{IDs: []uint32{1}, Set: map[string]json.RawMessage{"valor": json.RawMessage(` 2 `)}}}
	salida, _, cambiadas, err := applyRules("prueba", tabla, rules)
	if err != nil || cambiadas != 1 {
		t.Fatalf("%d filas cambiadas, %v", cambiadas, err)
	}
	var filas map[string]map[string]json.RawMessage
	if err := json.Unmarshal(salida, &filas); err != nil {
		t.Fatal(err)
	}
	if got := string(filas["1"]["valor"]); got != "2" {
		t.Errorf("el campo cambiado: %q", got)
	}
	for fila, campos := range map[string]map[string]string{"1": {"nombre": texto, "datos": anidado, "id": "1"}, "2": {"nombre": texto, "id": "2"}} {
		for campo, esperado := range campos {
			if got := string(filas[fila][campo]); got != esperado {
				t.Errorf("fila %s, campo %s: %s, tenía que quedar %s", fila, campo, got, esperado)
			}
		}
	}
}
