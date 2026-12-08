//go:build !core

package game

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// El archivo y su parche se arman una vez para todas las pruebas: leen y
// comparan todas las tablas con reglas, y ninguna prueba los cambia.
var (
	archivoDePrueba = sync.OnceValues(func() ([]byte, error) { return ClientTablesFile(time.Now(), nil, nil) })
	parcheDePrueba  = sync.OnceValues(func() (clientPatch, error) { return clientTablesPatch(time.Now(), nil, nil) })
)

// lineasDelArchivo parte el archivo de tablas en su cabecera y sus líneas
// (tipo, tabla, JSON).
func lineasDelArchivo(t *testing.T, datos []byte) (string, [][3]string) {
	t.Helper()
	lineas := strings.Split(strings.TrimSuffix(string(datos), "\n"), "\n")
	var salida [][3]string
	for i, linea := range lineas[1:] {
		partes := strings.SplitN(linea, "\t", 3)
		if len(partes) != 3 {
			t.Fatalf("línea %d: %d campos, van 3", i+2, len(partes))
		}
		salida = append(salida, [3]string{partes[0], partes[1], partes[2]})
	}
	return lineas[0], salida
}

// TestLocal_TablasArchivo_Formato: el archivo que lee el juego lleva su
// cabecera con la versión del formato y un sello, una línea por tabla con JSON
// válido de una sola línea, y sale igual cada vez con los mismos datos (el
// juego lo vuelve a bajar cuando cambia su md5).
func TestLocal_TablasArchivo_Formato(t *testing.T) {
	ahora := time.Now()
	datos, err := archivoDePrueba()
	if err != nil {
		t.Fatal(err)
	}
	cabeza, lineas := lineasDelArchivo(t, datos)
	if !regexp.MustCompile(`^belfast-tablas\t2\t[0-9a-f]{12}$`).MatchString(cabeza) {
		t.Fatalf("cabecera %q", cabeza)
	}
	if len(lineas) == 0 {
		t.Fatal("el archivo no trae ninguna tabla")
	}
	filas := 0
	vistas := map[string]bool{}
	for _, l := range lineas {
		tipo, tabla, texto := l[0], l[1], l[2]
		if vistas[tipo+tabla] {
			t.Fatalf("%s %s: dos líneas", tipo, tabla)
		}
		vistas[tipo+tabla] = true
		switch tipo {
		case "T":
			var contenido map[string]map[string]json.RawMessage
			if err := json.Unmarshal([]byte(texto), &contenido); err != nil {
				t.Fatalf("T %s: %v", tabla, err)
			}
			filas += len(contenido)
		case "N":
			var ids []any
			if err := json.Unmarshal([]byte(texto), &ids); err != nil || len(ids) == 0 {
				t.Fatalf("N %s: %v (%d ids)", tabla, err, len(ids))
			}
			if !vistas["T"+tabla] {
				t.Fatalf("N %s: filas nuevas de una tabla sin filas", tabla)
			}
		default:
			t.Fatalf("tipo de línea %q", tipo)
		}
	}
	if filas == 0 {
		t.Fatal("ninguna fila")
	}
	otra, err := ClientTablesFile(ahora, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(datos, otra) {
		t.Fatal("dos veces con los mismos datos dan archivos distintos")
	}
}

// TestLocal_TablasArchivo_SinNulos: una tabla de Lua no guarda nil, así que
// el archivo no puede traer null en ningún valor.
func TestLocal_TablasArchivo_SinNulos(t *testing.T) {
	datos, err := archivoDePrueba()
	if err != nil {
		t.Fatal(err)
	}
	var revisar func(donde string, v any)
	revisar = func(donde string, v any) {
		switch x := v.(type) {
		case nil:
			t.Fatalf("%s: null", donde)
		case []any:
			for _, item := range x {
				revisar(donde, item)
			}
		case map[string]any:
			for k, item := range x {
				revisar(donde+"."+k, item)
			}
		}
	}
	_, lineas := lineasDelArchivo(t, datos)
	for _, l := range lineas {
		var v any
		if err := json.Unmarshal([]byte(l[2]), &v); err != nil {
			t.Fatal(err)
		}
		revisar(l[1], v)
	}
}

// TestLocal_TablasArchivo_FilasNuevas: una fila marcada como nueva es una
// que la copia del cliente de esa tabla no tiene, y va entera (con su id; las
// de las tablas por nombre, como un texto de gametip, no tienen id propio).
func TestLocal_TablasArchivo_FilasNuevas(t *testing.T) {
	parche, err := parcheDePrueba()
	if err != nil {
		t.Fatal(err)
	}
	if len(parche.Added) == 0 {
		t.Skip("con estos datos el servidor no agrega ninguna fila")
	}
	for tabla, ids := range parche.Added {
		cliente, err := gamedata.ClientRows(tabla)
		if err != nil {
			t.Fatalf("%s: %v", tabla, err)
		}
		for _, id := range ids {
			if _, tiene := cliente[id]; tiene {
				t.Fatalf("%s[%s]: marcada como nueva y el cliente la tiene", tabla, id)
			}
			if _, err := strconv.ParseUint(id, 10, 64); err == nil && parche.Rows[tabla][id]["id"] == nil {
				t.Fatalf("%s[%s]: fila nueva sin su id", tabla, id)
			}
		}
		if len(ids) != len(slices.Compact(slices.Sorted(slices.Values(ids)))) {
			t.Fatalf("%s: ids repetidos en las filas nuevas", tabla)
		}
	}
}

// TestLocal_TablasArchivo_SoloLoQueCambia: ningún campo del archivo repite el
// valor que el cliente ya lee de su copia de la tabla.
func TestLocal_TablasArchivo_SoloLoQueCambia(t *testing.T) {
	parche, err := parcheDePrueba()
	if err != nil {
		t.Fatal(err)
	}
	for tabla, filas := range parche.Rows {
		cliente, err := gamedata.ClientRows(tabla)
		if err != nil {
			continue // una tabla que solo tiene el cliente
		}
		for id, campos := range filas {
			actual, tiene := cliente[id]
			if !tiene {
				continue
			}
			for campo, valor := range campos {
				if sameClientValue(clientField(actual, campo), valor) {
					t.Fatalf("%s[%s].%s: el archivo repite el valor del cliente", tabla, id, campo)
				}
			}
		}
	}
}

// TestLocal_TablasArchivo_ValoresIguales: el cliente lee lo mismo de una
// lista que de la tabla {1: ..., 2: ...}, de una lista vacía que de una tabla
// vacía, y de 1 que de 1.0; un campo que no tiene no es igual a nada.
func TestLocal_TablasArchivo_ValoresIguales(t *testing.T) {
	casos := []struct {
		a, b  string
		igual bool
	}{
		{`[]`, `{}`, true},
		{`[1,2]`, `{"1":1,"2":2}`, true},
		{`1`, `1.0`, true},
		{`{"a":[1,{"b":[]}]}`, `{"a":{"1":1,"2":{"b":{}}}}`, true},
		{`"1"`, `1`, false},
		{`[1,2]`, `[2,1]`, false},
		{`{"a":1}`, `{"a":1,"b":2}`, false},
	}
	for _, c := range casos {
		if got := sameClientValue(json.RawMessage(c.a), json.RawMessage(c.b)); got != c.igual {
			t.Fatalf("%s y %s: %v, va %v", c.a, c.b, got, c.igual)
		}
	}
	if sameClientValue(nil, json.RawMessage(`1`)) {
		t.Fatal("un campo que el cliente no tiene no es igual a un valor")
	}
}

// TestLocal_TablasArchivo_SubcampoEnElCampoEntero: si una fila lleva un campo
// entero y un subcampo suyo, el subcampo entra en el valor entero (el juego
// los aplicaría en cualquier orden); solo, queda como subcampo.
func TestLocal_TablasArchivo_SubcampoEnElCampoEntero(t *testing.T) {
	campos := map[string]json.RawMessage{
		"config_client":          json.RawMessage(`{"bg":"x","rate_tip":["viejo"]}`),
		"config_client.rate_tip": json.RawMessage(`["nuevo"]`),
		"config_data.1":          json.RawMessage(`7`),
		"time":                   json.RawMessage(`"always"`),
	}
	mergeSubfields(campos)
	if _, queda := campos["config_client.rate_tip"]; queda {
		t.Fatal("el subcampo quedó suelto al lado del campo entero")
	}
	var entero map[string]json.RawMessage
	if err := json.Unmarshal(campos["config_client"], &entero); err != nil {
		t.Fatal(err)
	}
	if string(entero["rate_tip"]) != `["nuevo"]` || string(entero["bg"]) != `"x"` {
		t.Fatalf("config_client quedó %s", campos["config_client"])
	}
	if string(campos["config_data.1"]) != `7` || string(campos["time"]) != `"always"` {
		t.Fatalf("lo demás cambió: %v", campos)
	}
}

// TestLocal_TablasArchivo_FondoDeBanner: cada banner de construcción con un
// fondo propio entre los paquetes que el juego puede bajar queda apuntado a
// ese paquete: dentro de config_client si la fila ya lo lleva entero, como
// subcampo si no. Los demás paquetes no tocan nada.
func TestLocal_TablasArchivo_FondoDeBanner(t *testing.T) {
	parche := clientPatch{Rows: map[string]map[string]map[string]json.RawMessage{
		"activity_template": {"5401": {"config_client": json.RawMessage(`{"rate_tip":["a"]}`)}},
	}}
	bannerBackgrounds(parche, []string{"loadingbg/bg_build_rot_5401", "loadingbg/bg_build_rot_5507", "scripts64", "loadingbg/bg_build_4_act"})
	filas := parche.Rows["activity_template"]
	if len(filas) != 2 {
		t.Fatalf("filas tocadas: %d, van 2", len(filas))
	}
	var entero map[string]json.RawMessage
	if err := json.Unmarshal(filas["5401"]["config_client"], &entero); err != nil {
		t.Fatal(err)
	}
	if string(entero["bg"]) != `"loadingbg/bg_build_rot_5401"` || string(entero["rate_tip"]) != `["a"]` {
		t.Fatalf("5401: %s", filas["5401"]["config_client"])
	}
	if string(filas["5507"]["config_client.bg"]) != `"loadingbg/bg_build_rot_5507"` {
		t.Fatalf("5507: %v", filas["5507"])
	}
}

// TestLocal_TablasArchivo_BannersCerrados: un banner de la pantalla principal
// abierto que lleva al núcleo de un evento que el servidor tiene cerrado se
// cierra; el de un evento abierto, uno ya vencido y uno que va a otra pantalla
// quedan como están.
func TestLocal_TablasArchivo_BannersCerrados(t *testing.T) {
	banners, err := gamedata.ClientRows("activity_banner")
	if err != nil {
		t.Fatal(err)
	}
	actividades, err := gamedata.ClientRows("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	// un banner que lleva a un núcleo, y la actividad de ese núcleo
	var banner, nucleo, actividad string
	for id, fila := range banners {
		var param []json.RawMessage
		var escena string
		var destino struct {
			CoreName string `json:"coreName"`
		}
		if json.Unmarshal(fila["param"], &param) != nil || len(param) < 2 || json.Unmarshal(param[0], &escena) != nil ||
			escena != "scene core activity" || json.Unmarshal(param[1], &destino) != nil || destino.CoreName == "" {
			continue
		}
		var fechas gamedata.Window
		if json.Unmarshal(fila["time"], &fechas) != nil || fechas.Start.IsZero() {
			continue // "always" o "stop": sin fechas no hay antes ni después
		}
		for aid, a := range actividades {
			var core string
			if json.Unmarshal(a["page_core"], &core) == nil && core == destino.CoreName {
				banner, nucleo, actividad = id, core, aid
			}
		}
		if banner != "" {
			break
		}
	}
	if banner == "" {
		t.Skip("ningún banner con fechas de la tabla del cliente lleva al núcleo de una actividad")
	}
	// todas las actividades de ese núcleo, cerradas o abiertas por el servidor
	conVentana := func(ventana string) map[string]map[string]json.RawMessage {
		salida := map[string]map[string]json.RawMessage{}
		for aid, a := range actividades {
			var core string
			if json.Unmarshal(a["page_core"], &core) == nil && core == nucleo {
				salida[aid] = map[string]json.RawMessage{"time": json.RawMessage(ventana)}
			}
		}
		return salida
	}
	var ventana gamedata.Window
	if err := json.Unmarshal(banners[banner]["time"], &ventana); err != nil || ventana.Start.IsZero() {
		t.Skipf("el banner %s no tiene una ventana con fechas", banner)
	}
	dentro := ventana.Start.Add(time.Hour)

	parche := clientPatch{Rows: map[string]map[string]map[string]json.RawMessage{}}
	if err := closedMainBanners(parche, conVentana(`"stop"`), nil, dentro); err != nil {
		t.Fatal(err)
	}
	if string(parche.Rows["activity_banner"][banner]["time"]) != `"stop"` {
		t.Fatalf("el banner %s lleva a %s (actividad %s), cerrado por el servidor, y no se cerró", banner, nucleo, actividad)
	}

	parche = clientPatch{Rows: map[string]map[string]map[string]json.RawMessage{}}
	if err := closedMainBanners(parche, conVentana(`"always"`), nil, dentro); err != nil {
		t.Fatal(err)
	}
	if parche.Rows["activity_banner"][banner] != nil {
		t.Fatalf("el banner %s se cerró con su evento abierto", banner)
	}

	parche = clientPatch{Rows: map[string]map[string]map[string]json.RawMessage{}}
	if err := closedMainBanners(parche, conVentana(`"stop"`), nil, ventana.End.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if parche.Rows["activity_banner"][banner] != nil {
		t.Fatalf("el banner %s ya había vencido y se tocó igual", banner)
	}
}

// TestLocal_TablasArchivo_FilasDeLaRotacion: las filas que van con los
// paquetes de la rotación (el carrusel de la pantalla principal) entran al
// archivo por encima de las reglas y de lo que cambian las funciones: una
// fila que el cliente no tiene va entera y marcada como nueva, un campo de
// una fila del cliente cambia, y uno que repite el valor del cliente no va.
func TestLocal_TablasArchivo_FilasDeLaRotacion(t *testing.T) {
	cliente, err := gamedata.ClientRows("activity_banner")
	if err != nil {
		t.Skip("los datos no traen activity_banner")
	}
	base, err := parcheDePrueba()
	if err != nil {
		t.Fatal(err)
	}
	// una fila del cliente que el servidor no toca, con su pic, para repetir un valor
	var conocida string
	for _, id := range slices.Sorted(maps.Keys(cliente)) {
		if cliente[id]["pic"] != nil && base.Rows["activity_banner"][id] == nil {
			conocida = id
			break
		}
	}
	if conocida == "" || cliente["9001"] != nil {
		t.Fatalf("activity_banner del cliente: sin una fila libre con pic, o ya tiene la 9001")
	}
	// un campo que el servidor ya cambia en otra tabla: la rotación lo pisa
	var tabla, fila, campo string
buscar:
	for _, nombre := range slices.Sorted(maps.Keys(base.Rows)) {
		if nombre == "activity_banner" || nombre == "activity_template" {
			continue
		}
		for _, id := range slices.Sorted(maps.Keys(base.Rows[nombre])) {
			for _, c := range slices.Sorted(maps.Keys(base.Rows[nombre][id])) {
				if !strings.Contains(c, ".") && c != "id" {
					tabla, fila, campo = nombre, id, c
					break buscar
				}
			}
		}
	}
	if tabla == "" {
		t.Fatal("el servidor no cambia ningún campo simple en ninguna otra tabla")
	}
	crudo := func(texto string) json.RawMessage { return json.RawMessage(texto) }
	filas := ClientRows{
		"activity_banner": {
			"9001":   {"id": crudo(`9001`), "type": crudo(`2`), "pic": crudo(`"temp1"`), "time": crudo(`"always"`), "param": crudo(`["scene activity", {"id": 5401}]`)},
			conocida: {"time": crudo(`"stop"`), "pic": cliente[conocida]["pic"]},
		},
		tabla: {fila: {campo: crudo(`"de la rotación"`)}},
	}
	parche, err := clientTablesPatch(time.Now(), nil, filas)
	if err != nil {
		t.Fatal(err)
	}
	banners := parche.Rows["activity_banner"]
	if string(banners["9001"]["pic"]) != `"temp1"` || string(banners["9001"]["id"]) != `9001` || !slices.Contains(parche.Added["activity_banner"], "9001") {
		t.Fatalf("la fila nueva: %v, nuevas %v", banners["9001"], parche.Added["activity_banner"])
	}
	if string(banners[conocida]["time"]) != `"stop"` {
		t.Fatalf("la fila %s del cliente no quedó cerrada: %v", conocida, banners[conocida])
	}
	if banners[conocida]["pic"] != nil {
		t.Fatalf("la fila %s repite el pic que el cliente ya tiene", conocida)
	}
	if got := string(parche.Rows[tabla][fila][campo]); got != `"de la rotación"` {
		t.Fatalf("%s[%s].%s = %s: la fila de la rotación no ganó", tabla, fila, campo, got)
	}
	// lo demás del archivo no cambia por llevar esas filas
	for nombre, antes := range base.Rows {
		for id, campos := range antes {
			if (nombre == tabla && id == fila) || (nombre == "activity_banner" && id == conocida) {
				continue
			}
			if !reflect.DeepEqual(campos, parche.Rows[nombre][id]) {
				t.Fatalf("%s[%s] cambió por las filas de la rotación", nombre, id)
			}
		}
	}
}
