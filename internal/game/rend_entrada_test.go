package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// plantillasDeArchivo elige, siempre las mismas, dos plantillas de un mismo
// grupo del Archivo con distintas estrellas y una de cada uno de otros tres
// grupos.
func plantillasDeArchivo(t *testing.T) ([2]uint32, [3]uint32) {
	t.Helper()
	ids := make([]uint32, 0, len(ownableShips))
	for id := range ownableShips {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	porGrupo := map[uint32][]uint32{}
	var grupos []uint32
	for _, id := range ids {
		grupo := shipGroup(id)
		if !archiveGroups[grupo] {
			continue
		}
		if len(porGrupo[grupo]) == 0 {
			grupos = append(grupos, grupo)
		}
		porGrupo[grupo] = append(porGrupo[grupo], id)
	}
	var par [2]uint32
	var otros [3]uint32
	n := 0
	for _, grupo := range grupos {
		plantillas := porGrupo[grupo]
		ultima := plantillas[len(plantillas)-1]
		if par[0] == 0 && len(plantillas) > 1 && ownableShips[plantillas[0]].Star < ownableShips[ultima].Star {
			par = [2]uint32{plantillas[0], ultima}
			continue
		}
		if n < len(otros) {
			otros[n] = plantillas[0]
			n++
		}
	}
	if par[0] == 0 || n < len(otros) {
		t.Fatalf("los datos no dan un grupo con dos plantillas y otros tres: %v %v", par, otros)
	}
	return par, otros
}

// TestRend_Archivo_SubeLoMismoQueNavePorNave: levantar las entradas del
// Archivo desde las naves leyendo las entradas una vez y escribiendo solo las
// que una nave sube deja lo mismo que un UPDATE por cada nave. El escenario
// tiene lo que los separa: dos naves del mismo grupo (la entrada sube al
// mejor valor de las dos), una entrada por debajo de su nave, una por encima
// (no se toca), una a medias (sube solo lo que le falta), una nave con
// juramento y un grupo sin entrada (no se crea).
func TestRend_Archivo_SubeLoMismoQueNavePorNave(t *testing.T) {
	par, otros := plantillasDeArchivo(t)
	ctx := t.Context()
	armar := func() (*Game, uint32) {
		t.Helper()
		game := nuevoJuego(t)
		c := nuevoComandante(t, game.DB, time.Now())
		for _, plantilla := range []uint32{par[0], par[1], otros[0], otros[1], otros[2]} {
			enTx(t, game, c.ID, func(tx *Tx) error {
				_, err := tx.addShip(plantilla, 0)
				return err
			})
		}
		naves, err := game.DB.ListShipsByCommander(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, nave := range naves {
			cambio := db.UpdateShipBattleStateParams{ID: nave.ID, CommanderID: c.ID, Level: nave.Level, Exp: nave.Exp, Intimacy: nave.Intimacy, Energy: nave.Energy}
			switch nave.TemplateID {
			case par[0]:
				cambio.Level, cambio.Intimacy = 90, 7000
			case par[1]:
				cambio.Level, cambio.Intimacy = 40, 9000
			case otros[0]:
				cambio.Level, cambio.Intimacy = 70, 6000
				if err := game.DB.ProposeShip(ctx, db.ProposeShipParams{Propose: 1, ID: nave.ID, CommanderID: c.ID}); err != nil {
					t.Fatal(err)
				}
			case otros[1]:
				cambio.Level, cambio.Intimacy = 50, 5500
			case otros[2]:
				cambio.Level, cambio.Intimacy = 30, 5200
			default:
				continue // la nave con la que empieza el comandante
			}
			if err := game.DB.UpdateShipBattleState(ctx, cambio); err != nil {
				t.Fatal(err)
			}
		}
		// las entradas, como las dejaría un servidor que no las subía
		fijar := func(plantilla, nivel, afinidad, estrellas, juramento uint32) {
			t.Helper()
			n, err := game.DB.ArchivesSetShipGroup(ctx, db.ArchivesSetShipGroupParams{
				CommanderID: c.ID, GroupID: shipGroup(plantilla), LvMax: nivel, IntimacyMax: afinidad, Star: estrellas, MarryFlag: juramento})
			if err != nil || n != 1 {
				t.Fatalf("entrada del grupo %d: %d filas, %v", shipGroup(plantilla), n, err)
			}
		}
		fijar(par[0], 1, 0, 1, 0)         // por debajo de sus dos naves
		fijar(otros[0], 70, 100, 1, 0)    // a medias: el nivel ya está
		fijar(otros[1], 125, 20000, 6, 1) // por encima: no se toca
		if n, err := game.DB.ArchivesDeleteShipGroup(ctx, db.ArchivesDeleteShipGroupParams{CommanderID: c.ID, GroupID: shipGroup(otros[2])}); err != nil || n != 1 {
			t.Fatalf("borrar la entrada del grupo %d: %d filas, %v", shipGroup(otros[2]), n, err)
		}
		return game, c.ID
	}
	entradas := func(game *Game, comandante uint32) []db.CommanderShipGroup {
		t.Helper()
		grupos, err := game.DB.ListShipGroups(ctx, comandante)
		if err != nil {
			t.Fatal(err)
		}
		for i := range grupos {
			grupos[i].CommanderID = 0 // cada base numera a su comandante
		}
		slices.SortFunc(grupos, func(a, b db.CommanderShipGroup) int { return int(a.GroupID) - int(b.GroupID) })
		return grupos
	}

	// como era: un UPDATE por cada nave
	viejo, comandanteViejo := armar()
	naves, err := viejo.DB.ListShipsByCommander(ctx, comandanteViejo)
	if err != nil {
		t.Fatal(err)
	}
	for _, nave := range naves {
		if _, err := raiseShipGroup(ctx, viejo.DB.Queries, nave); err != nil {
			t.Fatal(err)
		}
	}
	nuevo, comandanteNuevo := armar()
	if err := raiseShipGroups(ctx, nuevo.DB.Queries, comandanteNuevo); err != nil {
		t.Fatal(err)
	}
	esperado, obtenido := entradas(viejo, comandanteViejo), entradas(nuevo, comandanteNuevo)
	if !slices.Equal(esperado, obtenido) {
		t.Fatalf("las entradas no quedan como con un UPDATE por nave:\n ahora %+v\n antes %+v", obtenido, esperado)
	}

	// y lo que tenía que pasar, pasó
	por := map[uint32]db.CommanderShipGroup{}
	for _, entrada := range obtenido {
		por[entrada.GroupID] = entrada
	}
	if e := por[shipGroup(par[0])]; e.LvMax != 90 || e.IntimacyMax != 9000 || e.Star != ownableShips[par[1]].Star {
		t.Errorf("dos naves del mismo grupo: %+v, esperaba nivel 90, afinidad 9000 y las estrellas de la mejor (%d)", e, ownableShips[par[1]].Star)
	}
	if e := por[shipGroup(otros[0])]; e.LvMax != 70 || e.IntimacyMax != 6000 || e.MarryFlag != 1 {
		t.Errorf("la entrada a medias: %+v, esperaba nivel 70, afinidad 6000 y el juramento", e)
	}
	if e := por[shipGroup(otros[1])]; e.LvMax != 125 || e.IntimacyMax != 20000 || e.Star != 6 || e.MarryFlag != 1 {
		t.Errorf("la entrada por encima de su nave cambió: %+v", e)
	}
	if _, esta := por[shipGroup(otros[2])]; esta {
		t.Error("se creó la entrada de un grupo que no la tenía")
	}
	// otra vez, sin nada que subir: no cambia nada
	if err := raiseShipGroups(ctx, nuevo.DB.Queries, comandanteNuevo); err != nil {
		t.Fatal(err)
	}
	if otra := entradas(nuevo, comandanteNuevo); !slices.Equal(obtenido, otra) {
		t.Errorf("una segunda pasada cambió las entradas:\n %+v\n %+v", otra, obtenido)
	}
}

// TestRend_Tareas_UnaLecturaPorPasada: el progreso de las tareas que se
// calcula del estado del comandante da lo mismo con una sola lectura del
// pueblo de frontera, de las tareas cobradas, de las listas de las
// actividades y de las actividades abiertas para todas las tareas de una
// pasada que leyendo todo de nuevo en cada tarea, que es lo que hacía. Corre
// sobre una copia de una base real (PERF_DB), con todas las tareas de los
// datos: es donde hay un pueblo abierto, tareas cobradas y listas con algo.
func TestRend_Tareas_UnaLecturaPorPasada(t *testing.T) {
	origen := os.Getenv("PERF_DB")
	if origen == "" {
		t.Skip("PERF_DB no está: la comparación necesita una base con estado")
	}
	copia := filepath.Join(t.TempDir(), "belfast.db")
	if err := copyFile(origen, copia); err != nil {
		t.Fatal(err)
	}
	game := &Game{DB: abrirBase(t, copia)}
	ctx := t.Context()
	ids := make([]uint32, 0, len(taskConfigs))
	for id := range taskConfigs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	una := newQuestState(ctx, game.DB.Queries, 1)
	calculadas, conValor, distintas := 0, 0, 0
	for _, id := range ids {
		config := taskConfigs[id]
		valor, ok, err := una.progress(config)
		valorSola, okSola, errSola := newQuestState(ctx, game.DB.Queries, 1).progress(config)
		if (err == nil) != (errSola == nil) || ok != okSola || valor != valorSola {
			distintas++
			if distintas <= 10 {
				t.Errorf("tarea %d (sub tipo %d): %d %v %v en la pasada, %d %v %v sola", id, config.SubType, valor, ok, err, valorSola, okSola, errSola)
			}
		}
		if ok {
			calculadas++
			if valor > 0 {
				conValor++
			}
		}
	}
	if calculadas == 0 || conValor == 0 {
		t.Fatalf("la comparación no miró nada: %d tareas calculadas, %d con progreso", calculadas, conValor)
	}
	t.Logf("%d tareas, %d calculadas del estado (%d con progreso), %d distintas", len(ids), calculadas, conValor, distintas)
}
