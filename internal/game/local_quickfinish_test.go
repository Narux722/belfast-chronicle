//go:build !core

package game

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_TerminarYa_ConstruccionYaTerminada (log del 2026-12-06: nueve
// CS_12008 rechazados seguidos): con construcciones de 5 s el servidor las
// termina antes que el reloj del juego, que pide terminarlas con Quick
// Finisher. Con los tiempos rápidos se responde hecho, sin posiciones (el
// juego no descuenta nada) y sin gastar el ítem; sin construcción en esa
// posición sigue rechazado.
func TestLocal_TerminarYa_ConstruccionYaTerminada(t *testing.T) {
	if !fastOn(timerBuild) {
		t.Skip("fast_timers.json sin construcciones rápidas")
	}
	game := nuevoJuego(t)
	com := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	if _, err := game.DB.CreateBuild(ctx, db.CreateBuildParams{CommanderID: com.ID, PoolID: 2, TemplateID: 101011, Duration: 5, FinishTime: time.Now().Unix() - 2}); err != nil {
		t.Fatal(err)
	}
	pedir := func(pos uint32) *protobuf.SC_12009 {
		cliente := clienteFalso(com.ID)
		if err := game.handleBuildQuickFinish(cliente, &protobuf.CS_12008{Type: proto.Uint32(1), PosList: []uint32{pos}}); err != nil {
			t.Fatal(err)
		}
		for _, e := range enviados(t, cliente) {
			if r, ok := e.Msg.(*protobuf.SC_12009); ok {
				return r
			}
		}
		t.Fatal("sin SC_12009")
		return nil
	}
	if r := pedir(1); r.GetResult() != 0 || len(r.GetPosList()) != 0 {
		t.Errorf("construcción ya terminada: result %d, pos %v", r.GetResult(), r.GetPosList())
	}
	if r := pedir(5); r.GetResult() == 0 {
		t.Error("posición sin construcción aceptada")
	}
}
