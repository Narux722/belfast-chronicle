package game

import (
	"context"
	"testing"
	"time"
)

// TestMotor_SanValentin_Correo (2026-12-06): con la actividad de San
// Valentín de 2024 (5201, tipo 29) abierta, al entrar llega una vez el regalo
// de la secretaria principal por correo (sin secretaria con carta, el de
// Akashi, la nave de la actividad): la carta en el texto y el Valentine Gift
// 44002 como adjunto de tipo 19 con el grupo de la nave; al cobrarlo, el
// regalo queda en el bolso y el grupo en item_misc_list.
func TestMotor_SanValentin_Correo(t *testing.T) {
	v, ok := valentineActivities()[5201]
	if !ok || v.year != 2024 || v.gift != 44002 || v.fallback != 31201 {
		t.Fatalf("5201: %+v", v)
	}
	abrirActividad(t, 5201, activityTypeLoveLetter)
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, time.Now())
	ctx := context.Background()
	for range 2 {
		if err := game.valentineMails(ctx, c, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	mails, err := game.DB.ListInboxMails(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	var regalos int
	var grupo uint32
	for _, m := range mails {
		for _, a := range m.Attachments {
			if a[0] == dropTypeLoveLetter && a[1] == 44002 {
				regalos++
				grupo = a[2]
				if m.Content == "" {
					t.Error("el correo no trae la carta")
				}
			}
		}
	}
	if regalos != 1 || grupo == 0 {
		t.Fatalf("correos con el regalo: %d (grupo %d)", regalos, grupo)
	}
	enTx(t, game, c.ID, func(tx *Tx) error { return tx.grantDrops(configDrops([][]uint32{{dropTypeLoveLetter, 44002, grupo}})) })
	lista, err := itemMiscList(ctx, game.DB.Queries, c.ID)
	if err != nil || len(lista) != 1 || lista[0].GetId() != 44002 || lista[0].GetData() != grupo {
		t.Errorf("item_misc_list: %v %v", lista, err)
	}
}

// TestMotor_SanValentin_FormatoViejo: 2020 (30321) trae solo el grupo de
// Akashi; el regalo es el ítem propio de la nave (love_item[0] de su carta).
func TestMotor_SanValentin_FormatoViejo(t *testing.T) {
	v, ok := valentineActivities()[30321]
	if !ok || v.year != 2020 || v.gift != 0 || v.fallback != 31201 {
		t.Fatalf("30321: %+v", v)
	}
	group, letter, ok := valentineLetterGroup(v.fallback, v.year)
	if !ok {
		t.Fatal("Akashi sin carta de 2020")
	}
	regalo := valentineGift(v, group, letter)
	if regalo == nil || regalo.GetType() != dropTypeItem || regalo.GetId() != loverLetters[letter].LoveItem[0] {
		t.Errorf("regalo de 2020: %v", regalo)
	}
}
