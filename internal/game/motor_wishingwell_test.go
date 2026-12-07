package game

// El Wishing Well de construcción (tipo 55).

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_Pray_Eleccion: las validaciones de praypoolselectshipview.lua:
// pickup_num (2) naves distintas de la pickup_list del pool, una UR como
// mucho (pray_build_UR_warning).
func TestOraculo_Pray_Eleccion(t *testing.T) {
	special := prayPools()[3]
	if special.CreateID != 6 || special.PickupNum != 2 {
		t.Fatalf("pool 3: %+v, el cliente dice create_id 6 y pickup_num 2", special)
	}
	for _, caso := range []struct {
		naves []uint32
		vale  bool
	}{
		{[]uint32{105171, 107061}, true},  // UR + SR
		{[]uint32{107061, 107091}, true},  // SR + SR
		{[]uint32{105171, 107101}, false}, // dos UR
		{[]uint32{107061}, false},         // una sola
		{[]uint32{107061, 107061}, false}, // repetida
		{[]uint32{107061, 999999}, false}, // fuera de la lista
	} {
		if got := prayChoiceValid(special, caso.naves); got != caso.vale {
			t.Errorf("%v: %v, se esperaba %v", caso.naves, got, caso.vale)
		}
	}
}

// TestOraculo_Pray_Pool: el pool del Wishing Well es el permanente (Special,
// ship_icon 1) con las dos elegidas a ratio_display de su rareza (UR 1,2 %,
// SR 2 %) y, con una UR elegida, ninguna otra UR (ayuda 4 y 7); en mil
// construcciones no sale otra UR.
func TestOraculo_Pray_Pool(t *testing.T) {
	pool, ok := prayBuildPool(prayPools()[3], []uint32{105171, 107061})
	if !ok {
		t.Fatal("sin pool")
	}
	if len(pool.candidates[shipRarityUR]) != 0 {
		t.Errorf("con una UR elegida quedan otras UR: %v", pool.candidates[shipRarityUR])
	}
	if f := pool.featured[shipRarityUR]; len(f) != 1 || f[0].template != 105171 {
		t.Errorf("UR destacadas: %+v", f)
	}
	if f := pool.featured[5]; len(f) != 1 || f[0].template != 107061 || f[0].rate <= 0 {
		t.Errorf("SR destacadas: %+v, se esperaba 107061", f)
	}
	if len(pool.candidates[5]) == 0 || len(pool.candidates[2]) == 0 {
		t.Error("el resto del pool permanente no quedó")
	}
	for range 1000 {
		template, _, ok := pickBuildShip(pool)
		if !ok {
			t.Fatal("pickBuildShip sin nave")
		}
		if shipTemplates[template].Rarity == shipRarityUR && template != 105171 {
			t.Fatalf("salió otra UR: %d", template)
		}
	}
	// sin UR elegida, las UR del permanente siguen
	if pool, _ := prayBuildPool(prayPools()[3], []uint32{107061, 107091}); len(pool.candidates[shipRarityUR]) == 0 {
		t.Error("sin UR elegida, el pool perdió sus UR")
	}
}

// TestMotor_Pray_Operacion: elegir (cmd 1) deja data1 el pool y data1_list
// las naves, una sola vez; construir (cmd 2) arranca arg1 construcciones en
// el create_id del pool (6), cobra oro y cubos y suma los puntos del canje UR
// (exchange_count 2 cada una); sin elegir, rechaza.
func TestMotor_Pray_Operacion(t *testing.T) {
	const act = 30909
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeBuildPray {
		t.Fatalf("30909: %+v, el cliente dice tipo 55", viejo)
	}
	activityConfigs[act] = activityConfig{ID: act, Type: activityTypeBuildPray, ConfigData: viejo.ConfigData, Time: gamedata.Window{Always: true}}
	defer func() { activityConfigs[act] = viejo }()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.AddItem(ItemWisdomCube, 100); err != nil {
			return err
		}
		return tx.AddResource(ResourceGold, 100000)
	})
	pedir := func(cmd, arg1, arg2, arg3 uint32) *protobuf.SC_11203 {
		cliente := clienteFalso(c.ID)
		if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2), Arg3: proto.Uint32(arg3)}); err != nil {
			t.Fatal(err)
		}
		return primero[*protobuf.SC_11203](t, cliente, 11203)
	}
	if r := pedir(2, 1, 0, 0); r.GetResult() == 0 {
		t.Error("construyó sin elegir")
	}
	if r := pedir(1, 3, 105171, 107061); r.GetResult() != 0 {
		t.Fatalf("elegir: result %d", r.GetResult())
	}
	state, err := activityState(t.Context(), game.DB.Queries, c.ID, activityConfigs[act])
	if err != nil {
		t.Fatal(err)
	}
	if state.Data1 != 3 || len(state.Data1List) != 2 || state.Data1List[0] != 105171 || state.Data1List[1] != 107061 {
		t.Errorf("estado: data1 %d data1_list %v", state.Data1, state.Data1List)
	}
	if r := pedir(1, 2, 103141, 103241); r.GetResult() == 0 {
		t.Error("eligió dos veces")
	}
	antes, err := buildPoints(t.Context(), game.DB.Queries, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	r := pedir(2, 2, 0, 0)
	if r.GetResult() != 0 || len(r.GetBuild()) != 2 || r.GetBuild()[0].GetBuildId() != 6 {
		t.Fatalf("construir: result %d build %v (2, en el pool 6)", r.GetResult(), r.GetBuild())
	}
	if despues, _ := buildPoints(t.Context(), game.DB.Queries, c.ID); despues != antes+4 {
		t.Errorf("puntos del canje UR: %d -> %d, se esperaba +4", antes, despues)
	}
}
