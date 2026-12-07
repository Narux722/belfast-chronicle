package game

// Oráculo del precio de la tienda: ShoppingCommand del
// cliente (controller/command/shop/shoppingcommand.lua) calcula el precio que
// se descuenta él mismo:
//
//	precio = resource_num × cantidad
//	Tienda general: precio = math.ceil(descuento / 100 × precio)
//	con discount en su discount_time: precio = precio × ((100 − discount) / 100)
//
// en números de Lua (double). El motor lo calcula en enteros. Con los datos de
// hoy dan lo mismo; el oráculo recorre cada fila con los descuentos de la
// Tienda general que existen en los datos y de 1 a 20 unidades, así una tabla
// nueva con un descuento que redondee distinto lo hace fallar.

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"
)

// precioCliente es la cuenta de ShoppingCommand en double; ok es false si
// el resultado no es entero (el cliente se quedaría con un precio con
// decimales que el motor no puede igualar).
func precioCliente(resourceNum, cantidad float64, calle bool, descuentoCalle float64, descuentoFila float64) (float64, bool) {
	precio := resourceNum * cantidad
	if calle {
		precio = math.Ceil(descuentoCalle / 100 * precio)
	}
	if descuentoFila != 0 {
		precio = precio * ((100 - descuentoFila) / 100)
	}
	return precio, precio == math.Trunc(precio)
}

// descuentosDeLaCalle son los descuentos que la Tienda general usa en los
// datos: el surtido base y las actividades de tipo 27, más 100 (sin
// descuento).
func descuentosDeLaCalle() []uint32 {
	ds := []uint32{100}
	add := func(d uint32) {
		if !slices.Contains(ds, d) {
			ds = append(ds, d)
		}
	}
	for _, g := range shopStreetGoods {
		add(g[1])
	}
	for _, config := range activityConfigs {
		if config.Type != activityTypeStreetGoods {
			continue
		}
		var rows [][]uint32
		if json.Unmarshal(config.ConfigData, &rows) == nil {
			for _, row := range rows {
				if len(row) >= 2 {
					add(row[1])
				}
			}
		}
	}
	slices.Sort(ds)
	return ds
}

// TestOraculo_Tiendas_Precio: el precio del motor es el del cliente en cada
// fila de shop_template (con su descuento dentro de discount_time) y, en la
// Tienda general, con cada descuento de los datos.
func TestOraculo_Tiendas_Precio(t *testing.T) {
	cliente := tablaCliente(t, "shop_template")
	calle := descuentosDeLaCalle()
	t.Logf("descuentos de la Tienda general en los datos: %v", calle)
	casos := 0
	var fallas []string
	for id, fila := range cliente {
		row, _ := fila.(map[string]any)
		n, err := strconv.ParseUint(id, 10, 32)
		if err != nil || row == nil {
			continue
		}
		goods, ok := shopTemplate[uint32(n)]
		if !ok {
			fallas = append(fallas, fmt.Sprintf("%s: no está en el motor", id))
			continue
		}
		resourceNum, _ := row["resource_num"].(float64)
		if resourceNum < 0 {
			continue // los precios que el cliente calcula por nivel (petróleo, mejoras)
		}
		descuentoFila, _ := row["discount"].(float64)
		// un momento dentro de discount_time, si la fila tiene descuento
		now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		if descuentoFila != 0 && !goods.discountTime.Always && !goods.discountTime.Start.IsZero() {
			now = goods.discountTime.Start.Add(time.Minute)
		}
		if descuentoFila != 0 && !goods.discountTime.Open(now) {
			descuentoFila = 0 // fuera de su ventana, el cliente tampoco lo aplica
		}
		esCalle := row["genre"] == genreShoppingStreet
		descuentos := []uint32{100}
		if esCalle {
			descuentos = calle
		}
		for _, d := range descuentos {
			for cantidad := uint32(1); cantidad <= 20; cantidad++ {
				casos++
				esperado, entero := precioCliente(resourceNum, float64(cantidad), esCalle, float64(d), descuentoFila)
				motor, ok := goods.price(cantidad, d, now)
				if !ok || !entero || float64(motor) != esperado {
					fallas = append(fallas, fmt.Sprintf("%s ×%d (calle %d %%, fila %v %%): motor %d, cliente %v", id, cantidad, d, descuentoFila, motor, esperado))
					break
				}
			}
		}
	}
	slices.Sort(fallas)
	if len(fallas) > 0 {
		t.Errorf("%d diferencias en %d casos; las primeras:\n%s", len(fallas), casos, primeras(fallas, 10))
	}
	t.Logf("%d casos", casos)
}

// TestOraculo_Tiendas_RedondeoDeLaCalle: el descuento de la Tienda general
// redondea como el cliente, math.ceil(descuento / 100 × precio) en double, con
// cualquier descuento de 1 a 100 y precios de 1 a 3000 (no solo los de los
// datos de hoy). En double algunas cuentas dan apenas más que el entero
// (55 % de 100 da 55,00000000000001): el cliente cobra 56 y el motor tiene
// que cobrar lo mismo.
func TestOraculo_Tiendas_RedondeoDeLaCalle(t *testing.T) {
	goods := shopGoods{shopConfig: shopConfig{Genre: genreShoppingStreet}}
	var fallas []string
	for d := uint32(1); d <= 100; d++ {
		for p := int64(1); p <= 3000; p++ {
			goods.ResourceNum = p
			motor, _ := goods.price(1, d, time.Time{})
			if cliente := math.Ceil(float64(d) / 100 * float64(p)); float64(motor) != cliente {
				fallas = append(fallas, fmt.Sprintf("%d %% de %d: motor %d, cliente %v", d, p, motor, cliente))
			}
		}
	}
	if len(fallas) > 0 {
		t.Errorf("%d diferencias; las primeras:\n%s", len(fallas), primeras(fallas, 10))
	}
}
