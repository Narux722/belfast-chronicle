package game

import (
	"context"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestMotor_LimiteDeEquipo: de la J-class Crown (grupo 3660, máximo 2)
// se guardan 2 y cada copia de más da 800 Core Data (59900); cuando no
// entra ninguna, el drop que ve el cliente es el Core Data.
func TestMotor_LimiteDeEquipo(t *testing.T) {
	limits, groups := equipLimits()
	if groups[3660] != 3660 || limits[3660].max != 2 || limits[3660].restoreItem != 59900 || limits[3660].restoreCount != 800 {
		t.Fatalf("equip_data_limit 3660: %+v (grupo %d)", limits[3660], groups[3660])
	}
	store := nuevaBase(t)
	commander := nuevoComandante(t, store, time.Now())
	ctx := context.Background()
	tx := newTx(ctx, store.Queries, commander.ID)
	coronas := &protobuf.DROPINFO{Type: proto.Uint32(dropTypeEquip), Id: proto.Uint32(3660), Number: proto.Uint32(3)}
	if err := tx.grantDrops([]*protobuf.DROPINFO{coronas}); err != nil {
		t.Fatal(err)
	}
	if coronas.GetNumber() != 2 {
		t.Errorf("se muestran %d coronas", coronas.GetNumber())
	}
	otra := &protobuf.DROPINFO{Type: proto.Uint32(dropTypeEquip), Id: proto.Uint32(3660), Number: proto.Uint32(1)}
	if err := tx.grantDrops([]*protobuf.DROPINFO{otra}); err != nil {
		t.Fatal(err)
	}
	if otra.GetType() != dropTypeItem || otra.GetId() != 59900 || otra.GetNumber() != 800 {
		t.Errorf("la corona de más se muestra como %d/%d x%d", otra.GetType(), otra.GetId(), otra.GetNumber())
	}
	equipo, err := store.Queries.ListEquipments(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range equipo {
		if row.EquipID == 3660 && row.Count != 2 {
			t.Errorf("coronas guardadas: %d", row.Count)
		}
	}
	items, err := store.Queries.ListItems(ctx, commander.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ItemID == 59900 && item.Count != 1600 {
			t.Errorf("Core Data: %d, se esperaban 1600", item.Count)
		}
	}
}
