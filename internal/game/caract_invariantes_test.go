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

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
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

func TestCaract_Pago_11501Siempre5002(t *testing.T) {
	t.Run("config_real", func(t *testing.T) {
		if shopScheme() == nil || !freePacksOn {
			t.Fatal("la configuración real tiene la tienda por rotación y los packs gratis encendidos")
		}
		cobrarTodo(t)
	})
	t.Run("sin_packs_gratis", func(t *testing.T) {
		if err := conConfig(t, "free_packs.json", texto(`{"enabled": false}`), loadFreePacks); err != nil {
			t.Fatal(err)
		}
		cobrarTodo(t)
	})
	t.Run("sin_tienda_por_rotacion", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"shop_scheme.json": texto(`{"enabled": false}`)}) {
			return
		}
		if shopScheme() != nil {
			t.Fatal("shop_scheme sigue encendido")
		}
		// sin la tienda por rotación nada pasa por ella: siempre 5002
		if r := cobrarTodo(t); len(r) != 1 || r[5002] == 0 {
			t.Fatalf("resultados %v, se esperaba solo 5002", r)
		}
	})
	t.Run("nada", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"shop_scheme.json": ausente, "free_packs.json": ausente}) {
			return
		}
		if shopScheme() != nil || freePacksOn {
			t.Fatal("la capa sigue encendida")
		}
		if r := cobrarTodo(t); len(r) != 1 || r[5002] == 0 {
			t.Fatalf("resultados %v, se esperaba solo 5002", r)
		}
	})
}

// contenidoFijo dice si el pack de pago trae algo que no se sortea (gemas o
// ítems fijos): sus cajas al azar pueden no dar nada que vaya por correo.
func contenidoFijo(id uint32) bool {
	pack := payPacks[id]
	return pack.Gems > 0 || len(pack.Drops) > 0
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

// Un pack gratis se entrega (correo y SC_11503 con la tienda por rotación;
// solo correo sin ella) y la respuesta igual es 5002: el SDK nunca se llama.
func TestCaract_Pago_PackGratisSinSDK(t *testing.T) {
	// un pack que la tienda por rotación da gratis y que tiene contenido
	elegir := func(t *testing.T) uint32 {
		state := shopScheme()
		for _, id := range state.pay {
			if _, ok := openFreePack(id); ok && contenidoFijo(id) {
				return id
			}
		}
		t.Fatal("ningún pack gratis de la tienda por rotación tiene contenido")
		return 0
	}
	t.Run("tienda_por_rotacion", func(t *testing.T) {
		id := elegir(t)
		game := nuevoJuego(t)
		commander := nuevoComandante(t, game.DB, fecha(2026, 12, 1, 12, 0))
		antes := buzon(t, game, commander.ID)
		client := clienteFalso(commander.ID)
		if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		if r := primero[*protobuf.SC_11502](t, client, 11502).GetResult(); r != 5002 {
			t.Fatalf("SC_11502 result %d", r)
		}
		if aviso := primero[*protobuf.SC_11503](t, client, 11503); aviso.GetShopId() != id {
			t.Fatalf("SC_11503 shop_id %d, se esperaba %d", aviso.GetShopId(), id)
		}
		if despues := buzon(t, game, commander.ID); despues != antes+1 {
			t.Fatalf("correos: %d -> %d, se esperaba uno nuevo", antes, despues)
		}
	})
	t.Run("solo_packs_gratis", func(t *testing.T) {
		if !enProcesoAparte(t, map[string]*string{"shop_scheme.json": texto(`{"enabled": false}`)}) {
			return
		}
		var id uint32
		for _, pid := range idsDePago(t) {
			if _, ok := openFreePack(pid); ok && contenidoFijo(pid) && !payPacks[pid].CruisePass && payPacks[pid].LevelTo == 0 && payPacks[pid].Service != payServiceMonthCard { // la Trade License manda además el paquete del día (monthcard.go)
				id = pid
				break
			}
		}
		if id == 0 {
			t.Fatal("ningún pack gratis con contenido")
		}
		game := nuevoJuego(t)
		commander := nuevoComandante(t, game.DB, fecha(2026, 12, 1, 12, 0))
		antes := buzon(t, game, commander.ID)
		client := clienteFalso(commander.ID)
		if err := game.handleCharge(client, &protobuf.CS_11501{ShopId: proto.Uint32(id)}); err != nil {
			t.Fatal(err)
		}
		ids := idsEnviados(t, client)
		if r := primero[*protobuf.SC_11502](t, client, 11502).GetResult(); r != 5002 {
			t.Fatalf("SC_11502 result %d", r)
		}
		for _, x := range ids {
			if x == 11503 {
				t.Fatalf("sin la tienda por rotación no se avisa SC_11503 (se mandó %v)", ids)
			}
		}
		if despues := buzon(t, game, commander.ID); despues != antes+1 {
			t.Fatalf("correos: %d -> %d, se esperaba uno nuevo", antes, despues)
		}
	})
}

// Un JSON de la capa con un error deja esa función apagada, con su línea en
// el log, y el servidor arranca con el resto.
func TestCaract_Config_JSONRoto(t *testing.T) {
	roto := texto(`{"enabled": tru`)
	if !enProcesoAparte(t, map[string]*string{
		"fast_timers.json":   roto, // cargador de la lista de loadGameData
		"shop_scheme.json":   roto, // leído una vez (sync.OnceValue)
		"chapter_stars.json": roto, // leído una vez, mixto
	}) {
		return
	}
	// TestMain ya corrió loadGameData sin error (si no, no se llega acá)
	if len(fastTimers.rules) != 0 {
		t.Errorf("fast_timers roto quedó con %d reglas", len(fastTimers.rules))
	}
	if shopScheme() != nil {
		t.Error("shop_scheme roto quedó encendido")
	}
	if allStarsOnWin() {
		t.Error("chapter_stars roto dejó all_stars_on_win encendido")
	}
	// el resto, encendido como en la configuración real
	if !infiniteResources.Enabled || !freePacksOn {
		t.Errorf("las demás funciones se apagaron: infinite %v, free packs %v", infiniteResources.Enabled, freePacksOn)
	}
	visto := false
	for _, e := range logger.Recent(0) {
		if e.Scope != "LocalConfig" || e.Level != logger.LOG_LEVEL_WARN {
			continue
		}
		for _, f := range e.Fields {
			if f.Key == "file" && f.Value == "fast_timers.json" {
				visto = true
			}
		}
	}
	if !visto {
		t.Error("falta la línea LocalConfig file=fast_timers.json en el log")
	}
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
