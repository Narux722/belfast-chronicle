package game

// Misiones de Tactical Research META.

import (
	"sort"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/db"
)

// TestOraculo_Meta_MisionesTactical: lo que muestra el cliente de la
// investigación de una habilidad META (metacharactertacticslayer.lua): cada
// misión de skill_levelup_task suma su EXP por vez hasta su límite (0 sin
// límite), el día da hasta meta_skill_exp_max y lo primero cuenta doble
// mientras quepa en meta_skill_exp_double; "con X en la flota" pide la nave
// en la flota y el nivel del enemigo de target_id.
func TestOraculo_Meta_MisionesTactical(t *testing.T) {
	if l := metaSkillExpLimits(); l != [2]uint32{30000, 9000} {
		t.Fatalf("gameset meta_skill_exp_max/double %v, el cliente 9.3.397 tiene 30000 y 9000", l)
	}
	// una nave META cuya habilidad de nivel 1 tiene una misión 180 con su grupo
	var template, skill uint32
	var conNave, ejercicio []uint32 // [tarea, límite, EXP]
	templates := make([]uint32, 0, len(metaTacticsSkills))
	for id := range metaTacticsSkills {
		templates = append(templates, id)
	}
	sort.Slice(templates, func(i, j int) bool { return templates[i] < templates[j] })
	for _, id := range templates {
		for _, s := range metaTacticsSkills[id] {
			row, ok := metaSkillTasksByLevel[s][1]
			if !ok {
				continue
			}
			var nave, ej []uint32
			for _, e := range row.LevelupTasks {
				c := metaTaskConfigs()[e[0]]
				if c.SubType == metaSubWinWithShip && metaNumber(c.TargetID) == 0 && metaNumber(c.TargetID2) == shipGroup(id) {
					nave = e
				}
				if c.SubType == TaskSubExercise && e[1] == 0 {
					ej = e
				}
			}
			if nave != nil && ej != nil {
				template, skill, conNave, ejercicio = id, s, nave, ej
				break
			}
		}
		if template != 0 {
			break
		}
	}
	if template == 0 {
		t.Fatal("ninguna nave META con las misiones de prueba")
	}
	game := nuevoJuego(t)
	c := nuevoComandante(t, game.DB, diaTienda)
	ctx := t.Context()
	var shipID uint32
	enTx(t, game, c.ID, func(tx *Tx) error {
		ship, err := tx.AddShip(template)
		if err != nil {
			return err
		}
		shipID = ship.GetId()
		if err := tx.AddShipSkill(ctx, db.AddShipSkillParams{ShipID: shipID, SkillID: skill, Level: 1}); err != nil {
			return err
		}
		return tx.SetShipSkillExp(ctx, db.SetShipSkillExpParams{Level: 1, Exp: 0, ShipID: shipID, SkillID: skill})
	})
	now := time.Now()
	if err := game.DB.SetMetaTactics(ctx, db.SetMetaTacticsParams{ShipID: shipID, SkillID: skill, Day: metaDay(now)}); err != nil {
		t.Fatal(err)
	}
	contar := func(events ...TaskEvent) uint32 {
		var add uint32
		_, _, err := game.commit(ctx, c.ID, func(tx *Tx) error {
			updates, err := countMetaTasks(ctx, tx.Queries, c.ID, events, now)
			for _, u := range updates {
				add += u.GetAddExp()
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return add
	}
	// un ejercicio: su EXP, doble
	if got := contar(TaskEvent{SubType: TaskSubExercise, Count: 1}); got != 2*ejercicio[2] {
		t.Errorf("un ejercicio: %d de EXP, el cliente %d (x2)", got, 2*ejercicio[2])
	}
	// una victoria sin la nave en la flota no cuenta para "con X en la flota"
	otra := TaskEvent{SubType: metaSubWinWithShip, Target: 90, Count: 1, Fleet: []uint32{shipID + 1000}}
	con := TaskEvent{SubType: metaSubWinWithShip, Target: 90, Count: 1, Fleet: []uint32{shipID}}
	sinNave := contar(otra)
	conLa := contar(con)
	if sinNave != 0 || conLa < 2*conNave[2] {
		t.Errorf("victoria sin la nave: %d; con la nave: %d (al menos %d)", sinNave, conLa, 2*conNave[2])
	}
	// en la parte doble, una finalización cuenta como dos (wikis EN y CN)
	if limite := conNave[1]; limite == 0 || limite >= 2 {
		counts, _ := game.DB.ActivityKeyList(ctx, c.ID, metaTaskKeyBase+skill, shipID)
		if counts[conNave[0]] != 2 {
			t.Errorf("una victoria en la parte doble contó %d (2)", counts[conNave[0]])
		}
	}
	tactics, err := newTx(ctx, game.DB.Queries, c.ID).loadOneMetaTactics(shipID, metaDay(now))
	if err != nil {
		t.Fatal(err)
	}
	list, err := metaTaskList(ctx, game.DB.Queries, c.ID, tactics)
	if err != nil || len(list) == 0 {
		t.Errorf("SC_63314.tasks vacío (%v)", err)
	}
	// el límite de la misión: lo que queda de él, nada más
	if limite := conNave[1]; limite > 0 {
		counts, _ := game.DB.ActivityKeyList(ctx, c.ID, metaTaskKeyBase+skill, shipID)
		resto := limite - counts[conNave[0]]
		row := metaSkillTasksByLevel[skill][1]
		if resto*2*conNave[2] < row.NeedExp { // sin subir de nivel en el medio
			contar(TaskEvent{SubType: metaSubWinWithShip, Target: 0, Count: limite + 5, Fleet: []uint32{shipID}})
			counts, _ = game.DB.ActivityKeyList(ctx, c.ID, metaTaskKeyBase+skill, shipID)
			if counts[conNave[0]] != limite {
				t.Errorf("misión %d: %d veces, el límite es %d", conNave[0], counts[conNave[0]], limite)
			}
		}
	}
	// el tope del día (y la subida de nivel, que reinicia los conteos)
	contar(TaskEvent{SubType: TaskSubExercise, Count: 100000})
	if tactics, err = newTx(ctx, game.DB.Queries, c.ID).loadOneMetaTactics(shipID, metaDay(now)); err != nil {
		t.Fatal(err)
	}
	if tactics.state.DayExp != 30000 || tactics.state.DoubleExp > 9000 {
		t.Errorf("día: %d de EXP (tope 30000), doble %d (tope 9000)", tactics.state.DayExp, tactics.state.DoubleExp)
	}
	if level := tactics.skillLevel(skill); level < 2 {
		t.Errorf("con 30000 de EXP la habilidad sigue en %d", level)
	} else if counts, _ := game.DB.ActivityKeyList(ctx, c.ID, metaTaskKeyBase+skill, shipID); len(counts) != 0 {
		t.Errorf("subió de nivel y los conteos siguen: %v", counts)
	}
}
