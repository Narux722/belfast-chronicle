package game

// El Mall de Luxury Bay (tipo 140).

import (
	"context"
	"testing"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// TestOraculo_Mall_Piso: el rango de un piso es MallUtil.GetFloorRank
// (copiada) sobre los atributos con base y tope de floor_target, y su
// ganancia floor_basic_profit × el factor de activity_mall_profit_factor:
// el piso 1 en el nivel 1 (base 100, objetivo del primer atributo 30).
func TestOraculo_Mall_Piso(t *testing.T) {
	tables, err := mallTables()
	if err != nil {
		t.Fatal(err)
	}
	cliente := func(cur, base float64) uint32 {
		v := cur / base
		if v <= 0 {
			return mallRankClose
		}
		if v >= 1.5 {
			return mallRankS
		}
		if v >= 1 && v < 1.5 {
			return mallRankA
		}
		return mallRankB
	}
	piso := tables.floors[1]
	for _, caso := range []struct {
		attrs    [][]uint32
		rango    uint32
		ganancia uint32
	}{
		{nil, mallRankClose, 0},
		{[][]uint32{{20, 50, 50}}, mallRankB, 80},
		{[][]uint32{{31, 0, 0}}, mallRankA, 100},
		{[][]uint32{{30, 0, 0}, {15, 0, 0}}, mallRankS, 120},
	} {
		cur := 0.0
		for _, a := range caso.attrs {
			cur += float64(a[0])
		}
		if got, want := mallFloorRank(piso, 1, caso.attrs), cliente(cur, 30); got != want || got != caso.rango {
			t.Errorf("%v: rango %d, el cliente dice %d (se esperaba %d)", caso.attrs, got, want, caso.rango)
		}
		if got := tables.floorIncome(piso, 1, caso.attrs); got != caso.ganancia {
			t.Errorf("%v: ganancia %d, se esperaba %d", caso.attrs, got, caso.ganancia)
		}
	}
}

func mallDe(t *testing.T, game *Game, commanderID uint32, config activityConfig) mallState {
	t.Helper()
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := mallTables()
	if err != nil {
		t.Fatal(err)
	}
	return mallStateOf(config, lists[config.ID], tables)
}

// TestMotor_Mall_ManjuuRepetido: un Manjuu que llega con un número ya
// usado (una misión que lo paga con count 1) toma uno nuevo y no pisa al
// Manjuu 1 de config_data[3].
func TestMotor_Mall_ManjuuRepetido(t *testing.T) {
	const act = 50602
	viejo := activityConfigs[act]
	config := viejo
	config.Time = gamedata.Window{Always: true}
	activityConfigs[act] = config
	defer func() { activityConfigs[act] = viejo }()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65891, 1}}))
	})
	if s := mallDe(t, game, c.ID, config); s.staff[1] != 65982 || s.staff[7] != 65891 {
		t.Errorf("Manjuu 1 %d y 7 %d (65982 y 65891)", s.staff[1], s.staff[7])
	}
}
