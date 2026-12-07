package game

// Auditoría C de las rotaciones (2026-12-04): misiones de evento con un
// sub_type que el servidor no contaba (questmore.go y los eventos 14, 82,
// 122 y 123).

import (
	"context"
	"testing"
)

// progresoDe es el progreso que el servidor calcula para una misión.
func progresoDe(t *testing.T, game *Game, commanderID, tarea uint32) uint32 {
	t.Helper()
	config, ok := taskConfigs[tarea]
	if !ok {
		t.Fatalf("la misión %d no está en task_data_template", tarea)
	}
	valor, _, err := newQuestState(context.Background(), game.DB.Queries, commanderID).progress(config)
	if err != nil {
		t.Fatal(err)
	}
	return valor
}

