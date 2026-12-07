package game

// Oráculos de economía: lo que el cliente suma él mismo al
// desarmar y al revertir equipo, y el costo de construir, contra el motor, en
// todas las filas. Las tres cuentas leen las mismas tablas que el motor; el
// oráculo comprueba que el motor las lea como el cliente (los campos que una
// fila +N hereda de su +0, el orden de las tablas de equipo).

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"testing"
)

// equipoCliente es Equipment.getConfigData del cliente
// (model/vo/equipment.lua): un campo se busca primero en
// equip_data_statistics y después en equip_data_template, y una fila que
// tiene base hereda de ella los campos que no trae (pg.base).
type equipoCliente struct {
	tablas [2]map[string]any
}

func nuevoEquipoCliente(t *testing.T) equipoCliente {
	t.Helper()
	return equipoCliente{[2]map[string]any{tablaCliente(t, "equip_data_statistics"), tablaCliente(t, "equip_data_template")}}
}

func (e equipoCliente) campo(id, nombre string) (any, bool) {
	for _, tabla := range e.tablas {
		for fila, vistos := id, 0; fila != "" && vistos < 4; vistos++ {
			row, ok := tabla[fila].(map[string]any)
			if !ok {
				break
			}
			if v, ok := row[nombre]; ok {
				return v, true
			}
			base, ok := row["base"].(float64)
			if !ok || base == 0 {
				break
			}
			fila = strconv.FormatFloat(base, 'f', -1, 64)
		}
	}
	return nil, false
}

func (e equipoCliente) entero(id, nombre string) uint32 {
	v, _ := e.campo(id, nombre)
	f, _ := v.(float64)
	return uint32(f)
}

// lista es un campo [[id, cantidad], ...] normalizado ("1".."n").
func (e equipoCliente) lista(id, nombre string) [][2]uint32 {
	v, _ := e.campo(id, nombre)
	m, _ := v.(map[string]any)
	var out [][2]uint32
	for i := 1; ; i++ {
		par, ok := m[strconv.Itoa(i)].(map[string]any)
		if !ok {
			return out
		}
		a, _ := par["1"].(float64)
		b, _ := par["2"].(float64)
		out = append(out, [2]uint32{uint32(a), uint32(b)})
	}
}

// TestOraculo_Economia_DesarmarEquipo: DestroyEquipmentsCommand suma por pieza
// destory_gold y destory_item de la ficha del cliente; equipReturns tiene que
// dar lo mismo en cada fila de equip_data_template.
func TestOraculo_Economia_DesarmarEquipo(t *testing.T) {
	cliente := nuevoEquipoCliente(t)
	ids := slices.Sorted(maps.Keys(cliente.tablas[1]))
	var fallas []string
	for _, id := range ids {
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil {
			continue
		}
		motor := equipReturns[uint32(n)]
		oro, items := cliente.entero(id, "destory_gold"), cliente.lista(id, "destory_item")
		if motor.Gold != oro || fmt.Sprint(motor.Items) != fmt.Sprint(items) {
			fallas = append(fallas, fmt.Sprintf("%s: motor %d %v, cliente %d %v", id, motor.Gold, motor.Items, oro, items))
		}
	}
	if len(fallas) > 0 {
		t.Errorf("%d de %d filas distintas; las primeras:\n%s", len(fallas), len(ids), primeras(fallas, 10))
	}
}

// TestOraculo_Economia_RevertirEquipo: Equipment.GetRevertRewardsStatic suma
// trans_use_gold y trans_use_item de cada nivel anterior (prev) hasta el +0;
// equipRevertReturns tiene que dar lo mismo para cada pieza con prev.
func TestOraculo_Economia_RevertirEquipo(t *testing.T) {
	cliente := nuevoEquipoCliente(t)
	var fallas []string
	revisadas := 0
	for _, id := range slices.Sorted(maps.Keys(cliente.tablas[1])) {
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil || cliente.entero(id, "prev") == 0 {
			continue
		}
		revisadas++
		oro, items := uint32(0), map[uint32]uint32{}
		for fila := id; cliente.entero(fila, "prev") != 0; {
			fila = strconv.FormatUint(uint64(cliente.entero(fila, "prev")), 10)
			oro += cliente.entero(fila, "trans_use_gold")
			for _, par := range cliente.lista(fila, "trans_use_item") {
				items[par[0]] += par[1]
			}
		}
		motorOro, motorItems := equipRevertReturns(uint32(n))
		if motorOro != oro || !maps.Equal(motorItems, items) {
			fallas = append(fallas, fmt.Sprintf("%s: motor %d %v, cliente %d %v", id, motorOro, motorItems, oro, items))
		}
	}
	if revisadas == 0 {
		t.Fatal("ninguna pieza con prev en la tabla del cliente")
	}
	if len(fallas) > 0 {
		t.Errorf("%d de %d piezas distintas; las primeras:\n%s", len(fallas), revisadas, primeras(fallas, 10))
	}
}

// TestOraculo_Economia_CostoDeConstruir: BuildShipCommand cobra use_gold de
// oro y number_1 de use_item por construcción (ship_data_create_material);
// el pool permanente y los de los banners de evento tienen que tener los
// mismos valores en cada fila del cliente.
func TestOraculo_Economia_CostoDeConstruir(t *testing.T) {
	cliente := tablaCliente(t, "ship_data_create_material")
	if len(cliente) == 0 {
		t.Fatal("tabla del cliente vacía")
	}
	for id, fila := range cliente {
		row, _ := fila.(map[string]any)
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil || row == nil {
			continue
		}
		// el pool permanente (1 a 3) o el de cada banner de evento que
		// construye en él (buildPoolAt)
		var pools []buildPool
		if pool, ok := buildPools[uint32(n)]; ok {
			pools = append(pools, pool)
		}
		for _, banner := range buildBanners[uint32(n)] {
			pools = append(pools, banner.pool)
		}
		for _, pray := range prayPools() { // el Wishing Well construye en 6 a 8 (prayBuildPool)
			if pray.CreateID == uint32(n) {
				pools = append(pools, prayMaterials()[uint32(n)])
				break
			}
		}
		if len(pools) == 0 {
			t.Logf("pool %s: ninguna actividad construye en él", id)
			continue
		}
		oro, item, cantidad := row["use_gold"].(float64), row["use_item"].(float64), row["number_1"].(float64)
		for _, pool := range pools {
			if pool.Gold != uint32(oro) || pool.Item != uint32(item) || pool.ItemCount != uint32(cantidad) {
				t.Errorf("pool %s: motor %d oro + %d×%d, cliente %v oro + %v×%v", id, pool.Gold, pool.ItemCount, pool.Item, oro, cantidad, item)
			}
		}
	}
}

// primeras junta las primeras n líneas de una lista de fallas.
func primeras(fallas []string, n int) string {
	out := ""
	for i, f := range fallas {
		if i == n {
			break
		}
		out += "  " + f + "\n"
	}
	return out
}
