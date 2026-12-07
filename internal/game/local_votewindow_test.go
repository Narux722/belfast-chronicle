//go:build !core

package game

// La ronda de votación en la ventana de la rotación (capa,
// gamedata/local_rotation.go).

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestLocal_Rotacion_VotoEnSuVentana: con r11 activa desde hoy, la ronda
// 41 de su votación (1094) vota y se muestra en la ventana de la rotación
// (su time_vote oficial es de diciembre de 2025, y VoteGroup:GetStage la
// daba por cerrada); el time_vote queda como [inicio, fin], la forma que
// indexan las pantallas de votación.
func TestLocal_Rotacion_VotoEnSuVentana(t *testing.T) {
	ruta, err := rutaServer("event_rotation.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	var rotacion map[string]any
	if err := json.Unmarshal(raw, &rotacion); err != nil {
		t.Fatal(err)
	}
	rot := rotacionCon(t, 1094) // la de la votación (r11 en la numeración vieja)
	if rot == "" {
		t.Skip("ninguna rotación abre 1094")
	}
	rotacion["active"] = rot
	rotacion["activated_at"] = hoyDelServidor()
	nuevo, err := json.Marshal(rotacion)
	if err != nil {
		t.Fatal(err)
	}
	if !enProcesoAparte(t, map[string]*string{"event_rotation.json": texto(string(nuevo))}) {
		return
	}
	ahora := time.Now()
	if _, abierta := openActivity(1094, ahora); !abierta {
		t.Fatalf("1094 no está abierta con %s", rot)
	}
	ronda := voteRounds()[41]
	if !ronda.TimeVote.Open(ahora) || ronda.TimeVote.Always {
		t.Errorf("ronda 41: time_vote %+v, tiene que abarcar hoy como [inicio, fin]", ronda.TimeVote)
	}
}
