package connection

import (
	"io"
	"sync/atomic"
	"testing"
	"time"
)

// TestMotor_Panico_CierraSoloAEseCliente: un pánico en el handler de un
// pedido (acá, uno a propósito y un puntero nulo) cierra la conexión de ese
// cliente y nada más: el servidor sigue atendiendo a los que entran después,
// y no queda contando un pedido en curso, que frenaría el apagado ordenado.
func TestMotor_Panico_CierraSoloAEseCliente(t *testing.T) {
	var pedidos, atendidos atomic.Int32
	var nulo *Client
	servidor, direccion, _ := servidorDePrueba(t, func(client *Client, id int, payload []byte) error {
		switch pedidos.Add(1) {
		case 1:
			panic("a propósito")
		case 2:
			_ = nulo.Port // un puntero nulo, como el error de un handler
		}
		atendidos.Add(1)
		return nil
	})
	cerrada := func(nombre string) {
		t.Helper()
		conn := pedir(t, direccion)
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Read(make([]byte, 16)); err != io.EOF {
			t.Fatalf("%s: la conexión del pedido que entró en pánico no se cerró (%v)", nombre, err)
		}
	}
	cerrada("pánico a propósito")
	cerrada("puntero nulo")
	// el servidor sigue: el tercero se atiende
	pedir(t, direccion)
	for i := 0; atendidos.Load() == 0; i++ {
		if i > 400 {
			t.Fatal("después de dos pánicos el servidor no atendió al cliente siguiente")
		}
		time.Sleep(5 * time.Millisecond)
	}
	for i := 0; servidor.handling.Load() != 0; i++ {
		if i > 400 {
			t.Fatalf("quedaron %d pedidos contados como en curso", servidor.handling.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
}
