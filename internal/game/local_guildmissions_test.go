//go:build !core

package game

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// misionCasiCompleta crea un gremio con el comandante de líder y la misión
// semanal 12 (Guild Operation III, tarea personal 70033) en max_num - 1, y
// cobra la tarea personal: el cumplimiento que la completa. Devuelve los
// avisos del cobro y la logística como quedó.
func misionCasiCompleta(t *testing.T) (*Game, db.Commander, *guildNotices, db.GuildLogistic) {
	t.Helper()
	game := nuevoJuego(t)
	now := serverNow()
	c := nuevoComandante(t, game.DB, now)
	mission, ok := guildMissions[12]
	if !ok || taskConfigs[mission.TaskID].Type != taskTypeGuildWeekly {
		t.Fatalf("sin la misión 12 o su tarea personal %d", mission.TaskID)
	}
	ctx := context.Background()
	var guildID uint32
	err := game.DB.InTx(ctx, func(q *db.Queries) error {
		var err error
		if guildID, err = q.CreateGuild(ctx, db.CreateGuildParams{Name: "Prueba", Policy: 1, Faction: 1, CreatedAt: uint32(now.Unix())}); err != nil {
			return err
		}
		if err := q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: c.ID, GuildID: guildID, Duty: guildDutyCommander, JoinTime: uint32(now.Unix())}); err != nil {
			return err
		}
		if err := q.CreateGuildLogistics(ctx, guildID); err != nil {
			return err
		}
		return q.SetGuildWeeklyTask(ctx, db.SetGuildWeeklyTaskParams{
			WeeklyTaskID: 12, WeeklyTaskProgress: mission.MaxNum - 1, WeeklyTaskWeek: guildWeek(now), GuildID: guildID,
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	var notices *guildNotices
	enTx(t, game, c.ID, func(tx *Tx) error {
		_, n, err := game.guildTaskClaimed(tx, mission.TaskID, taskConfigs[mission.TaskID])
		notices = n
		return err
	})
	logistics, err := guildLogistics(ctx, game.DB.Queries, guildID)
	if err != nil {
		t.Fatal(err)
	}
	return game, c, notices, logistics
}

func sinMision(notices *guildNotices) bool {
	for _, msg := range notices.everyone {
		if push, ok := msg.(*protobuf.SC_62004); ok && push.GetThisWeeklyTasks().GetId() == 0 {
			return true
		}
	}
	return false
}

// TestMotor_Gremio_MisionSemanalCompleta: como el
// oficial, la misión completa queda (100/100, "Mission Complete") hasta el
// lunes; el líder no puede elegir otra esa semana.
func TestMotor_Gremio_MisionSemanalCompleta(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"guild_missions.json": ausente}) {
		return
	}
	game, c, notices, logistics := misionCasiCompleta(t)
	if logistics.WeeklyTaskID != 12 || logistics.WeeklyTaskProgress != guildMissions[12].MaxNum {
		t.Fatalf("logística %+v: se esperaba la misión 12 completa", logistics)
	}
	if sinMision(notices) {
		t.Fatal("se avisó una misión vacía sin guild_missions.json")
	}
	client := clienteFalso(c.ID)
	if err := game.handleGuildSelectWeeklyTask(client, &protobuf.CS_62013{Id: proto.Uint32(4)}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_62014](t, client, 62014).GetResult(); r == 0 {
		t.Fatal("se eligió otra misión la misma semana")
	}
}

// TestLocal_Gremio_MisionSemanalNueva: con new_mission_when_done, al
// completarse la misión se borra, los miembros reciben SC_62004 sin misión y
// el líder elige otra la misma semana.
func TestLocal_Gremio_MisionSemanalNueva(t *testing.T) {
	if !enProcesoAparte(t, map[string]*string{"guild_missions.json": texto(`{"enabled": true, "new_mission_when_done": true}`)}) {
		return
	}
	game, c, notices, logistics := misionCasiCompleta(t)
	if logistics.WeeklyTaskID != 0 || logistics.WeeklyTaskProgress != 0 {
		t.Fatalf("logística %+v: se esperaba la misión borrada", logistics)
	}
	if !sinMision(notices) {
		t.Fatal("no se avisó la misión vacía (SC_62004)")
	}
	client := clienteFalso(c.ID)
	if err := game.handleGuildSelectWeeklyTask(client, &protobuf.CS_62013{Id: proto.Uint32(4)}); err != nil {
		t.Fatal(err)
	}
	if r := primero[*protobuf.SC_62014](t, client, 62014).GetResult(); r != 0 {
		t.Fatalf("elegir la siguiente misión: result %d", r)
	}
}
