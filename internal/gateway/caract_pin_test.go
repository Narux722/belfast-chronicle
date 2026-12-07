//go:build !core

package gateway

// Versión congelada del cliente (gateway\version.go y
// pin.go): la respuesta de CS_10800 con y sin pin, y el CDN local encima.
// No usa la red: el "gateway oficial" es un puerto de 127.0.0.1 que cierra
// cada conexión, así un pedido que se reenvía falla enseguida.

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/protocol"
	"github.com/ggmolly/belfast/internal/region"
)

// oficialCerrado es una dirección de 127.0.0.1 que acepta y cierra: el
// reenvío al oficial falla sin esperar.
func oficialCerrado(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return ln.Addr().String()
}

// datosPin arma una carpeta de datos con server\version_pin.json (nil: sin
// archivo; roto: texto inválido) y la deja como BELFAST_DATA.
func datosPin(t *testing.T, pin *PinFile, roto bool) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "EN", "server"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_DATA", dir)
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	switch {
	case roto:
		os.WriteFile(PinPath(), []byte(`{"pin": tru`), 0o644)
	case pin != nil:
		if err := WritePin(*pin); err != nil {
			t.Fatal(err)
		}
	}
}

// respuesta es un SC_10801 guardado, con su marca de tiempo.
func respuesta(t *testing.T, hash string, timestamp uint32) json.RawMessage {
	t.Helper()
	raw, err := protojson.Marshal(&protobuf.SC_10801{
		GatewayIp:               proto.String("blhxusgate.yo-star.com"),
		GatewayPort:             proto.Uint32(80),
		IsTs:                    proto.Uint32(0),
		Url:                     proto.String("https://example.invalid"),
		Version:                 []string{"$azhash$9$3$397$" + hash, "$cvhash$1$0$0$x"},
		Timestamp:               proto.Uint32(timestamp),
		Monday_0OclockTimestamp: proto.Uint32(1606114800),
		CdnList:                 []string{"https://cdn.example.invalid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func pedido(state uint32, platform string) *protobuf.CS_10800 {
	return &protobuf.CS_10800{State: proto.Uint32(state), Platform: proto.String(platform)}
}

func TestCaract_Pin_Version(t *testing.T) {
	ahora := uint32(time.Now().Unix())
	viejo := uint32(1700000000) // lejos de la captura: no se toca
	pinFile := func(pin bool) *PinFile {
		return &PinFile{
			Pin: pin,
			Replies: map[string]json.RawMessage{
				"72/0": respuesta(t, "android72", ahora-100),
				"70/0": respuesta(t, "android70", viejo),
				"72/1": respuesta(t, "ios72", viejo),
			},
			CapturedAt: map[string]int64{"72/0": int64(ahora - 100), "70/0": int64(ahora), "72/1": int64(ahora)},
		}
	}
	reenvia := func(t *testing.T, g *Gateway, req *protobuf.CS_10800) {
		t.Helper()
		_, err := g.version(req)
		if err == nil || !strings.Contains(err.Error(), "upstream "+g.Upstream) {
			t.Fatalf("se esperaba el reenvío al oficial (que falla), error %v", err)
		}
	}
	hash := func(msg *protobuf.SC_10801) string { return msg.GetVersion()[0] }

	t.Run("sin_archivo", func(t *testing.T) {
		datosPin(t, nil, false)
		reenvia(t, &Gateway{Upstream: oficialCerrado(t)}, pedido(72, "0"))
	})
	t.Run("pin_false", func(t *testing.T) {
		datosPin(t, pinFile(false), false)
		reenvia(t, &Gateway{Upstream: oficialCerrado(t)}, pedido(72, "0"))
	})
	t.Run("roto", func(t *testing.T) {
		datosPin(t, nil, true)
		reenvia(t, &Gateway{Upstream: oficialCerrado(t)}, pedido(72, "0"))
	})
	t.Run("pin_clave_exacta", func(t *testing.T) {
		datosPin(t, pinFile(true), false)
		g := &Gateway{Upstream: oficialCerrado(t)}
		msg, err := g.version(pedido(72, "0"))
		if err != nil {
			t.Fatal(err)
		}
		if hash(msg) != "$azhash$9$3$397$android72" {
			t.Fatalf("respuesta %q", hash(msg))
		}
		// la marca de tiempo cerca de la captura es el reloj del servidor: la de ahora
		if d := int64(msg.GetTimestamp()) - time.Now().Unix(); d < -5 || d > 5 {
			t.Fatalf("timestamp %d, se esperaba el de ahora", msg.GetTimestamp())
		}
		if msg.GetMonday_0OclockTimestamp() != 1606114800 {
			t.Fatal("monday_0oclock_timestamp cambió")
		}
	})
	t.Run("pin_otro_state_misma_plataforma", func(t *testing.T) {
		datosPin(t, pinFile(true), false)
		msg, err := (&Gateway{Upstream: oficialCerrado(t)}).version(pedido(99, "0"))
		if err != nil {
			t.Fatal(err)
		}
		// la primera clave ordenada de la plataforma ("70/0"), con su marca vieja
		if hash(msg) != "$azhash$9$3$397$android70" || msg.GetTimestamp() != viejo {
			t.Fatalf("respuesta %q timestamp %d", hash(msg), msg.GetTimestamp())
		}
	})
	t.Run("pin_plataforma_sin_respuesta", func(t *testing.T) {
		datosPin(t, pinFile(true), false)
		reenvia(t, &Gateway{Upstream: oficialCerrado(t)}, pedido(72, "2"))
		file, _, err := ReadPin()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := file.Replies["72/2"]; ok {
			t.Fatal("se guardó una respuesta que no llegó")
		}
	})
}

// enviadosGateway decodifica lo que el cliente falso tiene para mandar (como
// enviados en internal\game\testmain_test.go).
func enviadosGateway(t *testing.T, client *connection.Client) []proto.Message {
	t.Helper()
	v := reflect.ValueOf(client).Elem()
	var raw []byte
	for _, campo := range []string{"writeBuffer", "pushBuffer", "trailBuffer"} {
		raw = append(raw, v.FieldByName(campo).Bytes()...)
	}
	var out []proto.Message
	for len(raw) > 0 {
		largo, err := protocol.FrameSize(raw)
		if err != nil || largo > len(raw) {
			t.Fatalf("marco inválido: %v", err)
		}
		frame := raw[:largo]
		raw = raw[largo:]
		msg := protocol.ServerMessage(protocol.ParseHeader(frame).ID).ProtoReflect().New().Interface()
		if err := proto.Unmarshal(frame[protocol.HeaderSize:], msg); err != nil {
			t.Fatal(err)
		}
		out = append(out, msg)
	}
	return out
}

// El handler manda la respuesta congelada; con el CDN local corriendo y
// encendido, la misma con cdn_list apuntando a él.
func TestCaract_Pin_HandlerYCDNLocal(t *testing.T) {
	ahora := uint32(time.Now().Unix())
	datosPin(t, &PinFile{Pin: true, Replies: map[string]json.RawMessage{"72/0": respuesta(t, "android72", 1700000000)}, CapturedAt: map[string]int64{"72/0": int64(ahora)}}, false)
	g := &Gateway{Upstream: oficialCerrado(t)}
	enviar := func(t *testing.T) *protobuf.SC_10801 {
		t.Helper()
		client := &connection.Client{}
		if err := g.handleVersionCheck(client, pedido(72, "0")); err != nil {
			t.Fatal(err)
		}
		msgs := enviadosGateway(t, client)
		if len(msgs) != 1 {
			t.Fatalf("%d mensajes", len(msgs))
		}
		return msgs[0].(*protobuf.SC_10801)
	}
	t.Run("cdn_local_parado", func(t *testing.T) {
		msg := enviar(t)
		if msg.GetVersion()[0] != "$azhash$9$3$397$android72" || len(msg.GetCdnList()) != 1 || msg.GetCdnList()[0] != "https://cdn.example.invalid" {
			t.Fatalf("respuesta %v", msg)
		}
		if g.androidState != 72 {
			t.Fatalf("androidState %d", g.androidState)
		}
	})
	t.Run("cdn_local_corriendo", func(t *testing.T) {
		cfg := filepath.Join(t.TempDir(), "local_cdn.json")
		os.WriteFile(cfg, []byte(`{"enabled": true, "listen": "127.0.0.1:1", "public_url": "http://127.0.0.1:9/cdn"}`), 0o644)
		t.Setenv("BELFAST_LOCAL_CDN", cfg)
		cdn.running.Store(true)
		t.Cleanup(func() { cdn.running.Store(false) })
		msg := enviar(t)
		if len(msg.GetCdnList()) != 1 || msg.GetCdnList()[0] != "http://127.0.0.1:9/cdn" {
			t.Fatalf("cdn_list %v", msg.GetCdnList())
		}
		// el resto es la respuesta congelada
		if msg.GetVersion()[0] != "$azhash$9$3$397$android72" {
			t.Fatalf("version %v", msg.GetVersion())
		}
		os.WriteFile(cfg, []byte(`{"enabled": false, "public_url": "http://127.0.0.1:9/cdn"}`), 0o644)
		// la firma del archivo cambia con el tamaño: se relee
		if msg := enviar(t); msg.GetCdnList()[0] != "https://cdn.example.invalid" {
			t.Fatalf("apagado: cdn_list %v", msg.GetCdnList())
		}
	})
}
