package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_PistasDelRompecabezasEnElMapa: con Golden
// Awakening (5267) abierta, 1-2, 2-2, 1-4 y 2-4 traen la caja de su pista
// mientras no se tiene; abrirla da la pista (ítem virtual), que se coloca con
// cmd 2. Completar (cmd 1) da la skin de Prototype Bulin MKII.
func TestMotor_PistasDelRompecabezasEnElMapa(t *testing.T) {
	abrirActividad(t, 5267, activityTypePuzzle)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := context.Background()
	mapa := func(capitulo uint32) *chapterSession {
		t.Helper()
		session := &chapterSession{template: chapterTemplateFor(capitulo, false)}
		session.info = newChapter(session.template, sortieFleets{}, uint32(time.Now().Unix()))
		if err := placePuzzleClues(ctx, game.DB.Queries, c.ID, session, time.Now()); err != nil {
			t.Fatal(err)
		}
		return session
	}
	caja := func(s *chapterSession) uint32 {
		for _, cell := range s.info.CellList {
			if cell.GetItemType() == attachBox && puzzleClueDrops(cell.GetItemId()) != nil {
				return cell.GetItemId()
			}
		}
		return 0
	}
	if caja(mapa(101)) != 0 {
		t.Error("1-1 trae una caja de pista")
	}
	for _, p := range []struct{ capitulo, pista uint32 }{{102, 60471}, {202, 60473}, {104, 60475}, {204, 60477}} {
		box := caja(mapa(p.capitulo))
		drops := puzzleClueDrops(box)
		if box == 0 || len(drops) != 1 || drops[0].GetType() != dropTypeVItem || drops[0].GetId() != p.pista {
			t.Errorf("capítulo %d: caja %d da %v, se esperaba la pista %d", p.capitulo, box, drops, p.pista)
			continue
		}
		enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(drops) })
		if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5267), Cmd: proto.Uint32(2), Arg1: proto.Uint32(p.pista)}).GetResult(); r != 0 {
			t.Errorf("colocar la pista %d: result %d", p.pista, r)
		}
		if caja(mapa(p.capitulo)) != 0 {
			t.Errorf("capítulo %d: la caja vuelve con la pista ya tenida", p.capitulo)
		}
	}
	for _, p := range []uint32{60472, 60474, 60476, 60478, 60479, 60480, 60481} {
		if r := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5267), Cmd: proto.Uint32(2), Arg1: proto.Uint32(p)}).GetResult(); r != 0 {
			t.Fatalf("colocar la pista de pantalla %d: result %d", p, r)
		}
	}
	fin := operar(t, game, c.ID, &protobuf.CS_11202{ActivityId: proto.Uint32(5267), Cmd: proto.Uint32(1)})
	if fin.GetResult() != 0 || len(fin.GetAwardList()) != 1 || fin.GetAwardList()[0].GetType() != 7 || fin.GetAwardList()[0].GetId() != 100011 {
		t.Errorf("completar: result %d, premios %v", fin.GetResult(), fin.GetAwardList())
	}
}
