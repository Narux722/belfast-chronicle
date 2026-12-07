package game

// Donaciones al gremio: GuildCommitDonateCommand y, fuera de un
// gremio, PublicGuildCommitDonateCommand (CS_62002). Cada donación del día
// cobra su costo, da sus monedas de gremio y cambia ese pedido por otro (el
// cliente reemplaza su lista con la de la respuesta); pasadas las
// contribution_task_num del día se rechaza.

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func donar(t *testing.T, game *Game, commanderID, id uint32) *protobuf.SC_62003 {
	t.Helper()
	client := clienteFalso(commanderID)
	if err := game.handleGuildDonate(client, &protobuf.CS_62002{Id: proto.Uint32(id)}); err != nil {
		t.Fatal(err)
	}
	for _, e := range enviados(t, client) {
		if reply, ok := e.Msg.(*protobuf.SC_62003); ok {
			return reply
		}
	}
	t.Fatal("sin SC_62003")
	return nil
}

// TestMotor_Gremio_Donar: fuera de un gremio, las donaciones del día cobran,
// pagan sus monedas, rotan el pedido donado y se acaban en
// contribution_task_num.
func TestMotor_Gremio_Donar(t *testing.T) {
	if guildDonateTaskNum == 0 || len(guildContributions) == 0 {
		t.Fatal("sin datos de donaciones")
	}
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, time.Now()).ID
	var pedidos []uint32
	enTx(t, game, cmd, func(tx *Tx) error {
		user, err := tx.guildUser(serverNow())
		pedidos = user.DonateTasks
		// lo que cuestan todas las donaciones del día, de sobra
		for _, config := range guildContributions {
			switch config.Type {
			case dropTypeResource:
				err = tx.AddResource(config.TypeID, config.Consume*guildDonateTaskNum)
			case dropTypeItem:
				err = tx.AddItem(config.TypeID, config.Consume*guildDonateTaskNum)
			}
			if err != nil {
				return err
			}
		}
		return err
	})
	if len(pedidos) == 0 {
		t.Fatal("sin pedidos de donación")
	}

	for i := uint32(0); i < guildDonateTaskNum; i++ {
		id := pedidos[0]
		config := guildContributions[id]
		antes := recursos(t, game, cmd)
		item := cantidadItem(t, game, cmd, config.TypeID)
		reply := donar(t, game, cmd, id)
		if reply.GetResult() != 0 {
			t.Fatalf("donación %d (pedido %d): result %d", i+1, id, reply.GetResult())
		}
		despues := recursos(t, game, cmd)
		if got := despues[ResourceGuildCoin] - antes[ResourceGuildCoin]; got != config.AwardContribution {
			t.Errorf("pedido %d: %d monedas de gremio (%d)", id, got, config.AwardContribution)
		}
		switch config.Type {
		case dropTypeResource:
			if got := antes[config.TypeID] - despues[config.TypeID]; got != config.Consume && config.TypeID != ResourceGuildCoin {
				t.Errorf("pedido %d: costó %d del recurso %d (%d)", id, got, config.TypeID, config.Consume)
			}
		case dropTypeItem:
			if got := item - cantidadItem(t, game, cmd, config.TypeID); got != config.Consume {
				t.Errorf("pedido %d: costó %d del ítem %d (%d)", id, got, config.TypeID, config.Consume)
			}
		}
		if len(reply.GetDonateTasks()) != len(pedidos) || slices.Equal(reply.GetDonateTasks(), pedidos) {
			t.Errorf("pedido %d: la lista no cambió el donado: %v → %v", id, pedidos, reply.GetDonateTasks())
		}
		pedidos = reply.GetDonateTasks()
	}
	if reply := donar(t, game, cmd, pedidos[0]); reply.GetResult() == 0 {
		t.Errorf("una donación más que las %d del día se aceptó", guildDonateTaskNum)
	}
}
