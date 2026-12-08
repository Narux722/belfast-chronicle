package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// La tienda del crucero (cruiseshop.go): las skins de naves y de equipo de
// pases anteriores, por gemas, compradas con CS_16001.

// filaDelCrucero es una fila de ese género abierta en la fecha dada.
func filaDelCrucero(t *testing.T, genero string, ahora time.Time) uint32 {
	t.Helper()
	var ids []uint32
	for id, goods := range shopTemplate {
		if goods.Genre == genero && goods.Time.Open(ahora) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		t.Skipf("las tablas no traen filas %s abiertas en %s", genero, ahora.Format(time.DateOnly))
	}
	slices.Sort(ids)
	return ids[0]
}

func comprarEnElCrucero(t *testing.T, game *Game, comandante, id uint32) *protobuf.SC_16002 {
	t.Helper()
	client := clienteFalso(comandante)
	if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(id), Number: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_16002](t, client, 16002)
}

// TestMotor_TiendaDelCrucero_SkinDeNave: la fila se compra con sus gemas, la
// skin llega en drop_list (ShoppingCommand la suma de ahí) y queda para
// siempre; con la skin ya en el guardarropa no se vuelve a vender.
func TestMotor_TiendaDelCrucero_SkinDeNave(t *testing.T) {
	ahora := time.Now()
	id := filaDelCrucero(t, genreCruiseSkin, ahora)
	goods := shopTemplate[id]
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, ahora)
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, 5000) })

	respuesta := comprarEnElCrucero(t, game, c.ID, id)
	if respuesta.GetResult() != 0 {
		t.Fatalf("result %d", respuesta.GetResult())
	}
	if d := respuesta.GetDropList(); len(d) != 1 || d[0].GetType() != dropTypeSkin || d[0].GetId() != goods.target {
		t.Fatalf("drop_list %v, quería la skin %d (tipo %d)", d, goods.target, dropTypeSkin)
	}
	skins, err := ownedSkins(context.Background(), game.DB.Queries, c.ID, ahora)
	if err != nil {
		t.Fatal(err)
	}
	if fin, ok := skins[goods.target]; !ok || fin != 0 {
		t.Fatalf("la skin %d no quedó para siempre (%v, fin %d)", goods.target, ok, fin)
	}
	// con la skin, la fila ya no se vende y no cobra de nuevo
	if r := comprarEnElCrucero(t, game, c.ID, id).GetResult(); r == 0 {
		t.Fatal("la segunda compra de la misma skin tenía que rechazarse")
	}
}

// TestMotor_TiendaDelCrucero_SkinDeEquipo: se vende de a una, llega en
// drop_list y entra a la caja de skins de equipo; el grupo de las skins de
// equipo corta en su tope (group_limit) aunque sean filas distintas.
func TestMotor_TiendaDelCrucero_SkinDeEquipo(t *testing.T) {
	ahora := time.Now()
	primera := filaDelCrucero(t, genreCruiseGearSkin, ahora)
	goods := shopTemplate[primera]
	if goods.Group == 0 || goods.GroupLimit == 0 {
		t.Skip("la fila no tiene grupo con tope")
	}
	var filas []uint32
	for id, otra := range shopTemplate {
		if otra.Genre == genreCruiseGearSkin && otra.Group == goods.Group && otra.Time.Open(ahora) {
			filas = append(filas, id)
		}
	}
	slices.Sort(filas)
	if uint32(len(filas)) <= goods.GroupLimit {
		t.Skipf("hacen falta más de %d filas del grupo %d", goods.GroupLimit, goods.Group)
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, ahora)
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.AddResource(ResourceGem, 5000) })

	for i := uint32(0); i < goods.GroupLimit; i++ {
		fila := shopTemplate[filas[i]]
		respuesta := comprarEnElCrucero(t, game, c.ID, filas[i])
		if respuesta.GetResult() != 0 {
			t.Fatalf("compra %d (fila %d): result %d", i+1, filas[i], respuesta.GetResult())
		}
		if d := respuesta.GetDropList(); len(d) != 1 || d[0].GetType() != dropTypeEquipSkin || d[0].GetId() != fila.target || d[0].GetNumber() != 1 {
			t.Fatalf("fila %d: drop_list %v, quería una skin de equipo %d", filas[i], d, fila.target)
		}
	}
	caja, err := game.DB.ListEquipSkins(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if uint32(len(caja)) != goods.GroupLimit {
		t.Fatalf("en la caja hay %d skins de equipo, quería %d", len(caja), goods.GroupLimit)
	}
	// el tope del grupo: la siguiente fila, que nunca se compró, se rechaza
	if r := comprarEnElCrucero(t, game, c.ID, filas[goods.GroupLimit]).GetResult(); r == 0 {
		t.Fatalf("la compra %d del grupo tenía que rechazarse (tope %d)", goods.GroupLimit+1, goods.GroupLimit)
	}
	// y de a más de una no se vende
	client := clienteFalso(c.ID)
	if err := game.handleShopping(client, &protobuf.CS_16001{Id: proto.Uint32(primera), Number: proto.Uint32(2)}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_16002](t, client, 16002).GetResult(); r == 0 {
		t.Fatal("dos de una vez tenía que rechazarse")
	}
}
