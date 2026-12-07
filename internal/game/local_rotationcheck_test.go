//go:build !core

package game

// `events check` sees the activity types the dispatcher
// answers (activityOperation, the dispatcher's own function) and warns of
// the types the client operates with CS_11202 that it doesn't.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// fuenteCliente es un script del Lua del cliente 9.3.397 (fuenteLuaCliente);
// sin él, la prueba se saltea.
func fuenteCliente(t *testing.T, ruta string) string {
	t.Helper()
	dir := fuenteLuaCliente()
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ruta)))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("sin el Lua del cliente %s en %s", ruta, dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestOraculo_EventsCheck_RamasDelCliente: los tipos de las ramas de
// ActivityOperationCommand [cliente:
// controller/command/activity/activityoperationcommand.lua, sus claves
// [ActivityConst.ACTIVITY_TYPE_*], con los valores de
// model/const/activityconst.lua] están todos en checkClientOperated.
func TestOraculo_EventsCheck_RamasDelCliente(t *testing.T) {
	constantes := map[string]uint32{}
	for _, m := range regexp.MustCompile(`var_0_0\.(ACTIVITY_TYPE_[A-Z0-9_]+) = (\d+)`).FindAllStringSubmatch(fuenteCliente(t, "model/const/activityconst.lua.lua"), -1) {
		n, _ := strconv.Atoi(m[2])
		constantes[m[1]] = uint32(n)
	}
	comando := fuenteCliente(t, "controller/command/activity/activityoperationcommand.lua.lua")
	var ramas []uint32
	for _, m := range regexp.MustCompile(`\[ActivityConst\.(ACTIVITY_TYPE_[A-Z0-9_]+)\]`).FindAllStringSubmatch(comando, -1) {
		kind, ok := constantes[m[1]]
		if !ok {
			t.Fatalf("%s sin valor en activityconst.lua", m[1])
		}
		if !slices.Contains(ramas, kind) {
			ramas = append(ramas, kind)
		}
	}
	if len(ramas) != 47 {
		t.Errorf("ramas de ActivityOperationCommand: %d, la cuenta de F3 era 47", len(ramas))
	}
	for _, kind := range ramas {
		if !checkClientOperated[kind] {
			t.Errorf("tipo %d: el cliente lo opera (ActivityOperationCommand) y el chequeo no lo sabe", kind)
		}
	}
}

// TestOraculo_EventsCheck_OtrosEnvios: los comandos que mandan CS_11202 fuera
// de ActivityOperationCommand y operan un tipo propio están en
// checkClientOperated; entre ellos, el de las comisiones del evento, que lo
// manda por EventProxy:SendEventRequest.
func TestOraculo_EventsCheck_OtrosEnvios(t *testing.T) {
	coleccion := fuenteCliente(t, "controller/command/activity/activitycollectioneventcommand.lua.lua")
	if !regexp.MustCompile(`SendEventRequest\(11202,`).MatchString(coleccion) || !regexp.MustCompile(`ACTIVITY_TYPE_COLLECTION_EVENT`).MatchString(coleccion) {
		t.Fatal("activitycollectioneventcommand.lua ya no manda CS_11202 para COLLECTION_EVENT")
	}
	// 29 (Valentine's, ACTIVITY_TYPE_LOVE_LETTER) isn't operated: no client
	// code but its constant names it; its gift comes by mail (valentinemail.go)
	for _, kind := range []uint32{15, 19, 32, 51, 53, 76, 106, 109, 112, 114, 117, 118, 134, 135, 137, 140} {
		if !checkClientOperated[kind] {
			t.Errorf("tipo %d: falta en checkClientOperated", kind)
		}
	}
}

// TestLocal_EventsCheck_DelDespachador: lo que el chequeo da por atendido
// sale del despachador (activityOperation); un tipo que el cliente opera y
// el despachador no atiende es "sin handler", aunque otra lista lo nombre.
func TestLocal_EventsCheck_DelDespachador(t *testing.T) {
	for kind := uint32(0); kind < 1100; kind++ {
		got := checkServer(kind)
		switch {
		case activityOperation(kind) != nil:
			if got != checkWorks {
				t.Errorf("tipo %d: el despachador lo atiende y el chequeo dice %q", kind, got)
			}
		case checkClientOperated[kind]:
			if got != checkMissing {
				t.Errorf("tipo %d: el cliente lo opera, el despachador no, y el chequeo dice %q", kind, got)
			}
		}
		if checkClientOperated[kind] && checkOtherPackets[kind] {
			t.Errorf("tipo %d: en checkClientOperated y en checkOtherPackets", kind)
		}
	}
	// los que el chequeo decía atendidos sin estarlo; el 111 lo
	// atiende el despachador
	for _, kind := range []uint32{100, 111} {
		if got := checkServer(kind); activityOperation(kind) == nil && got != checkMissing {
			t.Errorf("tipo %d: %q, tiene que ser %q mientras el despachador no lo atienda", kind, got, checkMissing)
		}
	}
	// el canje UR (115) no opera: su canje es una compra en su tienda
	if got := checkServer(115); got != checkPassive {
		t.Errorf("tipo 115: %q, tiene que ser %q", got, checkPassive)
	}
}
