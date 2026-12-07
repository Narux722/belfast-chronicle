//go:build !core

package game

// Bots de ejercicios (exercise.go, admin_social.go y
// exercisebots.go): posiciones, rivales y ranking con y sin bots.

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// posicionEsperada es el lugar de un comandante con score entre los bots:
// por score, y en un empate después de los de menor id.
func posicionEsperada(commanderID uint32, score int64) uint32 {
	lugar := uint32(1)
	for _, bot := range exerciseBotList {
		if int64(bot.score) > score || (int64(bot.score) == score && bot.id < commanderID) {
			lugar++
		}
	}
	return lugar
}

func TestCaract_Ejercicios_Posiciones(t *testing.T) {
	t.Run("con_bots", func(t *testing.T) {
		if len(exerciseBotList) == 0 {
			t.Fatal("exercise_bots.json real sin bots")
		}
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		standings, err := listExerciseStandings(context.Background(), game.DB.Queries, diaTienda)
		if err != nil {
			t.Fatal(err)
		}
		if len(standings) != 1+len(exerciseBotList) {
			t.Fatalf("%d posiciones, se esperaban %d", len(standings), 1+len(exerciseBotList))
		}
		for i := 1; i < len(standings); i++ {
			a, b := standings[i-1], standings[i]
			if a.Score < b.Score || (a.Score == b.Score && a.ID > b.ID) {
				t.Fatalf("orden: %d (%d) antes de %d (%d)", a.ID, a.Score, b.ID, b.Score)
			}
		}
		if got, want := standings.rank(c.ID), posicionEsperada(c.ID, 0); got != want {
			t.Fatalf("el comandante nuevo está %d, se esperaba %d", got, want)
		}
		t.Logf("%d bots; el comandante nuevo queda %d", len(exerciseBotList), standings.rank(c.ID))
	})
	t.Run("sin_bots", func(t *testing.T) {
		if err := conConfig(t, exerciseBotsFile, conEnabled(t, exerciseBotsFile, false), loadExerciseBots); err != nil {
			t.Fatal(err)
		}
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		standings, err := listExerciseStandings(context.Background(), game.DB.Queries, diaTienda)
		if err != nil {
			t.Fatal(err)
		}
		if len(standings) != 1 || standings.rank(c.ID) != 1 {
			t.Fatalf("posiciones %v", standings)
		}
	})
}

// rivales elige los rivales del comandante como al pedirlos de nuevo.
func rivales(t *testing.T, game *Game, commanderID uint32) ([]*protobuf.TARGETINFO, exerciseStandings) {
	t.Helper()
	standings, err := listExerciseStandings(context.Background(), game.DB.Queries, diaTienda)
	if err != nil {
		t.Fatal(err)
	}
	r, err := game.pickRivals(context.Background(), game.DB.Queries, standings, commanderID, diaTienda)
	if err != nil {
		t.Fatal(err)
	}
	return r, standings
}

// cercanos son los ids de las n posiciones más cercanas al comandante:
// primero las de arriba (de la más cercana), después las de abajo.
func cercanos(standings exerciseStandings, commanderID uint32, n int) []uint32 {
	lugar := int(standings.rank(commanderID)) - 1
	var ids []uint32
	for i := lugar - 1; i >= 0 && len(ids) < n; i-- {
		ids = append(ids, standings[i].ID)
	}
	for i := lugar + 1; i < len(standings) && len(ids) < n; i++ {
		ids = append(ids, standings[i].ID)
	}
	return ids
}

func TestCaract_Ejercicios_Rivales(t *testing.T) {
	comprobar := func(t *testing.T, r []*protobuf.TARGETINFO, standings exerciseStandings, pozo []uint32) {
		t.Helper()
		if len(r) != min(exerciseRivals, len(pozo)) {
			t.Fatalf("%d rivales, pozo %v", len(r), pozo)
		}
		for i, rival := range r {
			if !slices.Contains(pozo, rival.GetId()) {
				t.Errorf("rival %d fuera del pozo %v", rival.GetId(), pozo)
			}
			if rival.GetRank() != standings.rank(rival.GetId()) {
				t.Errorf("rival %d con rank %d, está %d", rival.GetId(), rival.GetRank(), standings.rank(rival.GetId()))
			}
			if i > 0 && r[i-1].GetRank() > rival.GetRank() {
				t.Error("rivales no ordenados por rank")
			}
			if exerciseBotOf(rival.GetId()) == nil || len(rival.GetVanguardShipList())+len(rival.GetMainShipList()) == 0 {
				t.Errorf("rival %d sin flota de bot", rival.GetId())
			}
		}
	}
	t.Run("pozo_igual_a_rivales", func(t *testing.T) {
		if err := conConfig(t, exerciseBotsFile, conCampos(t, exerciseBotsFile, map[string]any{"enabled": true, "rival_pool": exerciseRivals}), loadExerciseBots); err != nil {
			t.Fatal(err)
		}
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		r, standings := rivales(t, game, c.ID)
		pozo := cercanos(standings, c.ID, exerciseRivals)
		comprobar(t, r, standings, pozo)
	})
	t.Run("config_real", func(t *testing.T) {
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		r, standings := rivales(t, game, c.ID)
		comprobar(t, r, standings, cercanos(standings, c.ID, exerciseRivalPool))
		t.Logf("pozo %d, %d rivales", exerciseRivalPool, len(r))
	})
	t.Run("sin_bots", func(t *testing.T) {
		if err := conConfig(t, exerciseBotsFile, conEnabled(t, exerciseBotsFile, false), loadExerciseBots); err != nil {
			t.Fatal(err)
		}
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		if r, _ := rivales(t, game, c.ID); len(r) != 0 {
			t.Fatalf("%d rivales sin bots ni otros comandantes", len(r))
		}
	})
}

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

func TestCaract_Ejercicios_Ranking(t *testing.T) {
	ranking := func(t *testing.T) []*protobuf.ARENARANK {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, diaTienda)
		client := clienteFalso(c.ID)
		if err := game.handleArenaRank(client, &protobuf.CS_18006{Type: proto.Uint32(0)}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_18007](t, client, 18007).GetArenaRankLsit()
	}
	t.Run("con_bots", func(t *testing.T) {
		lista := ranking(t)
		if len(lista) != min(1+len(exerciseBotList), exerciseRankListMax) {
			t.Fatalf("%d en el ranking", len(lista))
		}
		bots := 0
		for _, r := range lista {
			if bot := exerciseBotOf(r.GetId()); bot != nil {
				bots++
				if r.GetDisplay().GetIcon() != bot.icon || r.GetName() != bot.name {
					t.Errorf("bot %d: %v", r.GetId(), r)
				}
			}
		}
		if bots != len(exerciseBotList) {
			t.Fatalf("%d bots en el ranking, hay %d", bots, len(exerciseBotList))
		}
	})
	t.Run("sin_bots", func(t *testing.T) {
		if err := conConfig(t, exerciseBotsFile, conEnabled(t, exerciseBotsFile, false), loadExerciseBots); err != nil {
			t.Fatal(err)
		}
		if lista := ranking(t); len(lista) != 1 {
			t.Fatalf("%d en el ranking", len(lista))
		}
	})
}
