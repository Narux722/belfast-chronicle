//go:build !core

package gateway

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ggmolly/belfast/internal/game"
)

// TestLocal_CDN_FolderOfTheRotation: with "rotations", the bundles of the
// running rotation's folder are served instead of those of the same name (an
// official one and one of the common added ones, which stays added), its
// rows go to the tables file, and another rotation serves its own without
// touching the configuration. A rotation without a folder leaves the common
// ones.
func TestLocal_CDN_FolderOfTheRotation(t *testing.T) {
	dir := t.TempDir()
	write := func(thePath, body string) string {
		thePath = filepath.Join(dir, filepath.FromSlash(thePath))
		if err := os.MkdirAll(filepath.Dir(thePath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(thePath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return thePath
	}
	adds := func(body string) string {
		s := md5.Sum([]byte(body))
		return hex.EncodeToString(s[:])
	}
	scripts := write("comun/scripts64", "patched scripts")
	page := write("comun/page_atlas", "the page of the last run")
	write("rot/r05/bundles/mainuibanner/temp1", "carousel of r05")
	write("rot/r05/bundles/ui/page_atlas", "the page of the r05 run")
	write("rot/r05/tables.json", `{"activity_banner": {"9001": {"id": 9001, "pic": "temp1"}, "1": {"time": "stop"}}}`)
	write("rot/r06/bundles/mainuibanner/temp1", "carousel of r06, longer")

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "$azhash$") {
			fmt.Fprint(w, "scripts64,10,aaaa\nmainuibanner/temp1,20,bbbb\nmainuibanner/temp2,30,cccc\n")
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	contents := []byte("belfast-tablas\t2\tstamp\n")
	var doneFor []string
	var doneWith []game.ClientRows
	original := serverTablesFile
	serverTablesFile = func(bundles []string, rows game.ClientRows) ([]byte, error) {
		doneFor = bundles
		doneWith = append(doneWith, rows)
		return contents, nil
	}
	rotationOriginal := runningRotation
	defer func() { serverTablesFile, runningRotation = original, rotationOriginal }()

	cfg := filepath.Join(dir, "local_cdn.json")
	// the rotations' folder, relative to the file's
	body := fmt.Sprintf(`{"enabled": true, "upstream": %q, "overrides": {"scripts64": %q, "ui/page_atlas": %q}, "added": ["ui/page_atlas"], "server_tables": "servidor/tablas", "rotations": "rot"}`,
		upstream.URL, scripts, page)
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_LOCAL_CDN", cfg)
	c := &localCDN{client: http.DefaultClient}
	theLoad := func(rotation string) {
		runningRotation = func() string { return rotation }
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := c.load(); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(c.serve))
	defer srv.Close()
	request := func(path string) string {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	list := func(temp1, page string) string {
		// the added ones go at the end, by name
		return fmt.Sprintf("scripts64,15,%s\nmainuibanner/temp1,%d,%s\nmainuibanner/temp2,30,cccc\nservidor/tablas,%d,%s\nui/page_atlas,%d,%s\n",
			adds("patched scripts"), len(temp1), adds(temp1), len(contents), adds(string(contents)), len(page), adds(page))
	}

	theLoad("r05")
	if got, want := request("/android/hash/$azhash$9$3$397$x"), list("carousel of r05", "the page of the r05 run"); got != want {
		t.Fatalf("the list with r05:\n%q\nexpected\n%q", got, want)
	}
	if got := request("/android/resource/" + adds("carousel of r05")); got != "carousel of r05" {
		t.Fatalf("r05's bundle by its md5: %q", got)
	}
	if len(doneWith) != 1 || string(doneWith[0]["activity_banner"]["9001"]["pic"]) != `"temp1"` || string(doneWith[0]["activity_banner"]["1"]["time"]) != `"stop"` {
		t.Fatalf("the tables file did not get r05's rows: %v", doneWith)
	}
	if strings.Join(doneFor, " ") != "mainuibanner/temp1 scripts64 ui/page_atlas" {
		t.Fatalf("bundles for the tables file: %v", doneFor)
	}
	// asking does not reread the files: the folder did not change
	c.mu.Lock()
	change := c.signature() != c.sig
	c.mu.Unlock()
	if change {
		t.Fatal("with the rotation's folder, each request would read the bundles again")
	}
	names, theRows, err := LocalCDNClient()
	if err != nil || strings.Join(names, " ") != "mainuibanner/temp1 scripts64 ui/page_atlas" || len(theRows["activity_banner"]) != 2 {
		t.Fatalf("LocalCDNClient: %v %v %v", names, theRows, err)
	}

	// another rotation: its bundles, the common page back and another tables file (without rows)
	theLoad("r06")
	if got, want := request("/android/hash/$azhash$9$3$397$x"), list("carousel of r06, longer", "the page of the last run"); got != want {
		t.Fatalf("the list with r06:\n%q\nexpected\n%q", got, want)
	}
	if len(doneWith) != 2 || len(doneWith[1]) != 0 {
		t.Fatalf("r06's tables file: made %d times, with %v", len(doneWith), doneWith)
	}

	// a rotation without a folder, and the official calendar: the common ones
	for _, rotation := range []string{"r07", ""} {
		theLoad(rotation)
		got := request("/android/hash/$azhash$9$3$397$x")
		want := fmt.Sprintf("scripts64,15,%s\nmainuibanner/temp1,20,bbbb\nmainuibanner/temp2,30,cccc\nservidor/tablas,%d,%s\nui/page_atlas,%d,%s\n",
			adds("patched scripts"), len(contents), adds(string(contents)), len("the page of the last run"), adds("the page of the last run"))
		if got != want {
			t.Fatalf("the list with rotation %q:\n%q\nexpected\n%q", rotation, got, want)
		}
	}

	// some rows that are not JSON: the load fails and says so
	write("rot/r05/tables.json", `{"activity_banner": `)
	runningRotation = func() string { return "r05" }
	c.mu.Lock()
	err = c.load()
	c.mu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "tables.json") {
		t.Fatalf("broken rows: %v", err)
	}
}
