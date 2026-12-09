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

// TestLocal_Pin_CDNLocal: with the local CDN running and on, the handler
// sends the frozen answer with cdn_list pointing to it; off, the answer as it
// was saved.
func TestLocal_Pin_CDNLocal(t *testing.T) {
	now := uint32(time.Now().Unix())
	dataPin(t, &PinFile{Pin: true, Replies: map[string]json.RawMessage{"72/0": answer(t, "android72", 1700000000)}, CapturedAt: map[string]int64{"72/0": int64(now)}}, false)
	g := &Gateway{Upstream: officialClosed(t)}
	send := func(t *testing.T) *protobuf.SC_10801 {
		t.Helper()
		client := &connection.Client{}
		if err := g.handleVersionCheck(client, request(72, "0")); err != nil {
			t.Fatal(err)
		}
		msgs := sentGateway(t, client)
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
	msg := send(t)
	if len(msg.GetCdnList()) != 1 || msg.GetCdnList()[0] != "http://127.0.0.1:9/cdn" {
		t.Fatalf("cdn_list %v", msg.GetCdnList())
	}
	// the rest is the frozen answer
	if msg.GetVersion()[0] != "$azhash$9$3$397$android72" {
		t.Fatalf("version %v", msg.GetVersion())
	}
	os.WriteFile(cfg, []byte(`{"enabled": false, "public_url": "http://127.0.0.1:9/cdn"}`), 0o644)
	// the file's signature changes with the size: it is reread
	if msg := send(t); msg.GetCdnList()[0] != "https://cdn.example.invalid" {
		t.Fatalf("off: cdn_list %v", msg.GetCdnList())
	}
}
