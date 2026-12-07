package game

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestMotor_BloquearNavesNuevas: con el ajuste del cliente "Automatically
// Lock New Characters" (flag común LOCK_NEW_SHIP, 1000011), la primera nave
// de un grupo llega bloqueada; las siguientes del mismo grupo y las de un
// grupo que ya tenía, no. Sin el ajuste, ninguna (verificado contra
// settings_other_template del cliente).
func TestMotor_BloquearNavesNuevas(t *testing.T) {
	oficial(t)

	ctx := context.Background()
	store := nuevaBase(t)
	c := nuevoComandante(t, store, time.Now())
	inicial := shipGroup(101171)
	var plantillas []uint32
	for id, template := range ownableShips {
		if id%10 == 1 && archiveGroups[template.GroupType] && template.GroupType != inicial {
			plantillas = append(plantillas, id)
		}
	}
	sort.Slice(plantillas, func(i, j int) bool { return plantillas[i] < plantillas[j] })
	if len(plantillas) < 2 {
		t.Fatal("sin plantillas de prueba")
	}
	dar := func(plantilla uint32) bool {
		t.Helper()
		var locked uint32
		err := store.InTx(ctx, func(q *db.Queries) error {
			tx := newTx(ctx, q, c.ID)
			info, err := tx.AddShip(plantilla)
			if err != nil {
				return err
			}
			locked = info.GetIsLocked()
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return locked == 1
	}
	if dar(plantillas[0]) {
		t.Error("sin el ajuste, una nave nueva llegó bloqueada")
	}
	if err := store.Queries.AddCommonFlag(ctx, db.AddCommonFlagParams{CommanderID: c.ID, FlagID: lockNewShipFlag}); err != nil {
		t.Fatal(err)
	}
	if !dar(plantillas[1]) {
		t.Error("con el ajuste, la primera de su grupo no llegó bloqueada")
	}
	if dar(plantillas[1]) {
		t.Error("la segunda del mismo grupo llegó bloqueada")
	}
	if dar(plantillas[0]) || dar(101171) {
		t.Error("una nave de un grupo que ya tenía llegó bloqueada")
	}
}
