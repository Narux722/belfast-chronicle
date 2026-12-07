//go:build !core

package game

// Invariantes críticos: lo que ningún cambio puede romper.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// idsDePago son los packs de pago (pay_data_display.json de la copia) más
// ids que no existen.
func idsDePago(t *testing.T) []uint32 {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(datosPrueba, "EN", "server", "pay_data_display.json"))
	if err != nil {
		t.Fatal(err)
	}
	var filas map[string]json.RawMessage
	if err := json.Unmarshal(raw, &filas); err != nil {
		t.Fatal(err)
	}
	ids := []uint32{0, 1, 999999}
	for k := range filas {
		if id, err := strconv.ParseUint(k, 10, 32); err == nil {
			ids = append(ids, uint32(id))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// cobrarTodo pide cada pack de pago (CS_11501) y su devolución (CS_11513) y
// comprueba que la respuesta nunca es 0: con 0 el juego llamaría al SDK de
// la tienda y cobraría de verdad. Hoy es 5002, salvo que la
// tienda por rotación rechace un canje de gemas por petróleo (6 límite, 1
// sin petróleo). Devuelve cuántas respuestas hubo de cada resultado.
func cobrarTodo(t *testing.T) map[uint32]int {
	t.Helper()
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, fecha(2026, 12, 1, 12, 0))
	resultados := map[uint32]int{}
	for _, id := range idsDePago(t) {
		client := clienteFalso(commander.ID)
		if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatalf("CS_11501 %d: %v", id, err)
		}
		r := primero[*protobuf.SC_11502](t, client, 11502).GetResult()
		resultados[r]++
		switch r {
		case 5002, chargeLimitReached, chargeNoOil:
		default:
			t.Errorf("CS_11501 %d: SC_11502 result %d", id, r)
		}
		client = clienteFalso(commander.ID)
		if err := game.handleRefundCharge(client, &protobuf.CS_11513{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		if r := primero[*protobuf.SC_11514](t, client, 11514).GetResult(); r != 5002 {
			t.Errorf("CS_11513 %d: SC_11514 result %d", id, r)
		}
	}
	if resultados[0] > 0 {
		t.Fatalf("CS_11501 respondió 0 %d veces", resultados[0])
	}
	t.Logf("resultados de SC_11502: %v", resultados)
	return resultados
}

// buzon cuenta los correos del comandante.
func buzon(t *testing.T, game *Game, commanderID uint32) int64 {
	t.Helper()
	n, err := game.DB.CountInboxMails(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Las reglas de table_overrides.json cambian las tablas cargadas en memoria;
// los archivos de las tablas quedan como estaban. Con la regla apagada
// ("disabled": true) la tabla es la del archivo.
func TestCaract_Overrides_EnMemoria(t *testing.T) {
	leerArchivo := func(t *testing.T) (int, []byte) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(datosPrueba, "EN", "ShareCfg", "gameset.json"))
		if err != nil {
			t.Fatal(err)
		}
		var filas map[string]struct {
			KeyValue int `json:"key_value"`
		}
		if err := json.Unmarshal(raw, &filas); err != nil {
			t.Fatal(err)
		}
		return filas["max_oil"].KeyValue, raw
	}
	t.Run("encendida", func(t *testing.T) {
		enArchivo, antes := leerArchivo(t)
		gameset, err := gamedata.Gameset()
		if err != nil {
			t.Fatal(err)
		}
		if gameset["max_oil"] != 999999 {
			t.Fatalf("max_oil en memoria %d, la regla dice 999999", gameset["max_oil"])
		}
		if enArchivo == 999999 {
			t.Fatal("el archivo ya tiene 999999: la prueba no distingue")
		}
		_, despues := leerArchivo(t)
		if !bytes.Equal(antes, despues) {
			t.Fatal("gameset.json cambió en disco")
		}
		real, err := os.ReadFile(filepath.Join(datosReales, "EN", "ShareCfg", "gameset.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(real, despues) {
			t.Fatal("la copia de gameset.json no es igual a la real")
		}
	})
	t.Run("apagada", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(datosReales, "EN", "server", "table_overrides.json"))
		if err != nil {
			t.Fatal(err)
		}
		var reglas map[string]json.RawMessage
		if err := json.Unmarshal(raw, &reglas); err != nil {
			t.Fatal(err)
		}
		var gameset []map[string]any
		if err := json.Unmarshal(reglas["gameset"], &gameset); err != nil {
			t.Fatal(err)
		}
		for _, regla := range gameset {
			regla["disabled"] = true
		}
		reglas["gameset"], _ = json.Marshal(gameset)
		nuevo, _ := json.Marshal(reglas)
		if !enProcesoAparte(t, map[string]*string{"table_overrides.json": texto(string(nuevo))}) {
			return
		}
		enArchivo, _ := leerArchivo(t)
		gs, err := gamedata.Gameset()
		if err != nil {
			t.Fatal(err)
		}
		if int(gs["max_oil"]) != enArchivo {
			t.Fatalf("con la regla apagada max_oil %d, el archivo dice %d", gs["max_oil"], enArchivo)
		}
	})
}
