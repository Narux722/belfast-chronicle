package game

import (
	"slices"
	"testing"
)

// TestMotor_LanternQuiz_PremiosPorDia:
// el Lantern Quiz (juego 64 de Lantern Festival 2024, hub 54, r05) no trae
// sus premios en el cliente y no daba nada. Ahora da los de la wiki EN: el
// día 1 dos planos de reforma T2 al azar y 300 de oro; el día 7, dos
// Special General Blueprint de la serie 5 y 300 de oro. Un hub con premios
// en el cliente no usa el archivo.
func TestMotor_LanternQuiz_PremiosPorDia(t *testing.T) {
	hub, ok := miniGameHub[54]
	if !ok {
		t.Fatal("sin hub 54")
	}
	dia1, ok := miniGameServerStage(hub, 0)
	if !ok {
		t.Fatal("el día 1 no da nada")
	}
	var planos, oro uint32
	for _, d := range dia1 {
		switch {
		case d.GetType() == 2 && slices.Contains([]uint32{18002, 18012, 18022, 18032}, d.GetId()):
			planos += d.GetNumber()
		case d.GetType() == 1 && d.GetId() == 1:
			oro += d.GetNumber()
		default:
			t.Errorf("día 1: premio inesperado %v", d)
		}
	}
	if planos != 2 || oro != 300 {
		t.Errorf("día 1: %d planos T2 y %d de oro", planos, oro)
	}
	dia7, ok := miniGameServerStage(hub, 6)
	if !ok || len(dia7) != 2 || dia7[0].GetId() != 42046 || dia7[0].GetNumber() != 2 {
		t.Errorf("día 7: %v", dia7)
	}
	if _, ok := miniGameServerStage(hub, 7); ok {
		t.Error("hay un día 8")
	}
	for id, otro := range miniGameHub {
		if id == 54 || len(otro.games) == 0 || len(miniGameStages(otro, nil)) == 0 {
			continue
		}
		if _, ok := miniGameServerStage(otro, 0); ok {
			t.Errorf("el hub %d tiene premios en el cliente y también en el archivo", id)
		}
	}
}

// TestMotor_MinijuegoManjuuCampus (auditoría de clases de falla del
// 2026-12-06): el minijuego de Manjuu Campus (juego 31, hub 35, r01) tampoco
// traía premios; ahora da los 7 de la wiki EN, con los Mystery resueltos.
func TestMotor_MinijuegoManjuuCampus(t *testing.T) {
	hub, ok := miniGameHub[35]
	if !ok {
		t.Fatal("sin hub 35")
	}
	for dia := range uint32(7) {
		drops, ok := miniGameServerStage(hub, dia)
		if !ok || len(drops) == 0 {
			t.Fatalf("día %d sin premio", dia+1)
		}
		for _, d := range drops {
			if d.GetType() == 2 && (d.GetId() == 54034 || d.GetId() == 54051 || d.GetId() == 54006) {
				t.Errorf("día %d: el Mystery %d quedó sin resolver", dia+1, d.GetId())
			}
		}
	}
}

