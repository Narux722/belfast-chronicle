package entrypoint

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gateway"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/region"
)

// levels groups the findings by level, to see how many there are of each.
func levels(foundList []finding) map[string][]string {
	out := map[string][]string{}
	for _, h := range foundList {
		out[h.level] = append(out[h.level], h.text)
	}
	return out
}

func anyContains(texts []string, part string) bool {
	for _, t := range texts {
		if strings.Contains(t, part) {
			return true
		}
	}
	return false
}

// fakeAdb answers each adb command with what it was given; what it does not
// know, with an error.
func fakeAdb(replies map[string]string) adbRunner {
	return func(args ...string) (string, error) {
		key := strings.Join(args, " ")
		for part, output := range replies {
			if strings.Contains(key, part) {
				return output, nil
			}
		}
		return "", errors.New("no such file")
	}
}

// TestEngine_Doctor_Device: the doctor says whether the device's hosts sends
// the official gateways elsewhere, whether the game is installed and whether
// its resources are those of the frozen version.
func TestEngine_Doctor_Device(t *testing.T) {
	const pkg = "com.YoStarEN.AzurLane"
	ok := map[string]string{
		"echo ok":                "ok",
		"/system/etc/hosts":      "127.0.0.1 localhost\n10.0.2.2  blhxusgate.yo-star.com\n10.0.2.2\tBLHXUSPROXY.yo-star.com # backup\n",
		"dumpsys package " + pkg: "  versionCode=93023 minSdk=24\n  versionName=9.3.23\n",
		"files/version.txt":      "9.3.397\n",
		"dumpsys account":        "Accounts: 0\n",
	}
	with := func(changes map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range ok {
			out[k] = v
		}
		for k, v := range changes {
			if v == "<fails>" {
				delete(out, k)
			} else {
				out[k] = v
			}
		}
		return out
	}

	h := levels(checkDevice(fakeAdb(ok), "EN", pkg, "9.3.397"))
	if len(h[levelFix]) != 0 || len(h[levelOK]) != 4 {
		t.Fatalf("everything in place: %v", h)
	}

	h = levels(checkDevice(fakeAdb(with(map[string]string{"/system/etc/hosts": "127.0.0.1 localhost\n# 10.0.2.2 blhxusgate.yo-star.com\n"})), "EN", pkg, "9.3.397"))
	if !anyContains(h[levelFix], "DO NOT open the game") || !anyContains(h[levelFix], "backup gateway blhxusproxy.yo-star.com") {
		t.Fatalf("without a redirect (the commented line does not count): %v", h)
	}

	h = levels(checkDevice(fakeAdb(with(map[string]string{"/system/etc/hosts": "10.0.2.2 blhxusgate.yo-star.com\n"})), "EN", pkg, "9.3.397"))
	if anyContains(h[levelFix], "DO NOT open") || !anyContains(h[levelFix], "backup gateway") {
		t.Fatalf("only the first gateway redirected: %v", h)
	}

	h = levels(checkDevice(fakeAdb(with(map[string]string{"files/version.txt": "9.3.400\n"})), "EN", pkg, "9.3.397"))
	if !anyContains(h[levelFix], "assets are at 9.3.400 and the pin holds 9.3.397") {
		t.Fatalf("resources of another version: %v", h)
	}

	h = levels(checkDevice(fakeAdb(with(map[string]string{"dumpsys package " + pkg: "Unable to find package\n"})), "EN", pkg, "9.3.397"))
	if !anyContains(h[levelFix], "is not installed") {
		t.Fatalf("game not installed: %v", h)
	}

	h = levels(checkDevice(fakeAdb(with(map[string]string{"dumpsys account": "Accounts: 2\n"})), "EN", pkg, "9.3.397"))
	if !anyContains(h[levelNote], "2 account(s)") || len(h[levelFix]) != 0 {
		t.Fatalf("with accounts on the device: %v", h)
	}

	h = levels(checkDevice(fakeAdb(with(map[string]string{"echo ok": "<fails>"})), "EN", pkg, "9.3.397"))
	if len(h[levelFix]) != 0 || !anyContains(h[levelNote], "doesn't answer") {
		t.Fatalf("device off: %v", h)
	}

	// a region without a known package: the hosts is checked and --package is asked for
	h = levels(checkDevice(fakeAdb(with(map[string]string{"/system/etc/hosts": "10.0.2.2 blhxjploginapi.azurlane.jp\n"})), "JP", "", "9.3.397"))
	if len(h[levelFix]) != 0 || !anyContains(h[levelOK], "blhxjploginapi.azurlane.jp to 10.0.2.2") || !anyContains(h[levelNote], "--package") {
		t.Fatalf("region without a known package: %v", h)
	}
}

// TestEngine_Doctor_Server: the doctor says whether the data folder is
// missing, whether the database is healthy, whether the client version is
// frozen and whether the port is free, taken by a server or taken by
// something else.
func TestEngine_Doctor_Server(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BELFAST_DATA", filepath.Join(dir, "data"))
	if err := region.Set("EN"); err != nil {
		t.Fatal(err)
	}
	if h := levels(checkData()); !anyContains(h[levelFix], "has no ShareCfg") {
		t.Fatalf("without a data folder: %v", h)
	}
	for _, sub := range []string{"ShareCfg", "server"} {
		if err := os.MkdirAll(filepath.Join(dir, "data", "EN", sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if h := levels(checkData()); len(h[levelOK]) != 1 || len(h[levelFix]) != 0 {
		t.Fatalf("with a data folder: %v", h)
	}

	base := filepath.Join(dir, "belfast.db")
	if h := levels(checkDatabase(base)); len(h[levelNote]) != 1 || len(h[levelFix]) != 0 {
		t.Fatalf("without a database yet: %v", h)
	}
	store, err := db.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if h := levels(checkDatabase(base)); !anyContains(h[levelOK], fmt.Sprintf("at schema %d", db.SchemaVersion())) {
		t.Fatalf("healthy database: %v", h)
	}
	if err := os.WriteFile(base, []byte("this is not a database, it is text taking its place"), 0o644); err != nil {
		t.Fatal(err)
	}
	if h := levels(checkDatabase(base)); len(h[levelFix]) != 1 {
		t.Fatalf("damaged database: %v", h)
	}

	// the pin
	if h, v := checkPin(); len(levels(h)[levelFix]) != 1 || v != "" {
		t.Fatalf("without any saved version: %v %q", h, v)
	}
	answer, err := protojson.Marshal(&protobuf.SC_10801{
		GatewayIp: proto.String("gate.example"), GatewayPort: proto.Uint32(80), IsTs: proto.Uint32(0), Url: proto.String("https://example.invalid"),
		Version: []string{"$azhash$9$3$397$abc", "$cvhash$1$x"}, Timestamp: proto.Uint32(1), Monday_0OclockTimestamp: proto.Uint32(1),
	})
	if err != nil {
		t.Fatal(err)
	}
	pin := gateway.PinFile{Pin: false, Replies: map[string]json.RawMessage{"72/0": answer}}
	if err := gateway.WritePin(pin); err != nil {
		t.Fatal(err)
	}
	if h, v := checkPin(); !anyContains(levels(h)[levelFix], "pin is off (it holds 9.3.397)") || v != "" {
		t.Fatalf("pin off: %v %q", h, v)
	}
	pin.Pin = true
	if err := gateway.WritePin(pin); err != nil {
		t.Fatal(err)
	}
	if h, v := checkPin(); len(levels(h)[levelFix]) != 0 || v != "9.3.397" {
		t.Fatalf("pin on: %v %q", h, v)
	}

	// the port
	listens := func(answerText string) string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				buf := make([]byte, 256)
				c.Read(buf)
				fmt.Fprint(c, answerText)
				c.Close()
			}
		}()
		return ln.Addr().String()
	}
	free := listens("")
	// it is closed to have an address where nobody listens
	if h := levels(checkListen(listens(string(gateway.ProbeResponse)))); !anyContains(h[levelOK], "a server answers") {
		t.Fatalf("a server answering: %v", h)
	}
	if h := levels(checkListen(listens("HTTP/1.1 200 OK\r\n\r\nhola"))); !anyContains(h[levelFix], "something else listens") {
		t.Fatalf("something else on the port: %v", h)
	}
	_ = free
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := ln.Addr().String()
	ln.Close()
	if h := levels(checkListen(nobody)); !anyContains(h[levelOK], "nothing listens") {
		t.Fatalf("free port: %v", h)
	}
}

// TestEngine_Doctor_Hosts: from a hosts file comes where a name goes:
// without counting what is commented, with several names per line and
// ignoring case.
func TestEngine_Doctor_Hosts(t *testing.T) {
	const hosts = "# 1.1.1.1 commented.example\n127.0.0.1 localhost other.example # note\n10.0.2.2\tGate.Example\n\n"
	cases := map[string]string{"localhost": "127.0.0.1", "other.example": "127.0.0.1", "gate.example": "10.0.2.2", "commented.example": "", "note": "", "127.0.0.1": ""}
	for name, want := range cases {
		if got := hostTarget(hosts, name); got != want {
			t.Fatalf("%s: %q, va %q", name, got, want)
		}
	}
}
