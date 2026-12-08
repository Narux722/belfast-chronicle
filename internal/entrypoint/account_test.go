package entrypoint

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gateway"
)

// baseConComandantes arma una base nueva con dos comandantes y devuelve su
// ruta y sus filas.
func baseConComandantes(t *testing.T) (string, db.Commander, db.Commander) {
	t.Helper()
	ruta := filepath.Join(t.TempDir(), "belfast.db")
	store, err := db.Open(ruta)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	crear := func(cuenta uint32, nombre string) db.Commander {
		c, err := store.CreateCommander(ctx, db.CreateCommanderParams{AccountID: cuenta, Name: nombre, StarterShip: 101171, RegisteredAt: 1})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	uno, dos := crear(3477593005, "Uno"), crear(77, "Dos")
	if _, err := store.Close(); err != nil {
		t.Fatal(err)
	}
	return ruta, uno, dos
}

func cuenta(t *testing.T, ruta, usuario string) (db.InnerAccount, bool) {
	t.Helper()
	store, err := db.Open(ruta)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fila, err := store.GetInnerAccount(context.Background(), usuario)
	return fila, err == nil
}

// TestMotor_Cuenta_AtarUnUsuarioAUnComandante: `account link` deja una
// cuenta de login propio con la cuenta del comandante que ya existe, sea
// cual sea la cuenta con la que se creó, y con el hash de la contraseña que
// el gateway compara. Atar otro usuario al mismo comandante reemplaza el
// anterior; un usuario de otro comandante no se pisa.
func TestMotor_Cuenta_AtarUnUsuarioAUnComandante(t *testing.T) {
	ruta, uno, dos := baseConComandantes(t)
	ahora := time.Unix(1_800_000_000, 0)

	lineas, err := runAccountLink(ruta, "capitan", uno.ID, "clave de prueba", ahora)
	if err != nil {
		t.Fatal(err)
	}
	fila, ok := cuenta(t, ruta, "capitan")
	if !ok || fila.AccountID != uno.AccountID || !bytes.Equal(fila.PasswordHash, gateway.InnerPasswordHash("clave de prueba")) || fila.RegisteredAt != ahora.Unix() {
		t.Fatalf("la cuenta quedó %+v (ok %v); líneas %v", fila, ok, lineas)
	}

	// otro usuario para el mismo comandante: el anterior deja de existir
	if _, err := runAccountLink(ruta, "almirante", uno.ID, "otra clave", ahora); err != nil {
		t.Fatal(err)
	}
	if _, ok := cuenta(t, ruta, "capitan"); ok {
		t.Error("el usuario anterior del comandante tenía que irse")
	}
	if fila, ok := cuenta(t, ruta, "almirante"); !ok || fila.AccountID != uno.AccountID {
		t.Errorf("almirante: %+v (ok %v)", fila, ok)
	}
	// la misma contraseña otra vez: se puede volver a atar el mismo usuario (cambia la clave)
	if _, err := runAccountLink(ruta, "almirante", uno.ID, "clave nueva", ahora); err != nil {
		t.Fatal(err)
	}
	if fila, _ := cuenta(t, ruta, "almirante"); !bytes.Equal(fila.PasswordHash, gateway.InnerPasswordHash("clave nueva")) {
		t.Error("volver a atar el mismo usuario tenía que cambiar la contraseña")
	}

	// un usuario que ya entra a otro comandante no se pisa
	if _, err := runAccountLink(ruta, "almirante", dos.ID, "x", ahora); err == nil || !strings.Contains(err.Error(), "another account") {
		t.Errorf("atar a otro comandante un usuario tomado: %v", err)
	}
	// ni se acepta un comandante que no existe, una contraseña vacía o un usuario vacío
	for _, caso := range []struct {
		usuario, clave string
		comandante     uint32
	}{{"x", "y", 999}, {"x", "", dos.ID}, {" ", "y", dos.ID}} {
		if _, err := runAccountLink(ruta, caso.usuario, caso.comandante, caso.clave, ahora); err == nil {
			t.Errorf("%+v tenía que rechazarse", caso)
		}
	}

	lista, err := runAccountList(ruta)
	if err != nil || len(lista) != 1 || !strings.Contains(lista[0], "almirante") || !strings.Contains(lista[0], `"Uno"`) {
		t.Errorf("lista %v (%v)", lista, err)
	}
	if _, err := runAccountUnlink(ruta, "almirante"); err != nil {
		t.Fatal(err)
	}
	if _, ok := cuenta(t, ruta, "almirante"); ok {
		t.Error("unlink tenía que sacar la cuenta")
	}
	if _, err := runAccountUnlink(ruta, "almirante"); err == nil {
		t.Error("sacar una cuenta que no existe tenía que avisar")
	}
}

// TestMotor_Cuenta_LaContrasenaEsLaPrimeraLinea: la contraseña se lee de la
// entrada, sin el fin de línea, y no hay contraseña sin entrada.
func TestMotor_Cuenta_LaContrasenaEsLaPrimeraLinea(t *testing.T) {
	for entrada, quiere := range map[string]string{"secreta\n": "secreta", "con espacios \r\notra\n": "con espacios ", "sin fin": "sin fin"} {
		var aviso bytes.Buffer
		if clave, err := readPassword(strings.NewReader(entrada), &aviso); err != nil || clave != quiere {
			t.Errorf("%q: %q (%v), quería %q", entrada, clave, err, quiere)
		}
	}
	if _, err := readPassword(strings.NewReader(""), &bytes.Buffer{}); err == nil {
		t.Error("sin entrada no hay contraseña")
	}
}
