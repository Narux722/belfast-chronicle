package game

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestEngine_Puzzles_CompletingGivesSomething: every puzzle gives something for being
// complete or for its pieces; one that gives nothing known refuses the claim, which
// could never be made again.
func TestEngine_Puzzles_CompletingGivesSomething(t *testing.T) {
	tables, err := puzzleData()
	if err != nil || tables == nil || len(tables.rows) == 0 {
		t.Fatalf("the puzzles: %v", err)
	}
	game := newGame(t)
	unknown := uint32(0)
	for id, row := range tables.rows {
		if config, known := activityConfigs[id]; !known || config.Type != activityTypePuzzle {
			continue
		}
		if len(puzzleCompletionDrops(tables.clients[id])) > 0 || len(puzzleCompleteDrops(id)) > 0 || row.givesByPiece(id) {
			continue
		}
		unknown++
		t.Logf("nothing known for the puzzle %d", id)
		openTestActivity(t, id, activityTypePuzzle)
		commander := newTestCommander(t, game.DB, time.Now()).ID
		inTx(t, game, commander, func(tx *Tx) error {
			for _, piece := range row.pieces() {
				if err := tx.SetActivityKeyValue(tx.ctx, commander, id, puzzlePlacedList, piece, 1); err != nil {
					return err
				}
			}
			return nil
		})
		if reply := operate(t, game, commander, &protobuf.CS_11202{ActivityId: proto.Uint32(id), Cmd: proto.Uint32(puzzleComplete)}); reply.GetResult() == 0 {
			t.Errorf("the puzzle %d is taken as claimed and gives nothing", id)
		}
	}
	if _, known := tables.rows[5093]; known && len(puzzleCompleteDrops(5093)) == 0 {
		t.Error("the seven Secret Orbs give nothing")
	}
}
