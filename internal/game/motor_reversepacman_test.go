package game

// Reverse Pac-Man (tipo 137).

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// abrirPacman abre 51131 durante la prueba.
func abrirPacman(t *testing.T) activityConfig {
	t.Helper()
	const act = 51131
	viejo, existia := activityConfigs[act]
	if !existia || viejo.Type != activityTypeReversePacman {
		t.Fatalf("51131: %+v, el cliente dice tipo 137", viejo)
	}
	abierta := viejo
	abierta.Time = gamedata.Window{Always: true}
	activityConfigs[act] = abierta
	t.Cleanup(func() { activityConfigs[act] = viejo })
	return abierta
}

// operarPacman manda un CS_11202 a 51131 y devuelve la respuesta.
func operarPacman(t *testing.T, game *Game, commanderID, cmd, arg1, arg2 uint32) *protobuf.SC_11203 {
	t.Helper()
	cliente := clienteFalso(commanderID)
	if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(51131), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2)}); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_11203](t, cliente, 11203)
}

// listaPacman es una lista clave-valor de 51131 del comandante.
func listaPacman(t *testing.T, game *Game, commanderID, list uint32) map[uint32]uint32 {
	t.Helper()
	lists, err := activityKeyValues(context.Background(), game.DB.Queries, commanderID)
	if err != nil {
		t.Fatal(err)
	}
	m := map[uint32]uint32{}
	for _, e := range lists[51131][list] {
		m[e.GetKey()] = e.GetValue()
	}
	return m
}

// TestOraculo_Pacman_Contratar: los ítems del evento (virtual 103 de 51131)
// van a su bolsa (data1KeyValueList[1]) y el juego recibe la página otra vez
// (SC_11201); contratar cobra need de la bolsa y da love_point de cariño
// (ReversePacmanHireRoleCommand), una vez, solo personajes de chasing_char
// con su historia vista.
func TestOraculo_Pacman_Contratar(t *testing.T) {
	abrirPacman(t)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	tx, _ := enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeVItem, 68694, 2}}))
	})
	if bolsa := listaPacman(t, game, c.ID, virtualBagList); bolsa[68694] != 2 {
		t.Errorf("bolsa %v (2 invitaciones 68694)", bolsa)
	}
	if len(tx.pushesAfterReply) != 1 {
		t.Errorf("avisos después de la respuesta: %d (SC_11201 con la bolsa)", len(tx.pushesAfterReply))
	} else if push, ok := tx.pushesAfterReply[0].(*protobuf.SC_11201); !ok || len(push.GetActivityInfo().GetDate1KeyValueList()) != 3 {
		t.Errorf("aviso: %v", tx.pushesAfterReply[0])
	}
	// 101 existe y no pide historia, pero no está en chasing_char
	if r := operarPacman(t, game, c.ID, 1, 101, 0); r.GetResult() == 0 {
		t.Error("contrató un personaje que no es de la página")
	}
	if r := operarPacman(t, game, c.ID, 1, 2, 0); r.GetResult() == 0 {
		t.Error("contrató el personaje 2 sin ver su historia (2066001)")
	}
	if r := operarPacman(t, game, c.ID, 1, 1, 0); r.GetResult() != 0 {
		t.Fatalf("contratar el 1: result %d", r.GetResult())
	}
	if r := operarPacman(t, game, c.ID, 1, 1, 0); r.GetResult() == 0 {
		t.Error("contrató el 1 dos veces")
	}
	if bolsa, cariño := listaPacman(t, game, c.ID, virtualBagList), listaPacman(t, game, c.ID, pacmanFavorabilityList); bolsa[68694] != 1 || cariño[1] != 1 {
		t.Errorf("bolsa %v cariño %v (1 invitación, cariño 1)", bolsa, cariño)
	}
}

// TestOraculo_Pacman_Regalo: regalar (arg2 giftItemID 68695) saca un regalo
// y suma 1 de cariño; la opción de una historia (cmd 4) suma 1; el cariño
// para en el último love_level (9); sin regalos o con otro ítem, no.
func TestOraculo_Pacman_Regalo(t *testing.T) {
	abrirPacman(t)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	enTx(t, game, c.ID, func(tx *Tx) error {
		if err := tx.addActivityItem(51131, 68694, 1); err != nil {
			return err
		}
		return tx.addActivityItem(51131, 68695, 1)
	})
	if r := operarPacman(t, game, c.ID, 2, 1, 68695); r.GetResult() == 0 {
		t.Error("regaló a un personaje sin contratar")
	}
	operarPacman(t, game, c.ID, 1, 1, 0)
	if r := operarPacman(t, game, c.ID, 2, 1, 68694); r.GetResult() == 0 {
		t.Error("regaló otro ítem")
	}
	if r := operarPacman(t, game, c.ID, 2, 1, 68695); r.GetResult() != 0 {
		t.Fatalf("regalar: result %d", r.GetResult())
	}
	if r := operarPacman(t, game, c.ID, 2, 1, 68695); r.GetResult() == 0 {
		t.Error("regaló sin regalos")
	}
	if r := operarPacman(t, game, c.ID, 4, 1, 0); r.GetResult() != 0 {
		t.Fatalf("opción de historia: result %d", r.GetResult())
	}
	if cariño := listaPacman(t, game, c.ID, pacmanFavorabilityList); cariño[1] != 3 {
		t.Errorf("cariño %v (1 + regalo + opción)", cariño)
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.SetActivityKeyValue(tx.ctx, tx.commanderID, 51131, pacmanFavorabilityList, 1, 9)
	})
	if r := operarPacman(t, game, c.ID, 4, 1, 0); r.GetResult() == 0 {
		t.Error("subió el cariño por encima de 9")
	}
}

// TestOraculo_Pacman_Nivel: pasar un nivel guarda el mejor tiempo
// (UpdatePassStage: solo si mejora) y la primera vez da first_clear_reward
// (250 del recurso 750 y 5 regalos a la bolsa); después, nada.
func TestOraculo_Pacman_Nivel(t *testing.T) {
	abrirPacman(t)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	// IsUnlockStage: abierto desde unlock_date, en hora del servidor
	futuro := pacmanLevel{UnlockDate: []json.RawMessage{json.RawMessage(`[[2099,1,1],[0,0,0]]`)}}
	pasado := pacmanLevel{UnlockDate: []json.RawMessage{json.RawMessage(`[[2026,9,8],[0,0,0]]`)}}
	if futuro.open(time.Now()) || !pasado.open(time.Date(2026, 9, 8, 0, 0, 0, 0, gamedata.Zone())) || pasado.open(time.Date(2026, 9, 7, 23, 59, 59, 0, gamedata.Zone())) {
		t.Error("unlock_date: abre antes de su fecha o no abre en ella")
	}
	if r := operarPacman(t, game, c.ID, 3, 9999, 40); r.GetResult() == 0 {
		t.Error("pasó un nivel que no existe")
	}
	if r := operarPacman(t, game, c.ID, 3, 1, 0); r.GetResult() == 0 {
		t.Error("pasó un nivel en 0 segundos")
	}
	primera := operarPacman(t, game, c.ID, 3, 1, 40)
	if primera.GetResult() != 0 || len(primera.GetAwardList()) != 2 {
		t.Fatalf("primera vez: result %d premios %v", primera.GetResult(), primera.GetAwardList())
	}
	if bolsa := listaPacman(t, game, c.ID, virtualBagList); bolsa[68695] != 5 {
		t.Errorf("bolsa %v (5 regalos)", bolsa)
	}
	if r := operarPacman(t, game, c.ID, 3, 1, 50); r.GetResult() != 0 || len(r.GetAwardList()) != 0 {
		t.Errorf("segunda vez: result %d premios %v (nada)", r.GetResult(), r.GetAwardList())
	}
	if tiempos := listaPacman(t, game, c.ID, pacmanStageList); tiempos[1] != 40 {
		t.Errorf("tiempo %v (40: 50 no mejora)", tiempos)
	}
	operarPacman(t, game, c.ID, 3, 1, 30)
	if tiempos := listaPacman(t, game, c.ID, pacmanStageList); tiempos[1] != 30 {
		t.Errorf("tiempo %v (30 mejora)", tiempos)
	}
	lista, err := game.activityList(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range lista.GetActivityList() {
		if info.GetId() == 51131 {
			if kv := info.GetDate1KeyValueList(); len(kv) != 3 || kv[1].GetKey() != pacmanStageList || len(kv[1].GetValueList()) != 1 {
				t.Errorf("SC_11200: %v (listas 1, 2 y 3)", kv)
			}
		}
	}
}
