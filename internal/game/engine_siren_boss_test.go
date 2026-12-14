package game

import "testing"

// TestEngine_Siren_TheEnemiesWithTheirOwnWindowKeepTheirHP: the client opens
// WorldBossInformationLayer for an enemy with a battle_type, and it only takes
// one that has hp (TypeBoss or TypeEnemyAI).
func TestEngine_Siren_TheEnemiesWithTheirOwnWindowKeepTheirHP(t *testing.T) {
	windows := 0
	for id, expedition := range worldExpeditions {
		enemy := newWorldEnemy(id, 1, 2)
		if expedition.BattleType == 0 {
			if len(expedition.phases()) == 0 && enemy.Type != worldAttachEnemy {
				t.Errorf("enemy %d, with no window, is of type %d", id, enemy.Type)
			}
			continue
		}
		windows++
		if enemy.Type != worldAttachBoss || enemy.BossHP != fullHP {
			t.Errorf("enemy %d, with a window: type %d with %d hp", id, enemy.Type, enemy.BossHP)
		}
	}
	if windows == 0 {
		t.Fatal("no enemy has a battle_type")
	}
}
