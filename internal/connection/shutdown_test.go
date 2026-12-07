package connection

import (
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/consts"
	"github.com/ggmolly/belfast/internal/protocol"
)

// servidorDePrueba arranca un servidor en un puerto libre de 127.0.0.1 con
// ese despachador y devuelve su dirección y un canal con lo que devuelve Run.
func servidorDePrueba(t *testing.T, despachar Dispatcher) (*Server, string, <-chan error) {
	t.Helper()
	server := NewServer("127.0.0.1:0", despachar)
	fin := make(chan error, 1)
	go func() { fin <- server.Run() }()
	for i := 0; server.Addr() == nil; i++ {
		if i > 400 {
			t.Fatal("el servidor no empezó a escuchar")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return server, server.Addr().String(), fin
}

// pedir abre una conexión y manda un pedido vacío.
func pedir(t *testing.T, direccion string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", direccion)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.Write(protocol.AppendFrame(nil, 10022, 1, nil)); err != nil {
		t.Fatal(err)
	}
	return conn
}

// TestMotor_Apagado_EsperaElPedidoEnCurso: al apagar, el servidor deja de
// aceptar conexiones, espera a que termine el pedido que se está atendiendo,
// le avisa al cliente y lo cierra; Run vuelve sin error.
func TestMotor_Apagado_EsperaElPedidoEnCurso(t *testing.T) {
	empezo := make(chan struct{})
	var termino atomic.Bool
	server, direccion, fin := servidorDePrueba(t, func(client *Client, id int, payload []byte) error {
		close(empezo)
		time.Sleep(300 * time.Millisecond)
		termino.Store(true)
		return nil
	})
	conn := pedir(t, direccion)
	select {
	case <-empezo:
	case <-time.After(3 * time.Second):
		t.Fatal("el pedido no llegó al despachador")
	}

	if server.Shutdown(consts.DR_CONNECTION_TO_SERVER_LOST, 5*time.Second) {
		t.Fatal("el apagado dice que quedó un pedido sin terminar")
	}
	if !termino.Load() {
		t.Fatal("el apagado volvió antes de que terminara el pedido en curso")
	}
	select {
	case err := <-fin:
		if err != nil {
			t.Fatalf("Run devolvió %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run no volvió después del apagado")
	}
	// el cliente recibe el aviso de desconexión y después el cierre
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	recibido, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("leyendo lo que mandó el servidor: %v", err)
	}
	if len(recibido) < protocol.HeaderSize || protocol.ParseHeader(recibido).ID != 10999 {
		t.Fatalf("el cliente no recibió el aviso de desconexión (%d bytes)", len(recibido))
	}
	// y nadie más entra
	if otra, err := net.DialTimeout("tcp", direccion, time.Second); err == nil {
		otra.Close()
		t.Fatal("el servidor aceptó una conexión después del apagado")
	}
}

// TestMotor_Apagado_NoEsperaMasDelTope: un pedido que no termina no frena el
// apagado más que el tope que se le da, y el apagado lo dice.
func TestMotor_Apagado_NoEsperaMasDelTope(t *testing.T) {
	empezo := make(chan struct{})
	soltar := make(chan struct{})
	t.Cleanup(func() { close(soltar) })
	server, direccion, _ := servidorDePrueba(t, func(client *Client, id int, payload []byte) error {
		close(empezo)
		<-soltar
		return nil
	})
	pedir(t, direccion)
	select {
	case <-empezo:
	case <-time.After(3 * time.Second):
		t.Fatal("el pedido no llegó al despachador")
	}
	antes := time.Now()
	if !server.Shutdown(consts.DR_CONNECTION_TO_SERVER_LOST, 150*time.Millisecond) {
		t.Fatal("el apagado no avisó que quedó un pedido sin terminar")
	}
	if tardo := time.Since(antes); tardo > 2*time.Second {
		t.Fatalf("el apagado tardó %s con un tope de 150 ms", tardo)
	}
}

// TestMotor_Apagado_SinNadie: sin conexiones ni pedidos, el apagado es inmediato.
func TestMotor_Apagado_SinNadie(t *testing.T) {
	server, _, fin := servidorDePrueba(t, func(client *Client, id int, payload []byte) error { return nil })
	antes := time.Now()
	if server.Shutdown(consts.DR_CONNECTION_TO_SERVER_LOST, 5*time.Second) {
		t.Fatal("quedó un pedido sin terminar sin que hubiera ninguno")
	}
	if tardo := time.Since(antes); tardo > time.Second {
		t.Fatalf("el apagado sin nadie tardó %s", tardo)
	}
	select {
	case err := <-fin:
		if err != nil {
			t.Fatalf("Run devolvió %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run no volvió")
	}
}
