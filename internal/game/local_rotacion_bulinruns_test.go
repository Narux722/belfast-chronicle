//go:build !core

package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// cerrarActividad deja id cerrada durante la prueba (su ventana en el pasado).
func cerrarActividad(t *testing.T, id uint32) {
	t.Helper()
	vieja, existia := activityConfigs[id]
	if !existia {
		t.Fatalf("%d: no está en activity_template", id)
	}
	cerrada := vieja
	cerrada.Time = gamedata.Window{Start: time.Unix(0, 0), End: time.Unix(1, 0)}
	activityConfigs[id] = cerrada
	t.Cleanup(func() { activityConfigs[id] = vieja })
}

// TestMotor_BulinDeLaTiendaEnLasOtrasCorridas: las
// corridas de 2023 (4733, r02) y 2025 (5879, r08) del rompecabezas de Bulins
// esconden una pista en NewShopsScene, que el cliente 9.3.397 no abre; como
// 5267, van a NewShopMainScene sin cambiar el orden.
func TestMotor_BulinDeLaTiendaEnLasOtrasCorridas(t *testing.T) {
	filas, err := gamedata.Table[struct {
		PickupViews json.RawMessage `json:"pickup_views"`
		Pickup      []uint32        `json:"pickup_picturepuzzle"`
	}]("activity_event_picturepuzzle")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{4733, 5879} {
		var vistas []string
		if err := json.Unmarshal(filas[id].PickupViews, &vistas); err != nil {
			t.Fatalf("pickup_views de %d: %s", id, filas[id].PickupViews)
		}
		if !slices.Contains(vistas, "NewShopMainScene") || slices.Contains(vistas, "NewShopsScene") {
			t.Errorf("pickup_views de %d: %v", id, vistas)
		}
		if len(vistas) != len(filas[id].Pickup) {
			t.Errorf("%d: %d pantallas para %d piezas", id, len(vistas), len(filas[id].Pickup))
		}
	}
}

// TestMotor_PistasDeMapaDeLasOtrasCorridas: las pistas de mapa de
// 2025 (5879: 1-4 y 2-4, cajas 10133-10134) y 2026 (50493: cajas 10145-10146)
// salen como las de 2024, y completar da su skin; la de 2023 (4733) usa las
// cajas de 2024 y cada caja da la pista del rompecabezas abierto.
func TestMotor_PistasDeMapaDeLasOtrasCorridas(t *testing.T) {
	ctx := context.Background()
	mapa := func(t *testing.T, game *Game, commanderID, capitulo uint32) *chapterSession {
		t.Helper()
		session := &chapterSession{template: chapterTemplateFor(capitulo, false)}
		session.info = newChapter(session.template, sortieFleets{}, uint32(time.Now().Unix()))
		if err := placePuzzleClues(ctx, game.DB.Queries, commanderID, session, time.Now()); err != nil {
			t.Fatal(err)
		}
		return session
	}
	cajas := func(s *chapterSession) []uint32 {
		var out []uint32
		for _, cell := range s.info.CellList {
			if cell.GetItemType() == attachBox && puzzleClueDrops(cell.GetItemId()) != nil {
				out = append(out, cell.GetItemId())
			}
		}
		return out
	}
	casos := []struct {
		actividad uint32
		pistas    []struct{ capitulo, caja, pieza uint32 }
		skin      uint32
	}{
		{5879, []struct{ capitulo, caja, pieza uint32 }{{104, 10133, 65583}, {204, 10134, 65585}}, 100021},
		{50493, []struct{ capitulo, caja, pieza uint32 }{{104, 10145, 60602}, {204, 10146, 60604}}, 100002},
		{4733, []struct{ capitulo, caja, pieza uint32 }{{102, 10129, 60306}, {202, 10130, 60308}, {104, 10131, 60310}, {204, 10132, 60312}}, 0},
	}
	for _, caso := range casos {
		t.Run(fmt.Sprint(caso.actividad), func(t *testing.T) {
			for _, otra := range []uint32{5267, 4733, 5879, 50493} {
				if otra != caso.actividad {
					cerrarActividad(t, otra)
				}
			}
			abrirActividad(t, caso.actividad, activityTypePuzzle)
			game := nuevoJuego(t)
			c := nuevoComandante(t, game.DB, diaTienda)
			for _, p := range caso.pistas {
				got := cajas(mapa(t, game, c.ID, p.capitulo))
				if !slices.Contains(got, p.caja) {
					t.Fatalf("%d, capítulo %d: cajas %v, se esperaba %d", caso.actividad, p.capitulo, got, p.caja)
				}
				drops := puzzleClueDrops(p.caja)
				if len(drops) != 1 || drops[0].GetId() != p.pieza {
					t.Fatalf("%d: la caja %d da %v, se esperaba la pieza %d", caso.actividad, p.caja, drops, p.pieza)
				}
			}
			if caso.skin == 0 {
				return
			}
			fila, err := gamedata.Table[struct {
				Drop   []uint32 `json:"drop_picturepuzzle"`
				Pickup []uint32 `json:"pickup_picturepuzzle"`
			}]("activity_event_picturepuzzle")
			if err != nil {
				t.Fatal(err)
			}
			enTx(t, game, c.ID, func(tx *Tx) error {
				for _, pieza := range fila[caso.actividad].Drop {
					if err := tx.grantDrops(puzzleClueDrops(cajaDe(caso.pistas, pieza))); err != nil {
						return err
					}
				}
				return nil
			})
			for _, pieza := range append(slices.Clone(fila[caso.actividad].Drop), fila[caso.actividad].Pickup...) {
				if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(caso.actividad), Cmd: proto.Uint32(2), Arg1: proto.Uint32(pieza)}).GetResult(); r != 0 {
					t.Fatalf("%d: colocar la pieza %d: result %d", caso.actividad, pieza, r)
				}
			}
			fin := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(caso.actividad), Cmd: proto.Uint32(1)})
			if fin.GetResult() != 0 || !slices.ContainsFunc(fin.GetAwardList(), func(d *protobuf.DROPINFO) bool { return d.GetType() == 7 && d.GetId() == caso.skin }) {
				t.Errorf("%d: completar da result %d, premios %v; se esperaba la skin %d", caso.actividad, fin.GetResult(), fin.GetAwardList(), caso.skin)
			}
		})
	}
}

// cajaDe es la caja de la pista pieza.
func cajaDe(pistas []struct{ capitulo, caja, pieza uint32 }, pieza uint32) uint32 {
	for _, p := range pistas {
		if p.pieza == pieza {
			return p.caja
		}
	}
	return 0
}

// TestMotor_EtapaSecretaDeLosBulins: el botón del Bulin lanza
// config_client.lastChapter (AprilFoolDiscoveryRePage:GetLinkStage); en las
// cuatro corridas tiene que ser la etapa del rompecabezas
// (activity_event_picturepuzzle.chapter). La de 2023 (4733) decía 136004.
func TestMotor_EtapaSecretaDeLosBulins(t *testing.T) {
	actividades, err := gamedata.Table[struct {
		ConfigClient json.RawMessage `json:"config_client"`
	}]("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	puzzles, err := gamedata.Table[struct {
		Chapter uint32 `json:"chapter"`
	}]("activity_event_picturepuzzle")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint32{4733, 5267, 5879, 50493} {
		var cc struct {
			LastChapter uint32 `json:"lastChapter"`
		}
		if err := json.Unmarshal(actividades[id].ConfigClient, &cc); err != nil {
			t.Fatalf("%d: %v", id, err)
		}
		if cc.LastChapter != puzzles[id].Chapter {
			t.Errorf("%d: lastChapter %d, la etapa del rompecabezas es %d", id, cc.LastChapter, puzzles[id].Chapter)
		}
	}
}

// TestMotor_BulinDeLaTiendaEnLaPantallaDelCliente: la
// pista de la tienda de Golden Awakening (5267) apunta a la tienda del
// cliente 9.3.397, NewShopMainScene (ShowAprilFoolBulin busca por __cname);
// NewShopsScene ya no la abre nada.
func TestMotor_BulinDeLaTiendaEnLaPantallaDelCliente(t *testing.T) {
	filas, err := gamedata.Table[struct {
		PickupViews json.RawMessage `json:"pickup_views"`
	}]("activity_event_picturepuzzle")
	if err != nil {
		t.Fatal(err)
	}
	var vistas []string
	if err := json.Unmarshal(filas[5267].PickupViews, &vistas); err != nil {
		t.Fatalf("pickup_views de 5267: %s", filas[5267].PickupViews)
	}
	if !slices.Contains(vistas, "NewShopMainScene") || slices.Contains(vistas, "NewShopsScene") {
		t.Errorf("pickup_views de 5267: %v", vistas)
	}
}
