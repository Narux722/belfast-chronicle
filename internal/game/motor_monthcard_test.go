package game

import (
	"context"
	"testing"
	"time"
)

// TestMotor_TradeLicense: la tarjeta mensual (fila 1
// de pay_data_display, extra_service 2) al comprarla queda en card_list con
// el vencimiento del cliente (la próxima medianoche + 28 días), manda el
// paquete del día (1 cubo, 1000 monedas, 200 petróleo), no se puede volver a
// comprar hasta la última semana, y cada día que pasa manda un paquete más,
// una sola vez por día.
func TestMotor_TradeLicense(t *testing.T) {
	config := monthCard()
	if config.id != 1 || config.limitArg != 7 || len(config.daily) != 3 {
		t.Fatalf("tarjeta: %+v", config)
	}
	game := nuevoJuego(t)
	ahora := time.Now()
	c := nuevoComandante(t, game.DB, ahora)
	ctx := context.Background()
	paquetes := func() int {
		mails, err := game.DB.ListInboxMails(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, m := range mails {
			if m.Title == "Trade License" {
				n++
			}
		}
		return n
	}
	var comprada bool
	enTx(t, game, c.ID, func(tx *Tx) (err error) { comprada, err = tx.buyMonthCard(ahora); return err })
	if !comprada {
		t.Fatal("la primera compra no se hizo")
	}
	cards, err := monthCardInfo(ctx, game.DB.Queries, c.ID)
	if err != nil || len(cards) != 1 || cards[0].GetType() != vipCardMonth {
		t.Fatalf("card_list: %v %v", cards, err)
	}
	if want := uint32(nextDay(ahora).Unix() + monthCardFirst); cards[0].GetLeftDate() != want {
		t.Errorf("left_date %d, se esperaba %d", cards[0].GetLeftDate(), want)
	}
	if got := paquetes(); got != 1 {
		t.Errorf("después de comprar: %d paquetes, se esperaba 1", got)
	}
	enTx(t, game, c.ID, func(tx *Tx) (err error) { comprada, err = tx.buyMonthCard(ahora); return err })
	if comprada {
		t.Error("se pudo volver a comprar con 29 días por delante")
	}
	en3 := ahora.Add(3 * 24 * time.Hour)
	enTx(t, game, c.ID, func(tx *Tx) error {
		for range 2 {
			if _, err := tx.monthCardMails(en3); err != nil {
				return err
			}
		}
		return nil
	})
	if got := paquetes(); got != 4 {
		t.Errorf("tres días después: %d paquetes, se esperaban 4", got)
	}
	ultimaSemana := ahora.Add(24 * 24 * time.Hour)
	enTx(t, game, c.ID, func(tx *Tx) (err error) { comprada, err = tx.buyMonthCard(ultimaSemana); return err })
	if !comprada {
		t.Error("en la última semana no se pudo extender")
	}
	if cards, _ := monthCardInfo(ctx, game.DB.Queries, c.ID); len(cards) != 1 || cards[0].GetLeftDate() != uint32(nextDay(ahora).Unix()+monthCardFirst+monthCardLength) {
		t.Errorf("extendida: %v", cards)
	}
}
