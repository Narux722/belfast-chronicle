//go:build !core

package game

// Bots de ejercicios (exercise.go, admin_social.go y
// exercisebots.go): posiciones, rivales y ranking con y sin bots.

import (
	"context"
	"testing"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// La temporada (CS_18001) guarda los rivales; el panel los muestra como bots.
func TestCaract_Ejercicios_TemporadaYPanel(t *testing.T) {
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	client := clienteFalso(c.ID)
	if err := game.handleSeasonInfo(client, &protobuf.CS_18001{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	temporada := primero[*protobuf.SC_18002](t, client, 18002)
	if len(temporada.GetTargetList()) != exerciseRivals {
		t.Fatalf("%d rivales", len(temporada.GetTargetList()))
	}
	// pedirla otra vez no los sortea de nuevo
	client = clienteFalso(c.ID)
	if err := game.handleSeasonInfo(client, &protobuf.CS_18001{Type: proto.Uint32(0)}); err != nil {
		t.Fatal(err)
	}
	otra := primero[*protobuf.SC_18002](t, client, 18002)
	for i, r := range otra.GetTargetList() {
		if r.GetId() != temporada.GetTargetList()[i].GetId() {
			t.Fatalf("los rivales cambiaron: %d -> %d", temporada.GetTargetList()[i].GetId(), r.GetId())
		}
	}
	view, err := game.Exercise(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Rivals) != exerciseRivals {
		t.Fatalf("el panel muestra %d rivales", len(view.Rivals))
	}
	for _, r := range view.Rivals {
		if !r.Bot || r.Tier == "" {
			t.Errorf("rival %d del panel: bot %v, tier %q", r.ID, r.Bot, r.Tier)
		}
	}
}

