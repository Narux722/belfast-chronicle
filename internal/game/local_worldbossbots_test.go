//go:build !core

package game

import (
	"context"
	"testing"
	"time"
)

// TestLocal_JefesDeBots_AparecenSolos: con la capa
// prendida, el comandante ve count jefes de la temporada de otros
// comandantes (bots), cada uno con su dueño en el ranking y vida a medio
// gastar; uno que muere deja lugar a otro después de refresh_minutes, y las
// asistencias del día vuelven a 0 al cambiar el día.
func TestLocal_JefesDeBots_AparecenSolos(t *testing.T) {
	if !botBossesOn() {
		t.Skip("capa de jefes de bots apagada")
	}
	ahora := serverNow()
	temporada := currentWorldBoss(ahora)
	if temporada == 0 {
		t.Skip("sin temporada de META Showdown")
	}
	store := nuevaBase(t)
	commander := nuevoComandante(t, store, time.Now())
	ctx := context.Background()
	q := store.Queries
	var vistos []botBoss
	if err := updateBotBosses(ctx, q, commander.ID, ahora, func(state *botBossState) error {
		vistos = append(vistos, state.Bosses...)
		state.Assists = 2
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(vistos) != worldBossPlus.BotBosses.Count {
		t.Fatalf("jefes al entrar: %d, se esperaban %d", len(vistos), worldBossPlus.BotBosses.Count)
	}
	for _, jefe := range vistos {
		if !isBotBoss(jefe.ID) || jefe.Template != temporada || jefe.HP == 0 || jefe.HP > jefe.MaxHP || len(jefe.Ranks) == 0 {
			t.Errorf("jefe de bot: %+v", jefe)
		}
		suma := jefe.HP
		for _, rank := range jefe.Ranks {
			suma += rank.Damage
		}
		if suma != jefe.MaxHP {
			t.Errorf("jefe %d: hp %d + daño de los bots != %d", jefe.ID, jefe.HP, jefe.MaxHP)
		}
	}
	// el primero muere: vuelve otro recién después de refresh_minutes
	if err := updateBotBosses(ctx, q, commander.ID, ahora, func(state *botBossState) error {
		state.Bosses[0].HP = 0
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cuantos := func(cuando time.Time) (int, uint32) {
		var n int
		var asistencias uint32
		if err := updateBotBosses(ctx, q, commander.ID, cuando, func(state *botBossState) error {
			n, asistencias = len(state.Bosses), state.Assists
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return n, asistencias
	}
	if n, asistencias := cuantos(ahora); n != len(vistos)-1 || asistencias != 2 {
		t.Errorf("enseguida: %d jefes y %d asistencias", n, asistencias)
	}
	despues := ahora.Add(time.Duration(worldBossPlus.BotBosses.RefreshMinutes+1) * time.Minute)
	if n, _ := cuantos(despues); n != len(vistos) {
		t.Errorf("después de refresh_minutes: %d jefes", n)
	}
	if _, asistencias := cuantos(ahora.Add(25 * time.Hour)); asistencias != 0 {
		t.Errorf("al día siguiente quedan %d asistencias gastadas", asistencias)
	}
}

// TestLocal_JefesDeBots_SyncPoints: la asistencia paga 30 + 3 x (nivel - 1),
// 75 en el 15 (wiki EN), desde el 84 % con poco daño hasta el total con el
// 75 % de la vida (wiki JP: 63 / 75 en el nivel 15), por el multiplicador
// de la capa.
func TestLocal_JefesDeBots_SyncPoints(t *testing.T) {
	multiplicador := worldBossPlus.SyncPtMultiplier
	if multiplicador < 1 {
		multiplicador = 1
	}
	casos := []struct {
		nivel, daño, vida uint32
		base              float64
	}{
		{15, 0, 1000, 63},
		{15, 750, 1000, 75},
		{15, 1000, 1000, 75},
		{1, 1000, 1000, 30},
		{10, 1000, 1000, 57},
	}
	for _, caso := range casos {
		esperado := uint32(caso.base)
		if multiplicador > 1 {
			esperado = uint32(float64(esperado)*multiplicador + 0.5)
		}
		if got := assistSyncPt(caso.nivel, caso.daño, caso.vida); got != esperado {
			t.Errorf("nivel %d, daño %d/%d: %d, se esperaba %d", caso.nivel, caso.daño, caso.vida, got, esperado)
		}
	}
}
