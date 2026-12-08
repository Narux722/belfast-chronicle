//go:build !core

package gamedata

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// subida arma una fila de aviso de subida (tipo 26) para las pruebas.
func subida(t *testing.T, inicio string, cliente string) (activityRow, map[string]json.RawMessage) {
	t.Helper()
	fila := activityRow{Type: activityTypePoolRateUp}
	if inicio != "" {
		dia, err := time.Parse(time.DateOnly, inicio)
		if err != nil {
			t.Fatal(err)
		}
		fila.Time.Start = dia
	}
	return fila, map[string]json.RawMessage{"config_client": json.RawMessage(cliente)}
}

// TestLocal_Rotacion_UnaSubidaPorPool: de varias subidas del mismo pool
// permanente queda abierta la más nueva, con su fondo, las naves de todas en
// su rate_tip (una nave repetida, con la línea de la más nueva) y los textos
// de todas; las demás quedan cerradas. Un pool con una sola no cambia.
func TestLocal_Rotacion_UnaSubidaPorPool(t *testing.T) {
	t.Setenv("BELFAST_DATA", t.TempDir()) // sin reglas de tablas
	oficial := map[uint32]activityRow{}
	campos := map[uint32]map[string]json.RawMessage{}
	poner := func(id uint32, inicio, cliente string) {
		oficial[id], campos[id] = subida(t, inicio, cliente)
	}
	poner(30850, "2022-10-13", `{"id": 1, "bg": "loadingbg/bg_build_1_act", "buildship_tip": "Rate UP for Kazagumo and more!",
		"rate_tip": ["<color=#ffde38>Super Rare</color>：7%", "<color=#d797ff>Elite</color>：12%", "Common：55%",
		"<color=#ffde38>Ryuuhou</color>：2.0%(<color=#92fc63>up!</color>)", " ",
		"<color=#ffde38>Kazagumo</color>：2.0%(<color=#92fc63>up!</color>)",
		"<color=#d797ff>Shirayuki</color>：2.5%(<color=#92fc63>up!</color>)"]}`)
	poner(30857, "2022-11-17", `{"id": 1, "bg": "loadingbg/bg_build_rot_30857", "buildship_tip": "Rate UP for Taihou μ and more!",
		"rate_tip": ["<color=#ffde38>Super Rare</color>: 7%", "<color=#d797ff>Elite</color>: 12%", "Common: 30%",
		"<color=#ffde38>Taihou μ </color>: 2.0%(<color=#92FC63>up</color>)",
		"<color=#ffde38>Kazagumo</color>: 1.0%"]}`)
	poner(30852, "2022-10-13", `{"id": 2, "buildship_tip": "Allen M. Sumner added", "rate_tip": ["<color=#ffde38>Super Rare</color>：7%"]}`)
	poner(30999, "2022-12-01", `{"id": 1, "buildship_tip": "no la abre la rotación", "rate_tip": []}`)
	oficial[100] = activityRow{Type: activityTypeLimitedBuild}
	campos[100] = map[string]json.RawMessage{"config_client": json.RawMessage(`{"id": 1}`)}
	rotacion := RotationEntry{ID: "r01", Events: []RotationEvent{
		{Name: "a", Activities: []uint32{30850, 30852, 100}},
		{Name: "b", Activities: []uint32{30857, 30999, 30850}},
	}}
	abre := func(id uint32) bool { return id != 30999 }

	cerradas, reglas := mergedRateUps(rotacion, oficial, campos, abre)
	if len(cerradas) != 1 || cerradas[30850] != 30857 {
		t.Fatalf("cerradas: %v, quería 30850 -> 30857", cerradas)
	}
	if len(reglas) != 1 || !slices.Equal(reglas[0].IDs, []uint32{30857}) {
		t.Fatalf("reglas: %+v, quería una sobre 30857", reglas)
	}
	var cliente struct {
		ID   uint32   `json:"id"`
		BG   string   `json:"bg"`
		Text string   `json:"buildship_tip"`
		Tip  []string `json:"rate_tip"`
	}
	if err := json.Unmarshal(reglas[0].Set["config_client"], &cliente); err != nil {
		t.Fatal(err)
	}
	if cliente.ID != 1 || cliente.BG != "loadingbg/bg_build_rot_30857" {
		t.Errorf("pool %d y fondo %q: quería los de la más nueva", cliente.ID, cliente.BG)
	}
	if cliente.Text != "Rate UP for Taihou μ and more! / Rate UP for Kazagumo and more!" {
		t.Errorf("texto: %q", cliente.Text)
	}
	quiero := []string{
		"<color=#ffde38>Super Rare</color>: 7%", "<color=#d797ff>Elite</color>: 12%", "Common: 30%",
		"<color=#ffde38>Taihou μ </color>: 2.0%(<color=#92FC63>up</color>)",
		"<color=#ffde38>Kazagumo</color>: 1.0%",
		"<color=#ffde38>Ryuuhou</color>：2.0%(<color=#92fc63>up!</color>)",
		"<color=#d797ff>Shirayuki</color>：2.5%(<color=#92fc63>up!</color>)",
	}
	if !slices.Equal(cliente.Tip, quiero) {
		t.Errorf("rate_tip:\n  %q\nquería\n  %q", cliente.Tip, quiero)
	}
}

// TestLocal_Rotacion_SubidasDelMismoDia: de dos que empiezan juntas queda la
// de id mayor, y si no trae las tasas por rareza salen de la otra.
func TestLocal_Rotacion_SubidasDelMismoDia(t *testing.T) {
	t.Setenv("BELFAST_DATA", t.TempDir())
	oficial := map[uint32]activityRow{}
	campos := map[uint32]map[string]json.RawMessage{}
	oficial[30870], campos[30870] = subida(t, "2023-04-20", `{"id": 3, "buildship_tip": "Rate UP for Le Terrible!",
		"rate_tip": ["<color=#ffde38>Super Rare</color>: 7%", "Common: 30%", "<color=#ffde38>Le Terrible</color>: 2.0%"]}`)
	oficial[30871], campos[30871] = subida(t, "2023-04-20", `{"id": 3, "buildship_tip": "Reno added"}`)
	rotacion := RotationEntry{ID: "r02", Events: []RotationEvent{{Activities: []uint32{30870, 30871}}}}

	cerradas, reglas := mergedRateUps(rotacion, oficial, campos, func(uint32) bool { return true })
	if len(cerradas) != 1 || cerradas[30870] != 30871 || len(reglas) != 1 {
		t.Fatalf("cerradas %v y %d reglas: quería 30870 -> 30871 y una regla", cerradas, len(reglas))
	}
	var cliente struct {
		Text string   `json:"buildship_tip"`
		Tip  []string `json:"rate_tip"`
	}
	json.Unmarshal(reglas[0].Set["config_client"], &cliente)
	quiero := []string{"<color=#ffde38>Super Rare</color>: 7%", "Common: 30%", "<color=#ffde38>Le Terrible</color>: 2.0%"}
	if !slices.Equal(cliente.Tip, quiero) || cliente.Text != "Reno added / Rate UP for Le Terrible!" {
		t.Errorf("rate_tip %q y texto %q", cliente.Tip, cliente.Text)
	}
}
