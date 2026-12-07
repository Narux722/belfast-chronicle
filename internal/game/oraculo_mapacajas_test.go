package game

// Oráculos y pruebas de las casillas de munición y las cajas del mapa.

import (
	"slices"
	"strconv"
	"testing"
)

// listaLua es una tabla Lua normalizada (mapa "1", "2"... o lista) en orden.
func listaLua(v any) []any {
	switch lista := v.(type) {
	case []any:
		return lista
	case map[string]any:
		var out []any
		for i := 1; ; i++ {
			e, ok := lista[strconv.Itoa(i)]
			if !ok {
				return out
			}
			out = append(out, e)
		}
	}
	return nil
}

// casillasDeTipo son las casillas de grids del cliente con ese tipo (4.º valor).
func casillasDeTipo(fila map[string]any, tipo float64) map[[2]uint32]bool {
	casillas := map[[2]uint32]bool{}
	for _, grid := range listaLua(fila["grids"]) {
		g := listaLua(grid)
		if len(g) == 4 && g[3] == tipo {
			casillas[[2]uint32{uint32(g[0].(float64)), uint32(g[1].(float64))}] = true
		}
	}
	return casillas
}

// TestOraculo_Mapa_CajasPorOleada: al salir, cada etapa pone box_refresh[1]
// cajas (o las casillas que tenga) en sus casillas de caja de grids (tipo
// 2), nunca en otra; la caja es de la lista de la casilla (box_list) o de la
// etapa (random_box_list) y de un tipo que el motor abre. Una oleada
// posterior pone las suyas (6-1: box_refresh 0, 0, 1, 0, 1). Cuál de la
// lista sale no tiene fuente oficial: lo dice el punto de extensión, que acá
// pone la prueba (la primera que el motor abre).
func TestOraculo_Mapa_CajasPorOleada(t *testing.T) {
	oficial(t)
	conVariable(t, &mapBoxExt, func(cellList, stageList []uint32) uint32 {
		list := cellList
		if len(list) == 0 {
			list = stageList
		}
		for _, id := range list {
			if box, ok := chapterBoxes()[id]; ok && slices.Contains([]uint32{boxDrop, boxStrategy, boxSupply}, box.Type) {
				return id
			}
		}
		return 0
	})
	cajasPorOleada(t)
}

// cajasPorOleada es el cuerpo de TestOraculo_Mapa_CajasPorOleada.
func cajasPorOleada(t *testing.T) {
	t.Helper()
	capitulos := tablaCliente(t, "chapter_template")
	revisadas := 0
	for _, id := range clavesNumericas(capitulos) {
		template := chapterTemplates[uint32(id)]
		if template == nil {
			continue
		}
		fila := capitulos[strconv.Itoa(id)].(map[string]any)
		cajas := casillasDeTipo(fila, gridBox)
		porOleada := 0
		if n, ok := elementoLua(fila["box_refresh"], 1); ok {
			porOleada = int(n)
		}
		listaEtapa := map[uint32]bool{}
		for _, v := range listaLua(fila["random_box_list"]) {
			listaEtapa[uint32(v.(float64))] = true
		}
		listaCasilla := map[[2]uint32]map[uint32]bool{}
		for _, e := range listaLua(fila["box_list"]) {
			partes := listaLua(e)
			casilla := [2]uint32{uint32(partes[0].(float64)), uint32(partes[1].(float64))}
			listaCasilla[casilla] = map[uint32]bool{}
			for _, v := range listaLua(partes[2]) {
				listaCasilla[casilla][uint32(v.(float64))] = true
			}
		}
		puestas := 0
		for _, cell := range newChapter(template, sortieFleets{}, 0).GetCellList() {
			if cell.GetItemType() != attachBox {
				continue
			}
			puestas++
			casilla := [2]uint32{cell.GetPos().GetRow(), cell.GetPos().GetColumn()}
			if !cajas[casilla] {
				t.Errorf("%d: caja en %v, que no es tipo 2", id, casilla)
			}
			lista := listaEtapa
			if l, ok := listaCasilla[casilla]; ok {
				lista = l
			}
			if !lista[cell.GetItemId()] {
				t.Errorf("%d: la caja %d de %v no está en su lista", id, cell.GetItemId(), casilla)
			}
			if tipo := chapterBoxes()[cell.GetItemId()].Type; tipo != boxDrop && tipo != boxStrategy && tipo != boxSupply {
				t.Errorf("%d: caja %d de tipo %d, que el motor no abre", id, cell.GetItemId(), tipo)
			}
		}
		if want := min(porOleada, len(cajas)); puestas != want {
			t.Errorf("%d: %d cajas al salir, box_refresh[1] %d con %d casillas", id, puestas, porOleada, len(cajas))
		}
		if puestas > 0 {
			revisadas++
		}
	}
	if revisadas < 30 {
		t.Errorf("solo %d etapas con cajas al salir", revisadas)
	}
	session := &chapterSession{template: chapterTemplates[601]}
	session.info = newChapter(session.template, sortieFleets{}, 0)
	cuenta := func() int {
		n := 0
		for _, cell := range session.info.GetCellList() {
			if cell.GetItemType() == attachBox {
				n++
			}
		}
		return n
	}
	if cuenta() != 0 {
		t.Errorf("6-1 con cajas en la primera oleada (box_refresh[1] = 0)")
	}
	if got := len(session.spawnBoxes(2)); got != 1 || cuenta() != 1 {
		t.Errorf("6-1, tercera oleada: %d cajas (box_refresh[3] = 1)", got)
	}
}

