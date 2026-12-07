//go:build !core

package game

import (
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestLocal_Rotacion_EtapasDeJefe: las etapas de From Zero to Hero (5260, r05)
// tienen su expedición (table_overrides.json, la foto EN de 2024: el cliente
// 9.3.397 las trae con 0) y están abiertas en la ventana de la rotación
// (local_rotation.go bossStages). Sin eso el juego decía "This event has
// ended" en cada fortaleza (auditoría estática B, A1).
func TestLocal_Rotacion_EtapasDeJefe(t *testing.T) {
	rot := rotacionCon(t, 5260)
	if rot == "" {
		t.Skip("ninguna rotación abre 5260")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	config, ok := activityConfigs[5260]
	if !ok {
		t.Fatal("sin la actividad 5260")
	}
	etapas := gamedata.IDs(config.ConfigData)
	if len(etapas) != 5 {
		t.Fatalf("etapas de 5260: %v", etapas)
	}
	now := time.Now()
	for _, id := range etapas {
		etapa, ok := bossSingleEnemies()[id]
		switch {
		case !ok:
			t.Errorf("la etapa %d no está en activity_single_enemy", id)
		case etapa.ExpeditionID == 0:
			t.Errorf("la etapa %d sigue sin expedición", id)
		case !expeditionKnown(etapa.ExpeditionID):
			t.Errorf("la etapa %d apunta a la expedición %d, que no existe", id, etapa.ExpeditionID)
		case !etapa.Time.Open(now):
			t.Errorf("la etapa %d no está abierta en la rotación: %+v", id, etapa.Time)
		}
	}
}

func expeditionKnown(id uint32) bool {
	_, ok := expeditionTemplates[id]
	return ok
}

// TestLocal_Rotacion_VentanaDelJefeDeEvento: el juego deja empezar las
// batallas del jefe de Spring Festive Fiasco (5178, r05) solo dentro de
// activity_event_worldboss time (checkBattleTimeInBossAct); la rotación lo pone
// en su ventana (era 2024-01-30 a 02-21).
func TestLocal_Rotacion_VentanaDelJefeDeEvento(t *testing.T) {
	rot := rotacionCon(t, 5178)
	if rot == "" {
		t.Skip("ninguna rotación abre 5178")
	}
	if !conRotacionActiva(t, rot) {
		return
	}
	filas, err := gamedata.Table[struct {
		Time gamedata.Window `json:"time"`
	}]("activity_event_worldboss")
	if err != nil {
		t.Fatal(err)
	}
	fila, ok := filas[activityConfigs[5178].ConfigID]
	if !ok {
		t.Fatalf("sin la fila %d de activity_event_worldboss", activityConfigs[5178].ConfigID)
	}
	if !fila.Time.Open(time.Now()) {
		t.Errorf("la ventana de batalla del jefe no está abierta: %+v", fila.Time)
	}
}

// TestLocal_TicketsDeCanjeDeLasTiendas: las tiendas de evento de h03 (50807)
// y h04 (4930) venden 70219 y 70145, que el cliente 9.3.397 no trae; las
// filas vuelven por table_overrides.json (auditoría estática B, A2), con su
// selección de naves.
func TestLocal_TicketsDeCanjeDeLasTiendas(t *testing.T) {
	for _, id := range []uint32{70219, 70145} {
		if !itemExists(id) {
			t.Errorf("el ítem %d no está en item_data_statistics", id)
		}
	}
}

// TestLocal_TiendaDeDivergentChessboard: la tienda 30252 (h01) tiene sus 18
// artículos (table_overrides.json, la foto EN de 2021; el cliente 9.3.397 no
// los trae: auditoría estática B, M2).
func TestLocal_TiendaDeDivergentChessboard(t *testing.T) {
	n := 0
	for _, goods := range eventPages().goods {
		if goods.Activity == 30252 {
			n++
		}
	}
	if n != 18 {
		t.Errorf("la tienda 30252 tiene %d artículos, se esperaban 18", n)
	}
}
