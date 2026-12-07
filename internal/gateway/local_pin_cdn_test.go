//go:build !core

package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// TestLocal_Pin_CDNLocal: con el CDN local corriendo y encendido, el handler
// manda la respuesta congelada con cdn_list apuntando a él; apagado, la
// respuesta tal como se guardó.
func TestLocal_Pin_CDNLocal(t *testing.T) {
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
}
