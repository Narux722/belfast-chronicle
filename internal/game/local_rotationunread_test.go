//go:build !core

package game

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestLocal_Rotation_UnreadFileStops: with an event_rotation.json that can't be read, or
// none and a base that was playing a rotation, the server doesn't start; a base that
// never played one does without the file.
func TestLocal_Rotation_UnreadFileStops(t *testing.T) {
	if !inProcessApart(t, map[string]*string{"event_rotation.json": text(`{"active": "r01",`)}) {
		return
	}
	game := newGame(t)
	newTestCommander(t, game.DB, time.Now())
	path, err := pathServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := game.rotationSwitch(); err == nil {
		t.Error("it starts with a file that can't be read")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := game.rotationSwitch(); err != nil {
		t.Errorf("a base without a rotation: %v", err)
	}
	err = game.DB.InTx(context.Background(), func(q *db.Queries) error {
		return writeSlotJSON(context.Background(), q, rotationCurrentKey, rotationCurrent{ID: "r01", Generation: "test"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := game.rotationSwitch(); err == nil {
		t.Error("it starts without the file of the rotation being played")
	}
}
