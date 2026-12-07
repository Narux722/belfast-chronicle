package game

// Votar en la elección de popularidad (tipo 19).

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_Voto: las papeletas (virtual 2) suman a data1 de la página
// abierta y las de la ronda (ticket_id_period 65756) también a data3; votar
// resta de data1 y suma a data2 y al candidato (VoteCommand), solo con la
// ronda votando (time_vote), votos suficientes y un candidato de la ronda;
// llegar a 30 votos emitidos da el primer premio (period_reward 30,
// period_reward_display: 1000 de oro); el ranking pone primero al votado,
// con los votos propios.
func TestOraculo_Voto(t *testing.T) {
	const act = 1094
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeVote || viejo.ConfigID != 41 {
		t.Fatalf("1094: %+v, el cliente dice tipo 19 con config_id 41", viejo)
	}
	abierta := viejo
	abierta.Time = gamedata.Window{Always: true}
	activityConfigs[act] = abierta
	defer func() { activityConfigs[act] = viejo }()
	candidatos := voteRankings[41]
	if len(candidatos) < 5 {
		t.Fatalf("ronda 41: %d candidatos", len(candidatos))
	}
	votada := candidatos[3]
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 65756, 30}, {dropTypeVItem, 59824, 5}}))
	})
	estado := func() (uint32, uint32, uint32) {
		s, err := activityState(context.Background(), game.DB.Queries, c.ID, abierta)
		if err != nil {
			t.Fatal(err)
		}
		return s.Data1, s.Data2, s.Data3
	}
	if d1, _, d3 := estado(); d1 != 35 || d3 != 30 {
		t.Errorf("papeletas: data1 %d data3 %d (35 y 30)", d1, d3)
	}

	// hoy la ronda 41 no vota (time_vote es de diciembre de 2025)
	cliente := clienteFalso(c.ID)
	if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1), Arg1: proto.Uint32(41), Arg2: proto.Uint32(votada), Arg3: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_11203](t, cliente, 11203); r.GetResult() == 0 {
		t.Error("votó con la ronda cerrada")
	}

	// con la ronda abierta, un voto por el despachador
	ronda := voteRounds()[41]
	abiertaRonda := ronda
	abiertaRonda.TimeVote = gamedata.Window{Always: true}
	voteRounds()[41] = abiertaRonda
	defer func() { voteRounds()[41] = ronda }()
	cliente = clienteFalso(c.ID)
	if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(act), Cmd: proto.Uint32(1), Arg1: proto.Uint32(41), Arg2: proto.Uint32(votada), Arg3: proto.Uint32(1)}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_11203](t, cliente, 11203); r.GetResult() != 0 {
		t.Fatalf("votar 1 con la ronda abierta: result %d", r.GetResult())
	}
	votando := time.Date(2025, 12, 20, 12, 0, 0, 0, gamedata.Zone())
	votar := func(candidato, n uint32) ([]*protobuf.DROPINFO, error) {
		var drops []*protobuf.DROPINFO
		_, _, err := game.commit(context.Background(), c.ID, func(tx *Tx) (err error) {
			drops, err = tx.castVotes(abierta, 41, candidato, n, votando)
			return err
		})
		return drops, err
	}
	if _, err := votar(votada, 40); err == nil {
		t.Error("votó 40 con 34")
	}
	if _, err := votar(999999, 1); err == nil {
		t.Error("votó a quien no es candidato")
	}
	drops, err := votar(votada, 30) // 31 emitidos: pasa los 30
	if err != nil {
		t.Fatal(err)
	}
	if len(drops) != 1 || drops[0].GetType() != dropTypeResource || drops[0].GetNumber() != 1000 {
		t.Errorf("30 votos: premios %v (1000 de oro)", drops)
	}
	if drops, _ := votar(votada, 4); len(drops) != 0 {
		t.Errorf("35 votos: premios %v (nada nuevo)", drops)
	}
	if d1, d2, _ := estado(); d1 != 0 || d2 != 35 {
		t.Errorf("tras votar: data1 %d data2 %d (0 y 35)", d1, d2)
	}
	ranking, err := voteRanking(context.Background(), game.DB.Queries, c.ID, 41)
	if err != nil {
		t.Fatal(err)
	}
	if len(ranking) == 0 || ranking[0].GetKey() != votada || ranking[0].GetValue2() != 35 || ranking[1].GetValue2() != 0 {
		t.Errorf("ranking: %v (%d primero con 35)", ranking[:min(3, len(ranking))], votada)
	}
}
