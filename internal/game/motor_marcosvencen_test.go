package game

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/protobuf"
	"google.golang.org/protobuf/proto"
)

// TestOraculo_MarcosConVencimiento_Datos: los marcos con vencimiento del
// servidor son las filas del cliente con time_second (los de 30 días).
func TestOraculo_MarcosConVencimiento_Datos(t *testing.T) {
	vistos := 0
	for kind, tabla := range map[uint32]string{dropTypeIconFrame: "item_data_frame", dropTypeChatFrame: "item_data_chat"} {
		for id, fila := range tablaCliente(t, tabla) {
			row, _ := fila.(map[string]any)
			if row == nil {
				continue
			}
			segundos, _ := row["time_second"].(float64)
			numero, _ := row["id"].(float64)
			if got := frameLifetimes()[[2]uint32{kind, uint32(numero)}]; float64(got) != segundos {
				t.Errorf("%s %s: time_second %v en el cliente, %d en el servidor", tabla, id, segundos, got)
			}
			if segundos > 0 {
				vistos++
			}
		}
	}
	if vistos == 0 || vistos != len(frameLifetimes()) {
		t.Fatalf("%d marcos con vencimiento en el cliente, %d en el servidor", vistos, len(frameLifetimes()))
	}
}

// TestMotor_MarcosConVencimiento: un marco de 30 días se lista con su fin;
// recibirlo otra vez mientras dura le suma otros 30 días; vencido deja de
// ser del comandante, se saca si lo llevaba puesto, y recibirlo de nuevo lo
// empieza desde hoy. Un marco común no vence.
func TestMotor_MarcosConVencimiento(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, time.Now()).ID
	ctx := context.Background()
	var marco, vida uint32
	for clave, segundos := range frameLifetimes() {
		if clave[0] == dropTypeIconFrame && (marco == 0 || clave[1] < marco) {
			marco, vida = clave[1], segundos
		}
	}
	if marco == 0 {
		t.Fatal("sin marcos de avatar con vencimiento en los datos")
	}
	const comun = 101
	dar := func(id uint32) {
		t.Helper()
		enTx(t, game, cmd, func(tx *Tx) error {
			return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeIconFrame), Id: proto.Uint32(id), Number: proto.Uint32(1)}})
		})
	}
	fin := func(id uint32) (uint32, bool) {
		t.Helper()
		owned, err := attireFrames(ctx, game.DB.Queries, cmd)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(owned.icons, func(f *protobuf.IDTIMEINFO) bool { return f.GetId() == id })
		if i < 0 {
			return 0, false
		}
		return owned.icons[i].GetTime(), true
	}
	cerca := func(got uint32, quiero int64) bool { return int64(got) >= quiero-10 && int64(got) <= quiero+10 }
	ahora := serverNow().Unix()

	dar(comun)
	dar(marco)
	if got, ok := fin(comun); !ok || got != 0 {
		t.Fatalf("marco común: fin %d, listado %v", got, ok)
	}
	primero, ok := fin(marco)
	if !ok || !cerca(primero, ahora+int64(vida)) {
		t.Fatalf("marco de %d s: fin %d, quería cerca de %d", vida, primero, ahora+int64(vida))
	}
	dar(marco)
	if got, _ := fin(marco); got != primero+vida {
		t.Fatalf("recibido otra vez: fin %d, quería %d", got, primero+vida)
	}

	// lo lleva puesto y vence
	if err := game.DB.SetIconFrame(ctx, db.SetIconFrameParams{CommanderID: cmd, IconFrame: marco}); err != nil {
		t.Fatal(err)
	}
	if look, err := appearance(ctx, game.DB.Queries, cmd); err != nil || look.IconFrame != marco {
		t.Fatalf("marco puesto: %d (%v)", look.IconFrame, err)
	}
	vencido := uint32(ahora - 60)
	if err := game.DB.SetTaskCounter(ctx, db.SetTaskCounterParams{CommanderID: cmd, SubType: attireSubIconFrameEnd, Target: marco, Value: vencido}); err != nil {
		t.Fatal(err)
	}
	if _, ok := fin(marco); ok {
		t.Error("un marco vencido sigue en la lista")
	}
	if tiene, err := ownsAttire(ctx, game.DB.Queries, cmd, dropTypeIconFrame, marco); err != nil || tiene {
		t.Errorf("un marco vencido sigue siendo del comandante (%v)", err)
	}
	if look, err := appearance(ctx, game.DB.Queries, cmd); err != nil || look.IconFrame != defaultAppearance {
		t.Errorf("el marco vencido sigue puesto: %d (%v)", look.IconFrame, err)
	}
	dar(marco)
	if got, ok := fin(marco); !ok || !cerca(got, ahora+int64(vida)) {
		t.Errorf("recibido después de vencer: fin %d, quería cerca de %d", got, ahora+int64(vida))
	}
}

// TestMotor_MarcosConVencimiento_SinFin: un marco con vencimiento guardado
// sin fin (lo que había antes de llevar la cuenta) es para siempre, y
// recibirlo otra vez no lo vuelve temporal.
func TestMotor_MarcosConVencimiento_SinFin(t *testing.T) {
	oficial(t)
	game := nuevoJuego(t)
	cmd := nuevoComandante(t, game.DB, time.Now()).ID
	ctx := context.Background()
	var burbuja uint32
	for clave := range frameLifetimes() {
		if clave[0] == dropTypeChatFrame && (burbuja == 0 || clave[1] < burbuja) {
			burbuja = clave[1]
		}
	}
	if burbuja == 0 {
		t.Fatal("sin marcos de chat con vencimiento en los datos")
	}
	if err := game.DB.AddAttireFrame(ctx, db.AddAttireFrameParams{CommanderID: cmd, DropType: dropTypeChatFrame, FrameID: burbuja}); err != nil {
		t.Fatal(err)
	}
	enTx(t, game, cmd, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeChatFrame), Id: proto.Uint32(burbuja), Number: proto.Uint32(1)}})
	})
	owned, err := attireFrames(ctx, game.DB.Queries, cmd)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(owned.chats, func(f *protobuf.IDTIMEINFO) bool { return f.GetId() == burbuja })
	if i < 0 || owned.chats[i].GetTime() != 0 {
		t.Fatalf("marco guardado sin fin: %v", owned.chats)
	}
}
