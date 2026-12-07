//go:build !core

package game

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestLocal_GuildBots_Operacion: de noche (03:00 del
// servidor, antes de active_from_hour) ningún bot está conectado y, sin
// operation_anytime, ninguno se une a la operación ni pelea con el jefe; con
// operation_anytime se unen todos en el primer tick y pelean, sin bajar al
// jefe de boss_leave_hp_percent. En los dos casos ningún bot empieza una
// misión (con operation_anytime no la empieza nunca).
func TestLocal_GuildBots_Operacion(t *testing.T) {
	if guildBotsConf == nil {
		t.Skip("guild_bots.json apagado")
	}
	for _, anytime := range []bool{false, true} {
		t.Run(fmt.Sprint("anytime=", anytime), func(t *testing.T) {
			viejo, vista := guildBotsConf, guildBots.view.Load()
			t.Cleanup(func() { guildBotsConf = viejo; guildBots.view.Store(vista) })
			game := nuevoJuego(t)
			ctx := context.Background()
			inicio := startOfDay(fecha(2026, 12, 1, 12, 0)).Add(13 * time.Hour)
			c := nuevoComandante(t, game.DB, inicio)
			config := *viejo
			config.CommanderID, config.OperationAnytime = c.ID, anytime
			guildBotsConf = &config
			var guildID uint32
			err := game.DB.InTx(ctx, func(q *db.Queries) error {
				var err error
				if guildID, err = q.CreateGuild(ctx, db.CreateGuildParams{Name: "Prueba", Policy: 1, Faction: 1, CreatedAt: uint32(inicio.Unix())}); err != nil {
					return err
				}
				return q.AddGuildMember(ctx, db.AddGuildMemberParams{CommanderID: c.ID, GuildID: guildID, Duty: guildDutyCommander, JoinTime: uint32(inicio.Unix())})
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := game.advanceGuildBots(ctx, inicio); err != nil { // los bots entran al gremio
				t.Fatal(err)
			}
			bots := len(guildBotsIn(guildID))
			if bots == 0 {
				t.Fatal("ningún bot entró al gremio")
			}
			noche := startOfDay(inicio).AddDate(0, 0, 2).Add(3 * time.Hour)
			var opID uint32
			err = game.DB.InTx(ctx, func(q *db.Queries) error {
				if err := createGuildOperation(ctx, q, guildID, 1, noche.Add(-5*time.Minute)); err != nil {
					return err
				}
				op, err := q.GetOpenGuildOperation(ctx, db.GetOpenGuildOperationParams{GuildID: guildID, Now: uint32(noche.Unix())})
				if err != nil {
					return err
				}
				opID = op.ID
				return q.ActivateGuildBoss(ctx, op.ID)
			})
			if err != nil {
				t.Fatal(err)
			}
			done, err := game.advanceGuildBots(ctx, noche)
			if err != nil {
				t.Fatal(err)
			}
			if done["fleets dispatched"] != 0 {
				t.Fatalf("los bots empezaron %d misiones", done["fleets dispatched"])
			}
			if !anytime {
				if done["operation joins"] != 0 || done["boss fights"] != 0 {
					t.Fatalf("de noche, sin operation_anytime: %v", done)
				}
				return
			}
			if done["operation joins"] != bots {
				t.Fatalf("se unieron %d de %d bots: %v", done["operation joins"], bots, done)
			}
			if done["boss fights"] == 0 {
				t.Fatalf("ningún bot peleó con el jefe: %v", done)
			}
			members, err := game.DB.ListGuildOperationMembers(ctx, opID)
			if err != nil {
				t.Fatal(err)
			}
			if len(members) != bots {
				t.Fatalf("%d miembros en la operación, %d bots", len(members), bots)
			}
			op, err := game.DB.GetOpenGuildOperation(ctx, db.GetOpenGuildOperationParams{GuildID: guildID, Now: uint32(noche.Unix())})
			if err != nil {
				t.Fatal(err)
			}
			if uint64(op.BossHp-op.BossDamage)*100 < uint64(op.BossHp)*uint64(config.BossLeaveHPPercent) {
				t.Fatalf("los bots bajaron al jefe a %d de %d", op.BossHp-op.BossDamage, op.BossHp)
			}
		})
	}
}
