package game

import (
	"context"
	"testing"
	"time"
)

// TestMotor_SantuarioDaSuBendicion: el deseo del santuario del
// comandante ({juego, 2, bendición}) da la bendición elegida de su
// config_data[2] por su max_time; una que no es de la lista no da nada.
func TestMotor_SantuarioDaSuBendicion(t *testing.T) {
	var juego miniGameConfig
	for _, config := range miniGames {
		if config.Type == miniGameTypeShrine && len(config.shrineBuffs) > 0 {
			if _, ok := benefitBuffs()[config.shrineBuffs[0]]; ok {
				juego = config
				break
			}
		}
	}
	if juego.ID == 0 {
		t.Skip("sin santuario con bendiciones conocidas")
	}
	store := nuevaBase(t)
	commander := nuevoComandante(t, store, time.Now())
	ctx := context.Background()
	ahora := time.Now()
	tx := newTx(ctx, store.Queries, commander.ID)
	if err := tx.AddResource(ResourceGold, 1000); err != nil {
		t.Fatal(err)
	}
	bendicion := juego.shrineBuffs[0]
	if _, err := miniGameSpecialOp(tx, juego, true, []uint32{juego.ID, miniGameRequestSave, bendicion}, ahora); err != nil {
		t.Fatal(err)
	}
	if _, err := miniGameSpecialOp(tx, juego, true, []uint32{juego.ID, miniGameRequestSave, 999999}, ahora); err != nil {
		t.Fatal(err)
	}
	info, err := playerBuffInfo(ctx, store.Queries, commander.ID, ahora)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.GetBuffList()) != 1 || info.GetBuffList()[0].GetId() != bendicion || int64(info.GetBuffList()[0].GetTimestamp()) <= ahora.Unix() {
		t.Errorf("buffs del jugador: %v (se esperaba %d)", info.GetBuffList(), bendicion)
	}
}
