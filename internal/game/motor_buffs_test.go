package game

// Los buffs que se ganan como drop (tipo 24) quedan en su
// actividad, como los agrega el cliente [cliente: model/vo/drop.lua
// AddItemCase [DROP_TYPE_BUFF]: ActivityBuff(act_id, id, ahora + max_time)
// si la actividad no terminó; model/vo/activity.lua los lee de
// ACTIVITYINFO.buff_list].

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestMotor_Buffs_Guardar: cobrar el buff 300201 de Atelier Yumia (act_id
// 50065, max_time 0, del cliente) con su actividad abierta lo deja en el
// buff_list de 50065 en SC_11200; con la actividad cerrada no se guarda.
func TestMotor_Buffs_Guardar(t *testing.T) {
	buff, ok := activityBuffTemplates()[300201]
	if !ok || buff.activity != 50065 || buff.maxTime != 0 {
		t.Fatalf("300201: %+v (ok %v), el cliente dice act_id 50065 y max_time 0", buff, ok)
	}
	const act = 50065
	viejo, existia := activityConfigs[act]
	defer func() {
		if existia {
			activityConfigs[act] = viejo
		} else {
			delete(activityConfigs, act)
		}
	}()
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	cobrar := func() {
		enTx(t, game, c.ID, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeBuff), Id: proto.Uint32(300201), Number: proto.Uint32(1)}})
		})
	}
	buffsDe := func() []*protobuf.BENEFITBUFF {
		reply, err := game.activityList(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		for _, info := range reply.GetActivityList() {
			if info.GetId() == act {
				return info.GetBuffList()
			}
		}
		return nil
	}

	// cerrada: el cliente no lo agrega, el servidor tampoco
	activityConfigs[act] = activityConfig{ID: act, Type: viejo.Type, Time: gamedata.Window{Start: time.Unix(1, 0), End: time.Unix(2, 0)}}
	cobrar()
	activityConfigs[act] = activityConfig{ID: act, Type: viejo.Type, ConfigID: viejo.ConfigID, Time: gamedata.Window{Always: true}}
	if got := buffsDe(); len(got) != 0 {
		t.Fatalf("con la actividad cerrada se guardó %v", got)
	}

	// abierta: queda en su buff_list con ahora + max_time
	antes := uint32(time.Now().Unix())
	cobrar()
	got := buffsDe()
	if len(got) != 1 || got[0].GetId() != 300201 || got[0].GetTimestamp() < antes || got[0].GetTimestamp() > uint32(time.Now().Unix()) {
		t.Fatalf("buff_list de 50065 = %v, se esperaba 300201 con el momento del cobro", got)
	}
}
