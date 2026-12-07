package game

// Las páginas de historias de skins (tipo 117).

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestOraculo_SkinStory_Paginas: las historias de cada página
// (config_client.story por StoryName2StoryId) son las que pide su misión
// "Read the whole story" del propio cliente (task_data_template target_id:
// 24577 para 50202, 29017 para 51605).
func TestOraculo_SkinStory_Paginas(t *testing.T) {
	for _, caso := range []struct {
		pagina uint32
		mision string
	}{{50202, "24577"}, {51605, "29017"}} {
		tarea, ok := tablaCliente(t, "task_data_template")[caso.mision].(map[string]any)
		if !ok {
			t.Fatalf("misión %s sin fila en el cliente", caso.mision)
		}
		var espera []uint32
		switch lista := tarea["target_id"].(type) {
		case []any:
			for _, v := range lista {
				espera = append(espera, uint32(v.(float64)))
			}
		case map[string]any: // una lista de Lua guardada como objeto
			for _, v := range lista {
				espera = append(espera, uint32(v.(float64)))
			}
		}
		slices.Sort(espera)
		got := slices.Sorted(slices.Values(skinStoryPages()[caso.pagina]))
		if !slices.Equal(got, espera) {
			t.Errorf("página %d: historias %v, la misión %s pide %v", caso.pagina, got, caso.mision, espera)
		}
	}
}

// TestMotor_SkinStory_Llaves: la llave de 50202, que sus misiones pagan como
// ítem [2, 65720, 1], suma a data1 (placeholderDrop, virtual_type 101);
// abrir una historia de la página toma una; sin llaves, con una historia
// ajena o ya vista, se rechaza sin tomar ninguna.
func TestMotor_SkinStory_Llaves(t *testing.T) {
	if kind, id := placeholderDrop(dropTypeItem, 65720); kind != dropTypeVItem || id != 65720 {
		t.Fatalf("[2, 65720] = [%d, %d], es el ítem virtual 65720 (virtual_type 101 de 50202)", kind, id)
	}
	const pagina = 50202
	viejo, existia := activityConfigs[pagina]
	defer func() {
		if existia {
			activityConfigs[pagina] = viejo
		} else {
			delete(activityConfigs, pagina)
		}
	}()
	activityConfigs[pagina] = activityConfig{ID: pagina, Type: activityTypeSkinStory, ConfigID: 65720, Time: gamedata.Window{Always: true}}
	config := activityConfigs[pagina]
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	llaves := func() uint32 {
		state, err := activityState(t.Context(), game.DB.Queries, c.ID, config)
		if err != nil {
			t.Fatal(err)
		}
		return state.Data1
	}
	abrir := func(historia uint32) error {
		var err error
		enTx(t, game, c.ID, func(tx *Tx) error {
			err = tx.openSkinStory(config, historia)
			if refused(err) {
				return nil
			}
			return err
		})
		return err
	}
	// la misión 24561 paga [2, 65720, 1]
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops(configDrops([][]uint32{{dropTypeItem, 65720, 1}}))
	})
	if got := llaves(); got != 1 {
		t.Fatalf("data1 tras la misión = %d, se esperaba 1", got)
	}
	if err := abrir(9999); err != errSkinStoryNotOfPage || llaves() != 1 {
		t.Errorf("historia ajena: %v, llaves %d", err, llaves())
	}
	if err := game.DB.AddStory(t.Context(), db.AddStoryParams{CommanderID: c.ID, StoryID: 7191}); err != nil {
		t.Fatal(err)
	}
	if err := abrir(7191); err != errSkinStorySeen || llaves() != 1 {
		t.Errorf("historia ya vista: %v, llaves %d", err, llaves())
	}
	if err := abrir(7195); err != nil || llaves() != 0 {
		t.Errorf("abrir 7195: %v, llaves %d (se esperaba 0)", err, llaves())
	}
	if err := abrir(7196); err != errSkinStoryNoKey || llaves() != 0 {
		t.Errorf("sin llaves: %v, llaves %d", err, llaves())
	}
	// por el despachador: SC_11203 result 0
	enTx(t, game, c.ID, func(tx *Tx) error {
		return tx.grantDrops([]*protobuf.DROPINFO{{Type: proto.Uint32(dropTypeVItem), Id: proto.Uint32(65720), Number: proto.Uint32(1)}})
	})
	cliente := clienteFalso(c.ID)
	if err := game.handleActivityOperation(cliente, &protobuf.CS_11202{ActivityId: proto.Uint32(pagina), Cmd: proto.Uint32(1), Arg1: proto.Uint32(7196)}); err != nil {
		t.Fatal(err)
	}
	if reply := primero[*protobuf.SC_11203](t, cliente, 11203); reply.GetResult() != 0 || llaves() != 0 {
		t.Errorf("CS_11202 cmd 1 arg1 7196: result %d, llaves %d", reply.GetResult(), llaves())
	}
}
