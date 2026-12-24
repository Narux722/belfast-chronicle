package gateway

// Frozen client version (gateway\version.go and pin.go): CS_10800's answer
// with and without pin. It does not use the network: the "official gateway"
// is a 127.0.0.1 port that closes each connection, so a forwarded request
// fails right away.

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

// officialClosed is a 127.0.0.1 address that accepts and closes: forwarding
// to the official one fails without waiting.
func officialClosed(t *testing.T) string {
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

// dataPin builds a data folder with server\version_pin.json (nil: no file;
// broken: invalid text) and leaves it as BELFAST_DATA.
func dataPin(t *testing.T, pin *PinFile, broken bool) {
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
	case broken:
		os.WriteFile(PinPath(), []byte(`{"pin": tru`), 0o644)
	case pin != nil:
		if err := WritePin(*pin); err != nil {
			t.Fatal(err)
		}
	}
}

// answer is a saved SC_10801, with its timestamp.
func answer(t *testing.T, hash string, timestamp uint32) json.RawMessage {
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

func request(state uint32, platform string) *protobuf.CS_10800 {
	return &protobuf.CS_10800{State: proto.Uint32(state), Platform: proto.String(platform)}
}

func TestCharacterization_Pin_Version(t *testing.T) {
	now := uint32(time.Now().Unix())
	old := uint32(1700000000) // far from the capture: not touched
	pinFile := func(pin bool) *PinFile {
		return &PinFile{
			Pin: pin,
			Replies: map[string]json.RawMessage{
				"72/0": answer(t, "android72", now-100),
				"70/0": answer(t, "android70", old),
				"72/1": answer(t, "ios72", old),
			},
			CapturedAt: map[string]int64{"72/0": int64(now - 100), "70/0": int64(now), "72/1": int64(now)},
		}
	}
	forwards := func(t *testing.T, g *Gateway, req *protobuf.CS_10800) {
		t.Helper()
		_, err := g.version(req)
		if err == nil || !strings.Contains(err.Error(), "upstream "+g.Upstream) {
			t.Fatalf("forwarding to the official one (which fails) was expected, error %v", err)
		}
	}
	hash := func(msg *protobuf.SC_10801) string { return msg.GetVersion()[0] }

	t.Run("without_file", func(t *testing.T) {
		dataPin(t, nil, false)
		forwards(t, &Gateway{Upstream: officialClosed(t)}, request(72, "0"))
	})
	t.Run("pin_false", func(t *testing.T) {
		dataPin(t, pinFile(false), false)
		forwards(t, &Gateway{Upstream: officialClosed(t)}, request(72, "0"))
	})
	// one that can't be read gives no version: the official one would update the game
	t.Run("broken", func(t *testing.T) {
		dataPin(t, nil, true)
		msg, err := (&Gateway{Upstream: officialClosed(t)}).version(request(72, "0"))
		if msg != nil || err == nil || strings.Contains(err.Error(), "upstream") {
			t.Errorf("with a pin file that can't be read: %v, %v", msg, err)
		}
	})
	t.Run("pin_exact_key", func(t *testing.T) {
		dataPin(t, pinFile(true), false)
		g := &Gateway{Upstream: officialClosed(t)}
		msg, err := g.version(request(72, "0"))
		if err != nil {
			t.Fatal(err)
		}
		if hash(msg) != "$azhash$9$3$397$android72" {
			t.Fatalf("answer %q", hash(msg))
		}
		// the timestamp near the capture is the server's clock: now's
		if d := int64(msg.GetTimestamp()) - time.Now().Unix(); d < -5 || d > 5 {
			t.Fatalf("timestamp %d, now's was expected", msg.GetTimestamp())
		}
		if msg.GetMonday_0OclockTimestamp() != 1606114800 {
			t.Fatal("monday_0oclock_timestamp changed")
		}
	})
	t.Run("pin_other_state_same_platform", func(t *testing.T) {
		dataPin(t, pinFile(true), false)
		msg, err := (&Gateway{Upstream: officialClosed(t)}).version(request(99, "0"))
		if err != nil {
			t.Fatal(err)
		}
		// the platform's first sorted key ("70/0"), with its old timestamp
		if hash(msg) != "$azhash$9$3$397$android70" || msg.GetTimestamp() != old {
			t.Fatalf("answer %q timestamp %d", hash(msg), msg.GetTimestamp())
		}
	})
	t.Run("pin_platform_without_answer", func(t *testing.T) {
		dataPin(t, pinFile(true), false)
		forwards(t, &Gateway{Upstream: officialClosed(t)}, request(72, "2"))
		file, _, err := ReadPin()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := file.Replies["72/2"]; ok {
			t.Fatal("an answer that did not arrive was saved")
		}
	})
}

// sentGateway decodes what the fake client has to send (like sentPackets in
// internal\game\testmain_test.go).
func sentGateway(t *testing.T, client *connection.Client) []proto.Message {
	t.Helper()
	v := reflect.ValueOf(client).Elem()
	var raw []byte
	for _, field := range []string{"writeBuffer", "pushBuffer", "trailBuffer"} {
		raw = append(raw, v.FieldByName(field).Bytes()...)
	}
	var out []proto.Message
	for len(raw) > 0 {
		long, err := protocol.FrameSize(raw)
		if err != nil || long > len(raw) {
			t.Fatalf("invalid frame: %v", err)
		}
		frame := raw[:long]
		raw = raw[long:]
		msg := protocol.ServerMessage(protocol.ParseHeader(frame).ID).ProtoReflect().New().Interface()
		if err := proto.Unmarshal(frame[protocol.HeaderSize:], msg); err != nil {
			t.Fatal(err)
		}
		out = append(out, msg)
	}
	return out
}

// The handler sends the frozen answer, as it was saved.
func TestCharacterization_Pin_Handler(t *testing.T) {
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
	t.Run("saved_answer", func(t *testing.T) {
		msg := send(t)
		if msg.GetVersion()[0] != "$azhash$9$3$397$android72" || len(msg.GetCdnList()) != 1 || msg.GetCdnList()[0] != "https://cdn.example.invalid" {
			t.Fatalf("answer %v", msg)
		}
		if g.androidState != 72 {
			t.Fatalf("androidState %d", g.androidState)
		}
	})
}
