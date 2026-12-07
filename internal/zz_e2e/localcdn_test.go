package e2e

// Local CDN for client mods (2026-11-30, internal/gateway/localcdn.go).
//
// Against a test server whose local_cdn.json is enabled: SC_10801 carries
// cdn_list = public_url, the hash list served by the local CDN has the
// override lines and everything else unchanged, and an override's
// /android/resource/<md5> is the local file. Environment: E2E_ADDR (game
// port), E2E_CDN (local CDN, http://127.0.0.1:<port>), E2E_CDN_PUBLIC (the
// public_url expected in cdn_list), E2E_CDN_OVERRIDES ("name=md5,...").

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
)

func TestLocalCDN(t *testing.T) {
	addr, cdnURL := os.Getenv("E2E_ADDR"), os.Getenv("E2E_CDN")
	if addr == "" || cdnURL == "" {
		t.Skip("E2E_ADDR / E2E_CDN not set")
	}
	rep := &fleetReport{t: t}
	c, err := Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	reply, _, err := c.Call(&protobuf.CS_10800{State: proto.Uint32(72), Platform: proto.String("0")}, 0)
	if err != nil {
		t.Fatal(err)
	}
	ver, _ := reply.(*protobuf.SC_10801)
	public := os.Getenv("E2E_CDN_PUBLIC")
	rep.check("Versión", "CS_10800 state 72", "cdn_list = "+public, fmt.Sprint(ver.GetCdnList()), len(ver.GetCdnList()) == 1 && ver.GetCdnList()[0] == public)
	var azhash string
	for _, v := range ver.GetVersion() {
		if strings.HasPrefix(v, "$azhash$") {
			azhash = v
		}
	}

	get := func(path string) ([]byte, int) {
		client := &http.Client{Timeout: 5 * time.Minute}
		resp, err := client.Get(cdnURL + path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return body, resp.StatusCode
	}
	list, status := get("/android/hash/" + azhash)
	lines := map[string]string{}
	for _, line := range strings.Split(string(list), "\n") {
		if name, rest, ok := strings.Cut(strings.TrimRight(line, "\r"), ","); ok {
			lines[name] = rest
		}
	}
	rep.check("Lista de hashes", "/android/hash/"+azhash, "200 y la lista completa", fmt.Sprintf("%d, %d líneas", status, len(lines)), status == 200 && len(lines) > 60000)
	for _, pair := range strings.Split(os.Getenv("E2E_CDN_OVERRIDES"), ",") {
		name, sum, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		rep.check("Línea de "+name, "lista servida", "md5 "+sum, lines[name], strings.HasSuffix(lines[name], ","+sum))
		body, status := get("/android/resource/" + sum)
		h := md5.Sum(body)
		rep.check("Paquete "+name, "/android/resource/"+sum, "200 y el mismo md5", fmt.Sprintf("%d, md5 %s", status, hex.EncodeToString(h[:])), status == 200 && hex.EncodeToString(h[:]) == sum)
	}
	other, status := get("/android/resource/" + strings.Split(lines["ammo"], ",")[1])
	rep.check("Otro paquete", "/android/resource/<md5 de ammo>", "200 desde el CDN oficial", fmt.Sprintf("%d, %d bytes", status, len(other)), status == 200 && len(other) > 0)
}
