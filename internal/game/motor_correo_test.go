package game

// El correo: DealMailOperationCommand (CS_30006) sobre el buzón,
// como lo espera MailProxy:DealMailOperation (model/proxy/mailproxy.lua):
// cobrar da los adjuntos una sola vez, simular el cobro no cambia nada,
// "Delete Read" deja lo importante, lo no leído y lo que tiene algo por
// cobrar, y archivar cobra y respeta el tope del Archivo.

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

const (
	gemasLibres = ResourceFreeGem
	itemCorreo  = 20001 // un ítem común del inventario (Wisdom Cube)
)

// correoCon manda un correo con adjuntos al comandante y devuelve su id.
func correoCon(t *testing.T, game *Game, commanderID uint32, titulo string, adjuntos ...[3]uint32) uint32 {
	t.Helper()
	mail := Mail{Title: titulo, Sender: "Prueba", Content: "-"}
	for _, a := range adjuntos {
		mail.Attachments = append(mail.Attachments, &protobuf.DROPINFO{Type: proto.Uint32(a[0]), Id: proto.Uint32(a[1]), Number: proto.Uint32(a[2])})
	}
	id, err := SendMail(context.Background(), game.DB.Queries, commanderID, mail, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// operarCorreo manda un CS_30006 y devuelve su SC_30007.
func operarCorreo(t *testing.T, game *Game, commanderID, cmd uint32, ids ...uint32) *protobuf.SC_30007 {
	t.Helper()
	req := &protobuf.CS_30006{Cmd: proto.Uint32(cmd)}
	if len(ids) > 0 {
		req.MatchList = []*protobuf.MATCH_EXPRESSION{{Type: proto.Uint32(mailMatchIDs), ArgList: ids}}
	}
	client := clienteFalso(commanderID)
	if err := game.handleMailOperation(client, req); err != nil {
		t.Fatal(err)
	}
	for _, e := range enviados(t, client) {
		if reply, ok := e.Msg.(*protobuf.SC_30007); ok {
			return reply
		}
	}
	t.Fatal("sin SC_30007")
	return nil
}

func correosDelBuzon(t *testing.T, game *Game, commanderID uint32) map[uint32]db.Mail {
	t.Helper()
	mails, err := game.DB.ListInboxMails(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[uint32]db.Mail{}
	for _, m := range mails {
		out[m.ID] = m
	}
	return out
}

func cantidadItem(t *testing.T, game *Game, commanderID, item uint32) uint32 {
	t.Helper()
	rows, err := game.DB.ListItems(context.Background(), commanderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ItemID == item {
			return r.Count
		}
	}
	return 0
}

// TestMotor_Correo_CobrarUnaVez: cobrar un correo da sus adjuntos en
// drop_list, los suma y lo marca cobrado y leído; cobrarlo otra vez no da
// nada.
func TestMotor_Correo_CobrarUnaVez(t *testing.T) {
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, time.Now()).ID
	id := correoCon(t, game, cmd, "premio", [3]uint32{dropTypeResource, gemasLibres, 60}, [3]uint32{dropTypeItem, itemCorreo, 3})
	gemas, items := recursos(t, game, cmd)[gemasLibres], cantidadItem(t, game, cmd, itemCorreo)

	reply := operarCorreo(t, game, cmd, mailCmdAttachment, id)
	if reply.GetResult() != 0 || len(reply.GetDropList()) != 2 || !slices.Contains(reply.GetMailIdList(), id) {
		t.Fatalf("primer cobro: result %d, drops %v, ids %v", reply.GetResult(), reply.GetDropList(), reply.GetMailIdList())
	}
	if got := recursos(t, game, cmd)[gemasLibres]; got != gemas+60 {
		t.Errorf("gemas %d → %d (+60)", gemas, got)
	}
	if got := cantidadItem(t, game, cmd, itemCorreo); got != items+3 {
		t.Errorf("ítem %d → %d (+3)", items, got)
	}
	if m := correosDelBuzon(t, game, cmd)[id]; !m.IsClaimed || !m.IsRead {
		t.Errorf("correo cobrado: %+v", m)
	}

	reply = operarCorreo(t, game, cmd, mailCmdAttachment, id)
	if len(reply.GetDropList()) != 0 || recursos(t, game, cmd)[gemasLibres] != gemas+60 {
		t.Errorf("segundo cobro: drops %v, gemas %d", reply.GetDropList(), recursos(t, game, cmd)[gemasLibres])
	}
}

// TestMotor_Correo_Cosmeticos: un correo puede llevar un marco de avatar, uno
// de chat, un fondo, una UI de combate y un sticker de chat que se gana; al
// cobrarlo quedan del comandante. Uno que no existe, el que todos tienen (0)
// o un sticker que es de todos no se puede mandar.
func TestMotor_Correo_Cosmeticos(t *testing.T) {
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, time.Now()).ID
	ctx := context.Background()
	const marco, burbuja, fondo, ui, sticker = 101, 101, 100101, 102, 33
	for _, malo := range [][3]uint32{{dropTypeIconFrame, 999999, 1}, {dropTypeChatFrame, 0, 1}, {dropTypeCover, 5, 1}, {dropTypeCombatUI, 999999, 1}, {dropTypeEmoji, 1, 1}} {
		mail := Mail{Title: "malo", Attachments: []*protobuf.DROPINFO{{Type: proto.Uint32(malo[0]), Id: proto.Uint32(malo[1]), Number: proto.Uint32(malo[2])}}}
		if _, err := mail.check(); err == nil {
			t.Errorf("un correo con el adjunto %v se aceptó", malo)
		}
	}
	id := correoCon(t, game, cmd, "cosméticos", [3]uint32{dropTypeIconFrame, marco, 1}, [3]uint32{dropTypeChatFrame, burbuja, 1},
		[3]uint32{dropTypeCover, fondo, 1}, [3]uint32{dropTypeCombatUI, ui, 1}, [3]uint32{dropTypeEmoji, sticker, 1})
	reply := operarCorreo(t, game, cmd, mailCmdAttachment, id)
	if reply.GetResult() != 0 || len(reply.GetDropList()) != 5 {
		t.Fatalf("cobro: result %d, drops %v", reply.GetResult(), reply.GetDropList())
	}
	owned, err := attireFrames(ctx, game.DB.Queries, cmd)
	if err != nil {
		t.Fatal(err)
	}
	tiene := func(lista []*protobuf.IDTIMEINFO, id uint32) bool {
		return slices.ContainsFunc(lista, func(f *protobuf.IDTIMEINFO) bool { return f.GetId() == id })
	}
	if !tiene(owned.icons, marco) || !tiene(owned.chats, burbuja) || !slices.Contains(owned.covers, fondo) || !slices.Contains(owned.combatUIs, ui) {
		t.Errorf("cosméticos del comandante: %+v", owned)
	}
	stickers, err := earnedEmojis(ctx, game.DB.Queries, cmd)
	if err != nil || !slices.Contains(stickers, sticker) {
		t.Errorf("stickers: %v (%v)", stickers, err)
	}
}

// TestMotor_Correo_SimularCobro: el cobro simulado (cmd 6, el que el cliente
// pide antes de cobrar en tanda) devuelve lo que se cobraría, sumado por
// adjunto, y no cambia ni el correo ni el inventario.
func TestMotor_Correo_SimularCobro(t *testing.T) {
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, time.Now()).ID
	a := correoCon(t, game, cmd, "a", [3]uint32{dropTypeResource, gemasLibres, 10})
	b := correoCon(t, game, cmd, "b", [3]uint32{dropTypeResource, gemasLibres, 5}, [3]uint32{dropTypeItem, itemCorreo, 1})
	gemas := recursos(t, game, cmd)[gemasLibres]

	reply := operarCorreo(t, game, cmd, mailCmdOverflow)
	total := map[[2]uint32]uint32{}
	for _, d := range reply.GetDropList() {
		total[[2]uint32{d.GetType(), d.GetId()}] += d.GetNumber()
	}
	if reply.GetResult() != 0 || total[[2]uint32{dropTypeResource, gemasLibres}] != 15 || total[[2]uint32{dropTypeItem, itemCorreo}] != 1 || len(reply.GetDropList()) != 2 {
		t.Errorf("simulado: result %d, drops %v", reply.GetResult(), reply.GetDropList())
	}
	if !slices.Contains(reply.GetMailIdList(), a) || !slices.Contains(reply.GetMailIdList(), b) {
		t.Errorf("ids %v (%d y %d)", reply.GetMailIdList(), a, b)
	}
	if recursos(t, game, cmd)[gemasLibres] != gemas {
		t.Error("el cobro simulado sumó gemas")
	}
	for id, m := range correosDelBuzon(t, game, cmd) {
		if m.IsClaimed || m.IsRead {
			t.Errorf("correo %d cambió: %+v", id, m)
		}
	}
}

// TestMotor_Correo_BorrarLeidos: "Delete Read" (cmd 4 sin ids) borra solo los
// leídos que no son importantes y no tienen nada por cobrar; por id borra
// también uno sin leer, pero nunca uno importante.
func TestMotor_Correo_BorrarLeidos(t *testing.T) {
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, time.Now()).ID
	leido := correoCon(t, game, cmd, "leído")
	sinLeer := correoCon(t, game, cmd, "sin leer")
	porCobrar := correoCon(t, game, cmd, "por cobrar", [3]uint32{dropTypeResource, gemasLibres, 1})
	importante := correoCon(t, game, cmd, "importante")
	operarCorreo(t, game, cmd, mailCmdRead, leido, porCobrar, importante)
	operarCorreo(t, game, cmd, mailCmdImportant, importante)

	reply := operarCorreo(t, game, cmd, mailCmdDelete)
	if !slices.Equal(reply.GetMailIdList(), []uint32{leido}) {
		t.Errorf("Delete Read borró %v (solo %d)", reply.GetMailIdList(), leido)
	}
	reply = operarCorreo(t, game, cmd, mailCmdDelete, sinLeer, importante)
	if !slices.Equal(reply.GetMailIdList(), []uint32{sinLeer}) {
		t.Errorf("por id borró %v (solo %d)", reply.GetMailIdList(), sinLeer)
	}
	quedan := correosDelBuzon(t, game, cmd)
	if _, ok := quedan[porCobrar]; !ok || len(quedan) != 2 {
		t.Errorf("quedan %v (por cobrar e importante)", quedan)
	}
	if reply.GetUnreadNumber() != 0 {
		t.Errorf("sin leer: %d (0)", reply.GetUnreadNumber())
	}
}

// TestMotor_Correo_Archivar: mover al Archivo cobra lo pendiente y saca los
// correos del buzón; si no entran (max_markmail del nivel), result 6 y nada
// cambia.
func TestMotor_Correo_Archivar(t *testing.T) {
	game := nuevoJuego(t)
	commander := nuevoComandante(t, game.DB, time.Now())
	cmd := commander.ID
	tope := mailLevels[commander.Level].MaxMarkmail
	if tope == 0 {
		t.Fatalf("sin tope del Archivo para el nivel %d", commander.Level)
	}
	id := correoCon(t, game, cmd, "archivar", [3]uint32{dropTypeResource, gemasLibres, 7})
	gemas := recursos(t, game, cmd)[gemasLibres]
	reply := operarCorreo(t, game, cmd, mailCmdMove, id)
	if reply.GetResult() != 0 || len(reply.GetDropList()) != 1 || recursos(t, game, cmd)[gemasLibres] != gemas+7 {
		t.Fatalf("archivar: result %d, drops %v", reply.GetResult(), reply.GetDropList())
	}
	if _, ok := correosDelBuzon(t, game, cmd)[id]; ok {
		t.Error("el correo archivado sigue en el buzón")
	}

	var ids []uint32
	for range tope {
		ids = append(ids, correoCon(t, game, cmd, "lleno"))
	}
	reply = operarCorreo(t, game, cmd, mailCmdMove, ids...)
	if reply.GetResult() != 6 {
		t.Errorf("Archivo lleno: result %d (6)", reply.GetResult())
	}
	if len(correosDelBuzon(t, game, cmd)) != int(tope) {
		t.Errorf("con el Archivo lleno cambió el buzón: %d correos (%d)", len(correosDelBuzon(t, game, cmd)), tope)
	}
}
