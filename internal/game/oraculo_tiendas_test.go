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
	"math"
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

