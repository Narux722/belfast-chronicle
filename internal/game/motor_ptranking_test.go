package game

// El total de un ranking de PT (PT_RANK, tipo 16) después de una batalla.
// El juego muestra en los mapas del
// evento "Total: x<data1>" del ranking (LevelScene ptTotal,
// PTRankActivity:GetTotalPtCount = data1); el servidor guarda el total en la
// página (data1 del tipo 74/174) y al entrar lo copia al ranking
// (localActivityInfo, ptRankEarned). El aviso después de la batalla tiene que
// traer lo mismo: antes llevaba lo guardado en el ranking (0) y el juego
// mostraba x0 hasta volver a entrar.

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func TestMotor_EventPT_RankingTrasBatalla(t *testing.T) {
	now := time.Now()
	// un recurso con página y ranking abiertos (la rotación de la prueba)
	var recurso, ranking uint32
	paginas := map[uint32]bool{}
	for _, config := range openActivities(now) {
		if config.Type == activityTypePTBuff || config.Type == activityTypePTBuffMark2 {
			if row, ok := eventPages().pts[config.ConfigID]; ok && row.Type == 1 {
				paginas[row.Pt] = true
			}
		}
	}
	for _, config := range openActivities(now) {
		if config.Type == activityTypePtRank && paginas[config.ConfigID] {
			recurso, ranking = config.ConfigID, config.ID
			break
		}
	}
	if ranking == 0 {
		t.Skip("ningún ranking de PT con página abierto en la rotación de la prueba")
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := t.Context()
	tx, _, err := game.commit(ctx, c.ID, func(tx *Tx) error { return tx.creditResourcePT(recurso, 480) })
	if err != nil {
		t.Fatal(err)
	}
	var pagina, rank uint32
	vistos := false
	for _, msg := range tx.pushesAfterReply {
		push, ok := msg.(*protobuf.SC_11201)
		if !ok {
			continue
		}
		info := push.GetActivityInfo()
		if info.GetId() == ranking {
			rank, vistos = info.GetData1(), true
		} else {
			pagina = max(pagina, info.GetData1())
		}
	}
	if !vistos {
		t.Fatalf("sin aviso del ranking %d", ranking)
	}
	if pagina != 480 || rank != pagina {
		t.Errorf("recurso %d: la página avisa %d, el ranking %d (tiene que ser el total de la página)", recurso, pagina, rank)
	}
}
