package entrypoint

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gateway"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/region"
)

// niveles junta los hallazgos por nivel, para mirar cuántos hay de cada uno.
func niveles(hallazgos []finding) map[string][]string {
	out := map[string][]string{}
	for _, h := range hallazgos {
		out[h.level] = append(out[h.level], h.text)
	}
	return out
}

func contiene(textos []string, parte string) bool {
	for _, t := range textos {
		if strings.Contains(t, parte) {
			return true
		}
	}
	return false
}

// adbFalso contesta cada comando de adb con lo que se le dio; lo que no
// conoce, con un error.
func adbFalso(respuestas map[string]string) adbRunner {
	return func(args ...string) (string, error) {
		clave := strings.Join(args, " ")
		for parte, salida := range respuestas {
			if strings.Contains(clave, parte) {
				return salida, nil
			}
		}
		return "", errors.New("no such file")
	}
}

// TestMotor_Doctor_Dispositivo: el doctor dice si el hosts del dispositivo
// manda los gateways oficiales a otro lado, si el juego está instalado y si
// sus recursos son los de la versión congelada.
func TestMotor_Doctor_Dispositivo(t *testing.T) {
	const pkg = "com.YoStarEN.AzurLane"
	bien := map[string]string{
		"echo ok":                "ok",
		"/system/etc/hosts":      "127.0.0.1 localhost\n10.0.2.2  blhxusgate.yo-star.com\n10.0.2.2\tBLHXUSPROXY.yo-star.com # backup\n",
		"dumpsys package " + pkg: "  versionCode=93023 minSdk=24\n  versionName=9.3.23\n",
		"files/version.txt":      "9.3.397\n",
		"dumpsys account":        "Accounts: 0\n",
	}
	con := func(cambios map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range bien {
			out[k] = v
		}
		for k, v := range cambios {
			if v == "<falla>" {
				delete(out, k)
			} else {
				out[k] = v
			}
		}
		return out
	}

	h := niveles(checkDevice(adbFalso(bien), "EN", pkg, "9.3.397"))
	if len(h[levelFix]) != 0 || len(h[levelOK]) != 4 {
		t.Fatalf("todo en su lugar: %v", h)
	}

	h = niveles(checkDevice(adbFalso(con(map[string]string{"/system/etc/hosts": "127.0.0.1 localhost\n# 10.0.2.2 blhxusgate.yo-star.com\n"})), "EN", pkg, "9.3.397"))
	if !contiene(h[levelFix], "DO NOT open the game") || !contiene(h[levelFix], "backup gateway blhxusproxy.yo-star.com") {
		t.Fatalf("sin redirección (la línea comentada no cuenta): %v", h)
	}

	h = niveles(checkDevice(adbFalso(con(map[string]string{"/system/etc/hosts": "10.0.2.2 blhxusgate.yo-star.com\n"})), "EN", pkg, "9.3.397"))
	if contiene(h[levelFix], "DO NOT open") || !contiene(h[levelFix], "backup gateway") {
		t.Fatalf("solo el primer gateway redirigido: %v", h)
	}

	h = niveles(checkDevice(adbFalso(con(map[string]string{"files/version.txt": "9.3.400\n"})), "EN", pkg, "9.3.397"))
	if !contiene(h[levelFix], "assets are at 9.3.400 and the pin holds 9.3.397") {
		t.Fatalf("recursos de otra versión: %v", h)
	}

	h = niveles(checkDevice(adbFalso(con(map[string]string{"dumpsys package " + pkg: "Unable to find package\n"})), "EN", pkg, "9.3.397"))
	if !contiene(h[levelFix], "is not installed") {
		t.Fatalf("juego sin instalar: %v", h)
	}

	h = niveles(checkDevice(adbFalso(con(map[string]string{"dumpsys account": "Accounts: 2\n"})), "EN", pkg, "9.3.397"))
	if !contiene(h[levelNote], "2 account(s)") || len(h[levelFix]) != 0 {
		t.Fatalf("con cuentas en el dispositivo: %v", h)
	}

	h = niveles(checkDevice(adbFalso(con(map[string]string{"echo ok": "<falla>"})), "EN", pkg, "9.3.397"))
	if len(h[levelFix]) != 0 || !contiene(h[levelNote], "doesn't answer") {
		t.Fatalf("dispositivo apagado: %v", h)
	}

	// una región sin paquete conocido: se revisa el hosts y se pide --package
	h = niveles(checkDevice(adbFalso(con(map[string]string{"/system/etc/hosts": "10.0.2.2 blhxjploginapi.azurlane.jp\n"})), "JP", "", "9.3.397"))
	if len(h[levelFix]) != 0 || !contiene(h[levelOK], "blhxjploginapi.azurlane.jp to 10.0.2.2") || !contiene(h[levelNote], "--package") {
		t.Fatalf("región sin paquete conocido: %v", h)
	}
}

// TestMotor_Doctor_Servidor: el doctor dice si falta la carpeta de datos, si
// la base está sana, si la versión del cliente está congelada y si el puerto
// está libre, lo ocupa un servidor o lo ocupa otra cosa.
func TestMotor_Doctor_Servidor(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BELFAST_DATA", filepath.Join(dir, "data"))
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	if h := niveles(checkData()); !contiene(h[levelFix], "has no ShareCfg") {
		t.Fatalf("sin carpeta de datos: %v", h)
	}
	for _, sub := range []string{"ShareCfg", "server"} {
		if err := os.MkdirAll(filepath.Join(dir, "data", "EN", sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if h := niveles(checkData()); len(h[levelOK]) != 1 || len(h[levelFix]) != 0 {
		t.Fatalf("con carpeta de datos: %v", h)
	}

	base := filepath.Join(dir, "belfast.db")
	if h := niveles(checkDatabase(base)); len(h[levelNote]) != 1 || len(h[levelFix]) != 0 {
		t.Fatalf("sin base todavía: %v", h)
	}
	store, err := db.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if h := niveles(checkDatabase(base)); !contiene(h[levelOK], fmt.Sprintf("at schema %d", db.SchemaVersion())) {
		t.Fatalf("base sana: %v", h)
	}
	if err := os.WriteFile(base, []byte("esto no es una base de datos, es texto que ocupa su lugar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if h := niveles(checkDatabase(base)); len(h[levelFix]) != 1 {
		t.Fatalf("base dañada: %v", h)
	}

	// el pin
	if h, v := checkPin(); len(niveles(h)[levelFix]) != 1 || v != "" {
		t.Fatalf("sin ninguna versión guardada: %v %q", h, v)
	}
	respuesta, err := protojson.Marshal(&protobuf.SC_10801{
		GatewayIp: proto.String("gate.example"), GatewayPort: proto.Uint32(80), IsTs: proto.Uint32(0), Url: proto.String("https://example.invalid"),
		Version: []string{"$azhash$9$3$397$abc", "$cvhash$1$x"}, Timestamp: proto.Uint32(1), Monday_0OclockTimestamp: proto.Uint32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	pin := gateway.PinFile{Pin: false, Replies: map[string]json.RawMessage{"72/0": respuesta}}
	if err := gateway.WritePin(pin); err != nil {
		t.Fatal(err)
	}
	if h, v := checkPin(); !contiene(niveles(h)[levelFix], "pin is off (it holds 9.3.397)") || v != "" {
		t.Fatalf("pin apagado: %v %q", h, v)
	}
	pin.Pin = true
	if err := gateway.WritePin(pin); err != nil {
		t.Fatal(err)
	}
	if h, v := checkPin(); len(niveles(h)[levelFix]) != 0 || v != "9.3.397" {
		t.Fatalf("pin prendido: %v %q", h, v)
	}

	// el puerto
	escucha := func(contesta string) string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				buf := make([]byte, 256)
				c.Read(buf)
				fmt.Fprint(c, contesta)
				c.Close()
			}
		}()
		return ln.Addr().String()
	}
	libre := escucha("")
	// se cierra para tener una dirección donde no escucha nadie
	if h := niveles(checkListen(escucha(string(gateway.ProbeResponse)))); !contiene(h[levelOK], "a server answers") {
		t.Fatalf("un servidor contestando: %v", h)
	}
	if h := niveles(checkListen(escucha("HTTP/1.1 200 OK\r\n\r\nhola"))); !contiene(h[levelFix], "something else listens") {
		t.Fatalf("otra cosa en el puerto: %v", h)
	}
	_ = libre
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nadie := ln.Addr().String()
	ln.Close()
	if h := niveles(checkListen(nadie)); !contiene(h[levelOK], "nothing listens") {
		t.Fatalf("puerto libre: %v", h)
	}
}

// TestMotor_Doctor_Hosts: de un hosts sale a dónde va un nombre: sin contar
// lo comentado, con varios nombres por línea y sin mirar mayúsculas.
func TestMotor_Doctor_Hosts(t *testing.T) {
	const hosts = "# 1.1.1.1 comentado.example\n127.0.0.1 localhost otro.example # nota\n10.0.2.2\tGate.Example\n\n"
	casos := map[string]string{"localhost": "127.0.0.1", "otro.example": "127.0.0.1", "gate.example": "10.0.2.2", "comentado.example": "", "nota": "", "127.0.0.1": ""}
	for nombre, quiero := range casos {
		if got := hostTarget(hosts, nombre); got != quiero {
			t.Fatalf("%s: %q, va %q", nombre, got, quiero)
		}
	}
}
