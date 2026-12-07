package game

// Oráculos y pruebas del motor de los mapas de evento.

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// filasPorID re-indexa una tabla del cliente por el campo id de cada fila
// (las de arm64 vienen como lista).
func filasPorID(tabla map[string]any) map[uint32]map[string]any {
	filas := map[uint32]map[string]any{}
	for _, v := range tabla {
		if fila, ok := v.(map[string]any); ok {
			if id, ok := fila["id"].(float64); ok {
				filas[uint32(id)] = fila
			}
		}
	}
	return filas
}

func campoNumero(fila map[string]any, campo string) uint32 {
	if v, ok := fila[campo].(float64); ok {
		return uint32(v)
	}
	return 0
}

// TestOraculo_Eventos_BonoDelDia: chapterDailyBonus tiene que dar lo mismo
// que Chapter:GetRestDailyBonus y GetDailyBonusRate (model/vo/chapter.lua),
// calculados con la tabla del cliente: el mayor bonus_time de las
// expediciones del jefe menos las victorias de hoy (nunca negativo; 0 en War
// Archives), y el mayor bonus_rate, que con 0 el juego muestra como x5
// (GetDailyBonusIconName).
func TestOraculo_Eventos_BonoDelDia(t *testing.T) {
	expediciones := filasPorID(tablaCliente(t, "expedition_activity_template"))
	ids := make([]uint32, 0, len(chapterTemplates))
	for id := range chapterTemplates {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	conBono, casos := 0, 0
	var distintos []string
	for _, id := range ids {
		template := chapterTemplates[id]
		veces, tasa := uint32(0), uint32(0)
		for _, jefe := range template.bosses {
			if fila, ok := expediciones[jefe]; ok {
				veces, tasa = max(veces, campoNumero(fila, "bonus_time")), max(tasa, campoNumero(fila, "bonus_rate"))
			}
		}
		if isRemasterChapter(id) {
			veces = 0
		}
		if veces > 0 {
			conBono++
		}
		if tasa == 0 {
			tasa = 5
		}
		for _, hoy := range []uint32{0, 1, 2} {
			casos++
			resto := uint32(0)
			if veces > hoy {
				resto = veces - hoy
			}
			r, rate := chapterDailyBonus(template, hoy)
			if r != resto || (resto > 0 && rate != tasa) {
				distintos = append(distintos, fmt.Sprintf("capítulo %d, %d victorias hoy: motor %d x%d, cliente %d x%d", id, hoy, r, rate, resto, tasa))
			}
		}
	}
	if conBono == 0 {
		t.Fatal("ningún capítulo con bono en la tabla del cliente")
	}
	for i, d := range distintos {
		if i == 10 {
			t.Errorf("... y %d más", len(distintos)-10)
			break
		}
		t.Error(d)
	}
	t.Logf("%d capítulos con bono, %d casos", conBono, casos)
}

// TestMotor_Eventos_PTSinCliente: los eventos de las rotaciones cuyas
// expediciones no traen pt_drop_display en el cliente (los fuegos de 2024,
// entre otros, que el cliente podó) dan el PT de server/event_pt_drops.json,
// por actividad: solo las actividades que la fila del cliente no trae (la
// tabla del cliente manda en las que trae).
func TestMotor_Eventos_PTSinCliente(t *testing.T) {
	archivo := eventPTDropsWithoutClient()
	if len(archivo) < 42+66 {
		t.Fatalf("%d jefes en %s, al menos 42 de los eventos de las rotaciones y 66 de los fuegos de 2024 (las monedas de campaña comparten esas expediciones)", len(archivo), eventPTDropsFile)
	}
	cliente := filasPorID(tablaCliente(t, "expedition_activity_template"))
	actividades := func(id uint32) map[uint32]bool {
		acts := map[uint32]bool{}
		var entradas []any
		switch lista := cliente[id]["pt_drop_display"].(type) {
		case []any:
			entradas = lista
		case map[string]any:
			for _, v := range lista {
				entradas = append(entradas, v)
			}
		}
		for _, e := range entradas {
			switch e := e.(type) {
			case []any:
				if len(e) > 0 {
					if a, ok := e[0].(float64); ok {
						acts[uint32(a)] = true
					}
				}
			case map[string]any:
				if a, ok := e["1"].(float64); ok {
					acts[uint32(a)] = true
				}
			}
		}
		return acts
	}
	for id, entradas := range archivo {
		delCliente := actividades(id)
		for _, entrada := range entradas {
			if delCliente[entrada[0]] {
				t.Errorf("expedición %d: el cliente ya trae la actividad %d, el archivo no hace falta", id, entrada[0])
			}
			if !slices.ContainsFunc(eventPTTables()[id], func(e []uint32) bool { return slices.Equal(e, entrada) }) {
				t.Errorf("expedición %d: el motor paga %v, falta %v del archivo", id, eventPTTables()[id], entrada)
			}
		}
	}
	// el jefe de 3-1 trae en el cliente la confianza de Shinano [51021,
	// 707, 7] y paga además los 70 Festive Shooting Stars de 2024
	if got := fmt.Sprint(eventPTTables()[301000]); !strings.Contains(got, "[51021 707 7]") || !strings.Contains(got, "[5185 391 70]") {
		t.Errorf("3-1: el motor paga %s, se esperaban [51021 707 7] y [5185 391 70]", got)
	}
	if now := time.Now(); func() bool { _, open := openActivity(5185, now); return open }() {
		// la batalla los paga, también la Operación conjunta (Easy 20); por
		// campo: el texto de un mensaje de protobuf mete espacios al azar
		tiene := func(drops []*protobuf.DROPINFO, id, n uint32) bool {
			return slices.ContainsFunc(drops, func(d *protobuf.DROPINFO) bool {
				return d.GetType() == dropTypeResource && d.GetId() == id && (n == 0 || d.GetNumber() == n)
			})
		}
		if drops := eventPTTableDrops(301000, 1, now); !tiene(drops, 391, 70) {
			t.Errorf("3-1 con la página 5185 abierta: %v, faltan los 70 del recurso 391", drops)
		}
		if drops := eventPTBattleDrops(nil, 1789001, false, now); !tiene(drops, 391, 0) {
			t.Errorf("Operación conjunta Easy: %v, faltan las estrellas", drops)
		}
	} else {
		t.Log("la página 5185 está cerrada en los datos de prueba: sin el caso de los fuegos")
	}
	// r04 (la rotación de los datos de prueba): Heart-Linking Harmony SP3 da
	// 90 del recurso 407 mientras su página 5308 está abierta
	if _, open := openActivity(5308, time.Now()); open {
		drops := eventPTTableDrops(1802013, 1, time.Now())
		if len(drops) != 1 || drops[0].GetId() != 407 || drops[0].GetNumber() != 90 {
			t.Errorf("Harmony SP3: %v, se esperaban 90 del recurso 407", drops)
		}
	} else {
		t.Log("la página 5308 está cerrada en los datos de prueba: sin el caso de r04")
	}
}

// TestMotor_Eventos_PTSigueALaRotacion: cada drop de event_pt_drops.json lo
// paga una actividad de alguna rotación, y solo mientras corre: con la
// rotación activa de los datos de prueba están abiertas las suyas y cerradas
// las de las demás (al cambiar de rotación una moneda deja de caer y empieza
// la nueva; con el calendario oficial, vencidas, no cae ninguna).
func TestMotor_Eventos_PTSigueALaRotacion(t *testing.T) {
	raw, err := gamedata.ServerFile("event_rotation.json")
	if err != nil || raw == nil {
		t.Skip("sin event_rotation.json")
	}
	var rot struct {
		Active    string `json:"active"`
		Rotations []struct {
			ID     string `json:"id"`
			Events []struct {
				Activities []uint32 `json:"activities"`
			} `json:"events"`
		} `json:"rotations"`
	}
	if err := json.Unmarshal(raw, &rot); err != nil {
		t.Fatal(err)
	}
	deRotacion := map[uint32][]string{}
	for _, r := range rot.Rotations {
		for _, ev := range r.Events {
			for _, a := range ev.Activities {
				deRotacion[a] = append(deRotacion[a], r.ID)
			}
		}
	}
	now := time.Now()
	vistas := map[uint32]bool{}
	for _, entradas := range eventPTDropsWithoutClient() {
		for _, e := range entradas {
			a := e[0]
			if vistas[a] {
				continue
			}
			vistas[a] = true
			rs := deRotacion[a]
			if len(rs) == 0 {
				t.Errorf("actividad %d de event_pt_drops.json no está en ninguna rotación", a)
				continue
			}
			_, abierta := openActivity(a, now)
			if activa := slices.Contains(rs, rot.Active); abierta != activa {
				t.Errorf("actividad %d (rotaciones %v, activa %s): abierta %v", a, rs, rot.Active, abierta)
			}
		}
	}
}
