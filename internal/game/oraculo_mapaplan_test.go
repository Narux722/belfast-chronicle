package game

// Pruebas de los premios del plan de alta eficiencia.

import (
	"testing"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_Plan_Afecto: chapter_up dobla el afecto ganado, con el
// tope del afecto.
func TestMotor_Plan_Afecto(t *testing.T) {
	ships := battleShips{
		exps:    []*protobuf.SHIP_EXP{{ShipId: proto.Uint32(1), Intimacy: proto.Uint32(maxIntimacy + 6)}, {ShipId: proto.Uint32(2), Intimacy: proto.Uint32(maxIntimacy)}},
		updated: nil,
	}
	ships.updated = append(ships.updated, dbShip(1, 5006), dbShip(2, maxIntimacy))
	raiseAffinity(&ships, 2)
	if ships.exps[0].GetIntimacy() != maxIntimacy+12 || ships.updated[0].Intimacy != 5012 {
		t.Errorf("afecto con el plan: %d / %d (el doble de 6)", ships.exps[0].GetIntimacy(), ships.updated[0].Intimacy)
	}
	if ships.exps[1].GetIntimacy() != maxIntimacy || ships.updated[1].Intimacy != maxIntimacy {
		t.Errorf("una nave sin afecto ganado: %d / %d", ships.exps[1].GetIntimacy(), ships.updated[1].Intimacy)
	}
}

// dbShip es una nave con su afecto.
func dbShip(id, intimacy uint32) db.Ship { return db.Ship{ID: id, Intimacy: intimacy} }
