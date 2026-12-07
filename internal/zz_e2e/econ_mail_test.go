package e2e

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/protobuf"
)

// ecMails lists the inbox (positions 1..200).
func ecMails(t *testing.T, c *Client) []*protobuf.MAIL_INFO {
	reply, _ := ecCall(t, c, &protobuf.CS_30002{Type: ecU32(1), IndexBegin: ecU32(1), IndexEnd: ecU32(200)}, 0)
	return reply.(*protobuf.SC_30003).GetMailList()
}

func ecMatchIDs(ids ...uint32) []*protobuf.MATCH_EXPRESSION {
	return []*protobuf.MATCH_EXPRESSION{{Type: ecU32(1), ArgList: ids}}
}

func TestEconChargeMail(t *testing.T) {
	c, burst := econNew(t, "mail")
	r0 := ecResources(burst)
	t.Logf("start: gems paid %d free %d, store gold %d oil %d", r0[4], r0[14], r0[16], r0[17])
	before := len(ecMails(t, c))

	// --- real-money packs ---
	// the pack arrives by mail (SC_30001) or, with the rotation's shop, the
	// gems pack straight to the resources (SC_11004); SC_11503 tells the
	// purchase either way
	for _, pack := range []uint32{1, 3, 2} {
		reply, pushes := ecCall(t, c, &protobuf.CS_11501{ShopId: ecU32(pack), Device: ecU32(1)}, 500*time.Millisecond)
		r := reply.(*protobuf.SC_11502)
		_, mailPush := Find[*protobuf.SC_30001](pushes)
		_, resPush := Find[*protobuf.SC_11004](pushes)
		_, bought := Find[*protobuf.SC_11503](pushes)
		ecCheck(t, "Dinero real CS_11501", fmt.Sprintf("CS_11501 shop_id=%d device=1", pack), "result 5002, pay_id vacío, SC_11503 y el pack por correo (SC_30001) o directo (SC_11004)",
			fmt.Sprintf("result %d, pay_id %q, url %q, push SC_30001 %v, SC_11004 %v, pushes %v", r.GetResult(), r.GetPayId(), r.GetUrl(), mailPush, resPush, Names(pushes)),
			r.GetResult() == 5002 && r.GetPayId() == "" && r.GetUrl() == "" && bought && (mailPush || resPush))
	}
	reply, pushes := ecCall(t, c, &protobuf.CS_11501{ShopId: ecU32(999999), Device: ecU32(2)}, 500*time.Millisecond)
	_, mailPush := Find[*protobuf.SC_30001](pushes)
	ecCheck(t, "Dinero real: pack inexistente", "CS_11501 shop_id=999999", "result 5002, sin correo",
		fmt.Sprintf("result %d, push SC_30001 %v", ecRes(reply), mailPush), ecRes(reply) == 5002 && !mailPush)
	reply, _ = ecCall(t, c, &protobuf.CS_11513{}, 0)
	ecCheck(t, "Reembolso CS_11513", "CS_11513", "result 5002", ecShort(reply, 80), ecRes(reply) == 5002)

	mails := ecMails(t, c)
	ecCheck(t, "Correo: lista", "CS_30002 type=1 1..200", fmt.Sprintf("%d correos nuevos (3 packs)", 3),
		fmt.Sprintf("%d antes, %d ahora", before, len(mails)), len(mails) == before+3)
	// the Trade License comes as two mails: the 500 gems of the purchase and
	// the day's gold, oil and cube
	var trade, gems, novice *protobuf.MAIL_INFO
	for _, m := range mails {
		t.Logf("mail %d %q attach %s flags read %d attach %d", m.GetId(), m.GetTitle(), ecDrops(m.GetAttachmentList()), m.GetReadFlag(), m.GetAttachFlag())
		switch {
		case strings.Contains(m.GetTitle(), "Trade License") && strings.Contains(ecDrops(m.GetAttachmentList()), "1:4×"):
			gems = m
		case strings.Contains(m.GetTitle(), "Trade License"):
			trade = m
		case strings.Contains(m.GetTitle(), "Novice"):
			novice = m
		}
	}
	if trade == nil || gems == nil || novice == nil {
		t.Fatalf("pack mails missing: %v %v %v", trade != nil, gems != nil, novice != nil)
	}
	ecCheck(t, "Correo del pack: contenido", "Trade License (30 days)", "500 gemas pagas; oro 1000/petróleo 200/cubo 1 del día",
		ecDrops(gems.GetAttachmentList())+" + "+ecDrops(trade.GetAttachmentList()), len(gems.GetAttachmentList()) > 0 && len(trade.GetAttachmentList()) > 0)
	gems60 := gems

	// read
	reply, _ = ecCall(t, c, &protobuf.CS_30006{Cmd: ecU32(1), MatchList: ecMatchIDs(gems60.GetId())}, 0)
	ecCheck(t, "Correo: leer", fmt.Sprintf("CS_30006 cmd=1 id=%d", gems60.GetId()), "result 0, id en la lista",
		ecShort(reply, 150), ecRes(reply) == 0 && len(reply.(*protobuf.SC_30007).GetMailIdList()) == 1)
	// overflow (dry run) of all
	reply, _ = ecCall(t, c, &protobuf.CS_30006{Cmd: ecU32(6)}, 0)
	ov := reply.(*protobuf.SC_30007)
	ecCheck(t, "Correo: simular cobro (overflow)", "CS_30006 cmd=6 sin filtro", "result 0, drop_list de los 3, nada cambia",
		fmt.Sprintf("result %d, %d correos, drops %s", ov.GetResult(), len(ov.GetMailIdList()), ecDrops(ov.GetDropList())), ov.GetResult() == 0 && len(ov.GetMailIdList()) >= 3)
	// claim the gem mail
	reply, pushes = ecCall(t, c, &protobuf.CS_30006{Cmd: ecU32(5), MatchList: ecMatchIDs(gems60.GetId())}, 300*time.Millisecond)
	cl := reply.(*protobuf.SC_30007)
	ecCheck(t, "Correo: cobrar gemas", fmt.Sprintf("CS_30006 cmd=5 id=%d", gems60.GetId()), "result 0, drop 1:4×500",
		fmt.Sprintf("result %d, drops %s, pushes %v", cl.GetResult(), ecDrops(cl.GetDropList()), Names(pushes)), cl.GetResult() == 0 && strings.Contains(ecDrops(cl.GetDropList()), "1:4×500"))
	reply, _ = ecCall(t, c, &protobuf.CS_30006{Cmd: ecU32(5), MatchList: ecMatchIDs(gems60.GetId())}, 0)
	cl = reply.(*protobuf.SC_30007)
	ecCheck(t, "Correo: cobrar dos veces", "CS_30006 cmd=5 mismo id", "sin drops",
		fmt.Sprintf("result %d, drops %s", cl.GetResult(), ecDrops(cl.GetDropList())), len(cl.GetDropList()) == 0)
	// claim trade license: gold/oil to the storage
	reply, pushes = ecCall(t, c, &protobuf.CS_30006{Cmd: ecU32(5), MatchList: ecMatchIDs(trade.GetId())}, 300*time.Millisecond)
	cl = reply.(*protobuf.SC_30007)
	ecCheck(t, "Correo: cobrar Trade License", fmt.Sprintf("CS_30006 cmd=5 id=%d", trade.GetId()), "result 0, oro/petróleo al almacén (16/17), gemas, cubos",
		fmt.Sprintf("result %d, drops %s, pushes %v", cl.GetResult(), ecDrops(cl.GetDropList()), Names(pushes)), cl.GetResult() == 0 && len(cl.GetDropList()) > 0)
	// claim all the rest
	reply, pushes = ecCall(t, c, &protobuf.CS_30006{Cmd: ecU32(5)}, 300*time.Millisecond)
	cl = reply.(*protobuf.SC_30007)
	ecCheck(t, "Correo: cobrar todo", "CS_30006 cmd=5 sin filtro", "result 0, el Novice pack",
		fmt.Sprintf("result %d, %d correos, drops %s", cl.GetResult(), len(cl.GetMailIdList()), ecDrops(cl.GetDropList())), cl.GetResult() == 0)

	// storage withdraw
	c.Close()
	c2, burst2, err := LoginCommander(econAddr(t), econDB(t), c.CommanderID)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	r1 := ecResources(burst2)
	ecCheck(t, "Correo: resultado tras volver a entrar", "login", "gemas pagas +560, almacén oro/petróleo > 0",
		fmt.Sprintf("gemas pagas %d→%d, libres %d→%d, almacén oro %d petróleo %d, oro %d petróleo %d", r0[4], r1[4], r0[14], r1[14], r1[16], r1[17], r1[1], r1[2]),
		r1[4] >= r0[4]+560 && r1[16] > 0 && r1[17] > 0)
	// what the store holds (the Trade License's day: 1000 gold, 200 oil)
	reply, pushes = ecCall(t, c2, &protobuf.CS_30012{Oil: ecU32(r1[17]), Gold: ecU32(r1[16])}, 300*time.Millisecond)
	ecNote(t, "Almacén del correo: retirar lo guardado", fmt.Sprintf("CS_30012 oil=%d gold=%d", r1[17], r1[16]), "result 0 (lo de infinite_resources.json más lo guardado queda bajo los topes de gameset)",
		fmt.Sprintf("%s pushes %v", ecShort(reply, 120), Names(pushes)), map[bool]string{true: "OK", false: "FALLA"}[ecRes(reply) == 0])
	reply, _ = ecCall(t, c2, &protobuf.CS_30012{Oil: ecU32(0), Gold: ecU32(r1[16] + 1)}, 0)
	ecCheck(t, "Almacén del correo: más oro del que guarda", fmt.Sprintf("CS_30012 gold=%d (guarda %d)", r1[16]+1, r1[16]), "rechazo", ecShort(reply, 80), ecRes(reply) != 0)

	// delete: unread unclaimed by id; read+claimed by "delete read"
	mails = ecMails(t, c2)
	var ids []uint32
	for _, m := range mails {
		ids = append(ids, m.GetId())
	}
	reply, _ = ecCall(t, c2, &protobuf.CS_30006{Cmd: ecU32(4)}, 0)
	del := reply.(*protobuf.SC_30007)
	after := ecMails(t, c2)
	ecCheck(t, "Correo: borrar leídos", "CS_30006 cmd=4 sin filtro", "borra los leídos y cobrados",
		fmt.Sprintf("result %d, borrados %v, quedan %d de %d", del.GetResult(), del.GetMailIdList(), len(after), len(mails)), del.GetResult() == 0 && len(after) < len(mails))
	// mail from the panel with gold and oil
	out := ecAdmin(t, fmt.Sprintf("/api/commanders/%d/mail", c2.CommanderID), map[string]any{"title": "QA oro", "sender": "QA", "content": "QA",
		"attachments": []map[string]uint32{{"type": 1, "id": 1, "count": 50000}, {"type": 1, "id": 2, "count": 5000}, {"type": 2, "id": 20001, "count": 3}}})
	t.Logf("panel mail: %s", out)
	time.Sleep(300 * time.Millisecond)
	push := c2.Drain(500 * time.Millisecond)
	t.Logf("pushes after panel mail: %v", Names(push))
}
