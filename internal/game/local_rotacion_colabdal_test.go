//go:build !core

package game

import (
	"context"
	"regexp"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// La colaboración DATE A LANE (50256, tipo 132, r10):
// seis sectores (extraenemy_series_template) con una serie Normal y
// una Hard cada uno (activity_series_enemy 4001/4002...). El cliente traza con
// CS_11202 cmd 1 (arg1 la serie de la dificultad), pelea con CS_40001/40003
// del sistema 18 y liquida con cmd 2 [cliente: bossrushtracingcommand.lua,
// battlegatebossrushcollabrate.lua, bossrushsettlementcommand.lua]. Antes no
// había handler para el 132: el cmd 1 daba 1 y la serie no se podía jugar.

const (
	dalActividad = 50256 // DALMainPage, tipo 132
	dalPaginaPT  = 50253 // Nightmare Rhapsody: PT 587 (Trust)
	dalSector1   = 1     // extraenemy_series_template 1: jefe 13 (hp 300)
	dalJefe1     = 13
	dalNormal1   = 4001  // la serie Normal del sector 1
	dalNormal2   = 4011  // la serie Normal del sector 2 (pre_chapter [1])
	dalMision1   = 24702 // "Seize full control of Anomalous Area - Sector 1" (sub_type 426)
)

// dalOperacion manda un CS_11202 a la colaboración y devuelve su SC_11203 y
// todo lo que se mandó.
func dalOperacion(t *testing.T, game *Game, commanderID, cmd, arg1, arg2 uint32, flotas []uint32) (*protobuf.SC_11203, []enviado) {
	t.Helper()
	cliente := clienteFalso(commanderID)
	req := &protobuf.CS_11202{ActivityId: proto.Uint32(dalActividad), Cmd: proto.Uint32(cmd), Arg1: proto.Uint32(arg1), Arg2: proto.Uint32(arg2), ArgList: flotas}
	if err := game.handleActivityOperation(cliente, req); err != nil {
		t.Fatal(err)
	}
	return primero[*protobuf.SC_11203](t, cliente, 11203), enviados(t, cliente)
}

// dalBatalla pelea una batalla del sistema 18 y devuelve el resultado de
// CS_40001 y de CS_40003.
func dalBatalla(t *testing.T, game *Game, commanderID, expedicion uint32, flota []uint32) (uint32, uint32) {
	t.Helper()
	cliente := clienteFalso(commanderID)
	if err := game.handleBeginStage(cliente, &protobuf.CS_40001{System: proto.Uint32(systemBossRushCollab), Data: proto.Uint32(expedicion), ShipIdList: flota}); err != nil {
		t.Fatal(err)
	}
	inicio := primero[*protobuf.SC_40002](t, cliente, 40002).GetResult()
	var stats []*protobuf.STATISTICSINFO
	for _, id := range flota {
		stats = append(stats, &protobuf.STATISTICSINFO{ShipId: proto.Uint32(id), HpRest: proto.Uint32(10000), DamageCaused: proto.Uint32(1000)})
	}
	cliente = clienteFalso(commanderID)
	if err := game.handleFinishStage(cliente, &protobuf.CS_40003{System: proto.Uint32(systemBossRushCollab), Data: proto.Uint32(expedicion), Score: proto.Uint32(scoreS), Statistics: stats}); err != nil {
		t.Fatal(err)
	}
	return inicio, primero[*protobuf.SC_40004](t, cliente, 40004).GetResult()
}

// dalConFlota es un comandante con tres naves y petróleo.
func dalConFlota(t *testing.T, game *Game) (db.Commander, []uint32) {
	t.Helper()
	c := nuevoComandante(t, game.DB, time.Now())
	var flota []uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		for range 3 {
			ship, err := tx.AddShip(101171)
			if err != nil {
				return err
			}
			flota = append(flota, ship.GetId())
		}
		return tx.AddResource(ResourceOil, 5000)
	})
	return c, flota
}

// dalJefes es lo que contesta CS_26081: jefe -> (HP en 1/10000, muerte).
func dalJefes(t *testing.T, game *Game, commanderID uint32) map[uint32][2]uint32 {
	t.Helper()
	cliente := clienteFalso(commanderID)
	if err := game.handleCollabBossRushData(cliente, &protobuf.CS_26081{ActId: proto.Uint32(dalActividad)}); err != nil {
		t.Fatal(err)
	}
	r := primero[*protobuf.SC_26082](t, cliente, 26082)
	jefes := map[uint32][2]uint32{}
	for _, b := range r.GetBossList() {
		jefes[b.GetId()] = [2]uint32{b.GetBossHp(), b.GetDeath()}
	}
	return jefes
}

// TestMotor_ColabDAL_SerieDelSector: trazar la serie Normal del sector 1,
// pelear sus dos batallas del sistema 18 y liquidarla: SC_40009 con el
// sistema 18 y la serie, los premios de pass_awards_display (Battle
// Contributions 588 y la confianza 587 de la página 50253), el sector en
// data1_list y una vida menos del jefe 13 en CS_26081.
func TestMotor_ColabDAL_SerieDelSector(t *testing.T) {
	rot := rotacionCon(t, dalActividad)
	if rot == "" {
		t.Skip("ninguna rotación abre 50256")
	}
	if !conRotacionActiva(t, rot, sinCapaDAL) {
		return
	}
	if _, abierta := openActivity(dalActividad, time.Now()); !abierta {
		t.Fatalf("50256 cerrada con %s activa", rot)
	}
	game := nuevoJuego(t)
	c, flota := dalConFlota(t, game)

	if r, _ := dalOperacion(t, game, c.ID, 1, dalNormal1, bossRushSingle, []uint32{dalSector1*10 + 1}); r.GetResult() != 0 {
		t.Fatalf("cmd 1 (trazar 4001): resultado %d", r.GetResult())
	}
	expediciones := bossRushTablesOrLog().series[dalNormal1].ExpeditionID
	if len(expediciones) != 2 {
		t.Fatalf("4001: expediciones %v", expediciones)
	}
	for _, exp := range expediciones {
		if inicio, fin := dalBatalla(t, game, c.ID, exp, flota); inicio != 0 || fin != 0 {
			t.Fatalf("batalla %d del sistema 18: CS_40001 %d, CS_40003 %d", exp, inicio, fin)
		}
	}
	r, msgs := dalOperacion(t, game, c.ID, 2, 0, 0, nil)
	if r.GetResult() != 0 {
		t.Fatalf("cmd 2 (liquidar): resultado %d", r.GetResult())
	}
	var liquidacion *protobuf.SC_40009
	for _, m := range msgs {
		if p, ok := m.Msg.(*protobuf.SC_40009); ok {
			liquidacion = p
		}
	}
	if liquidacion == nil || liquidacion.GetSystem() != systemBossRushCollab || liquidacion.GetArg1() != dalNormal1 || len(liquidacion.GetRe40004()) != 2 {
		t.Fatalf("SC_40009: %v", liquidacion)
	}
	if len(liquidacion.GetRe40004()[1].GetShipExpList()) != len(flota) {
		t.Errorf("la batalla del sistema 18 no dio EXP a las naves: %v", liquidacion.GetRe40004()[1])
	}
	premio := map[[2]uint32]uint32{}
	for _, d := range r.GetAwardList() {
		premio[[2]uint32{d.GetType(), d.GetId()}] += d.GetNumber()
	}
	if premio[[2]uint32{dropTypeResource, 588}] != 30 || premio[[2]uint32{dropTypeResource, 587}] != 11 {
		t.Errorf("premios de 4001 (pass_awards_display: 588 x30, 587 x11): %v", premio)
	}
	ctx := context.Background()
	estado, err := activityState(ctx, game.DB.Queries, c.ID, activityConfigs[dalActividad])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(estado.Data1List, []uint32{dalSector1}) || estado.Data2 != 0 {
		t.Errorf("50256 después de ganar el sector 1: data1_list %v, data2 %d", estado.Data1List, estado.Data2)
	}
	if pagina, abierta := openActivity(dalPaginaPT, time.Now()); abierta {
		pt, err := activityState(ctx, game.DB.Queries, c.ID, pagina)
		if err != nil {
			t.Fatal(err)
		}
		if pt.Data1 != 11 {
			t.Errorf("la página 50253 tiene %d de confianza, la serie dio 11", pt.Data1)
		}
	}
	if jefe := dalJefes(t, game, c.ID)[dalJefe1]; jefe != [2]uint32{bossHpRate(300, 1), 0} {
		t.Errorf("jefe 13 después de una victoria: HP %d, muerte %d", jefe[0], jefe[1])
	}
	// sin serie trazada, el cmd 2 se rechaza
	if r, _ := dalOperacion(t, game, c.ID, 2, 0, 0, nil); r.GetResult() == 0 {
		t.Error("cmd 2 sin serie trazada: resultado 0")
	}
}

// TestMotor_ColabDAL_SectorTomado: el sector 2 se traza recién con el jefe del
// sector 1 muerto y el sector 1 ganado por el comandante (IsPlayerUnlock), y
// la misión 426 del sector 1 (24702) se cobra cuando su jefe murió [cliente:
// task.lua getProgress, GetBossTimeStamp ~= 0].
func TestMotor_ColabDAL_SectorTomado(t *testing.T) {
	rot := rotacionCon(t, dalActividad)
	if rot == "" {
		t.Skip("ninguna rotación abre 50256")
	}
	if !conRotacionActiva(t, rot, sinCapaDAL) {
		return
	}
	ctx := context.Background()
	game := nuevoJuego(t)
	c, _ := dalConFlota(t, game)
	config := taskConfigs[dalMision1]
	if config.SubType != TaskSubCollabBossDefeat {
		t.Fatalf("24702: sub_type %d", config.SubType)
	}
	if err := game.DB.InTx(ctx, func(q *db.Queries) error {
		_, err := q.CreateTask(ctx, db.CreateTaskParams{CommanderID: c.ID, TaskID: dalMision1, AcceptTime: uint32(time.Now().Unix())})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if p, ok, err := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); err != nil || !ok || p != 0 {
		t.Fatalf("426 con el jefe vivo: progreso %d (calculado %v, %v)", p, ok, err)
	}
	if _, ok, _ := game.taskClaim(ctx, c.ID, dalMision1); ok {
		t.Fatal("24702 se cobraba con el jefe 13 vivo")
	}
	if r, _ := dalOperacion(t, game, c.ID, 1, dalNormal2, bossRushSingle, []uint32{21}); r.GetResult() == 0 {
		t.Fatal("el sector 2 se trazó con el jefe del sector 1 vivo")
	}
	// el jefe 13 (hp 300) cae con 300 victorias del sector 1
	victorias := make([]uint32, extraEnemyConfigs[dalJefe1].HP)
	for i := range victorias {
		victorias[i] = dalSector1
	}
	enTx(t, game, c.ID, func(tx *Tx) error {
		state, err := activityState(tx.ctx, tx.Queries, tx.commanderID, activityConfigs[dalActividad])
		if err != nil {
			return err
		}
		state.Data1List = victorias
		return tx.SaveActivity(tx.ctx, db.SaveActivityParams(state))
	})
	if jefe := dalJefes(t, game, c.ID)[dalJefe1]; jefe[0] != 0 || jefe[1] == 0 {
		t.Fatalf("jefe 13 con 300 victorias: HP %d, muerte %d", jefe[0], jefe[1])
	}
	if p, ok, err := clientTaskProgress(ctx, game.DB.Queries, c.ID, config, time.Now()); err != nil || !ok || p != 1 {
		t.Fatalf("426 con el jefe muerto: progreso %d (calculado %v, %v)", p, ok, err)
	}
	if _, ok, _ := game.taskClaim(ctx, c.ID, dalMision1); !ok {
		t.Error("24702 no se cobra con el jefe 13 muerto")
	}
	if r, _ := dalOperacion(t, game, c.ID, 1, dalNormal2, bossRushSingle, []uint32{21}); r.GetResult() != 0 {
		t.Errorf("el sector 2 no se traza con el sector 1 tomado y ganado: resultado %d", r.GetResult())
	}
	// otro comandante, que nunca ganó el sector 1, no puede seguir
	otro, _ := dalConFlota(t, game)
	if r, _ := dalOperacion(t, game, otro.ID, 1, dalNormal2, bossRushSingle, []uint32{21}); r.GetResult() == 0 {
		t.Error("el sector 2 se trazó sin haber ganado nunca el sector 1")
	}
}

// TestMotor_ColabDAL_SinSerieAjena: el cmd 1 rechaza una serie que no es de
// los sectores de la colaboración, y el sistema 18 no empieza una batalla sin
// la serie trazada.
func TestMotor_ColabDAL_SinSerieAjena(t *testing.T) {
	rot := rotacionCon(t, dalActividad)
	if rot == "" {
		t.Skip("ninguna rotación abre 50256")
	}
	if !conRotacionActiva(t, rot, sinCapaDAL) {
		return
	}
	game := nuevoJuego(t)
	c, flota := dalConFlota(t, game)
	if r, _ := dalOperacion(t, game, c.ID, 1, 4101, bossRushSingle, []uint32{11}); r.GetResult() == 0 {
		t.Error("cmd 1 con una serie ajena (4101): resultado 0")
	}
	if inicio, _ := dalBatalla(t, game, c.ID, 1980001, flota); inicio == 0 {
		t.Error("CS_40001 del sistema 18 sin serie trazada: resultado 0")
	}
}

// TestLocal_EventsCheck_ColabDAL: `events check` ve el 132 como el
// despachador: el cliente lo opera con CS_11202 [cliente:
// bossrushtracingcommand.lua] y, con su handler, "funciona"; antes figuraba
// en checkOtherPackets y decía "funciona" sin poder jugarse. La misión
// 426 se cuenta.
func TestLocal_EventsCheck_ColabDAL(t *testing.T) {
	traza := fuenteCliente(t, "controller/command/activity/bossrushtracingcommand.lua.lua")
	if !regexp.MustCompile(`ACTIVITY_TYPE_BOSS_RUSH_DAL_COLLAB`).MatchString(traza) || !regexp.MustCompile(`Send\(11202,`).MatchString(traza) {
		t.Fatal("bossrushtracingcommand.lua ya no manda CS_11202 para BOSS_RUSH_DAL_COLLAB")
	}
	if !checkClientOperated[activityTypeBossRushDalCollab] || checkOtherPackets[activityTypeBossRushDalCollab] {
		t.Errorf("132: operado por el cliente %v, en checkOtherPackets %v", checkClientOperated[132], checkOtherPackets[132])
	}
	if activityOperation(activityTypeBossRushDalCollab) == nil || checkServer(activityTypeBossRushDalCollab) != checkWorks {
		t.Errorf("132: el despachador no lo atiende o el chequeo dice %q", checkServer(132))
	}
	if !checkCountedSubTypes[TaskSubCollabBossDefeat] {
		t.Error("426 no figura entre los sub_type contados")
	}
}

// sinCapaDAL: el motor con un HP por victoria (collab_boss_rush.json apagado,
// local_collabbossrush.go)
var sinCapaDAL = map[string]*string{"collab_boss_rush.json": texto(`{"enabled": false}`)}
