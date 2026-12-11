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
	"time"

	"github.com/ggmolly/belfast/internal/game"
	"github.com/ggmolly/belfast/internal/region"
)

// TestLocal_CDN_Added: the bundles rescued from older official lists
// are appended to the main list
// ($azhash$) and served by their md5; the other lists (paintings, Live2D)
// don't get them, and an override already in the list is still replaced in
// place, not appended twice.
func TestLocal_CDN_Added(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) (string, string) {
		path := filepath.Join(dir, strings.ReplaceAll(name, "/", "_"))
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := md5.Sum([]byte(body))
		return path, hex.EncodeToString(sum[:])
	}
	scripts, scriptsMD5 := write("scripts64", "patched scripts")
	screen, screenMD5 := write("ui/anttffscenariopage", "rescued screen")
	deps, depsMD5 := write("dependencies", "merged map")

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "$azhash$"):
			fmt.Fprint(w, "scripts64,10,aaaa\r\ndependencies,20,bbbb\r\nui/other,30,cccc")
		case strings.Contains(r.URL.Path, "$paintinghash$"):
			fmt.Fprint(w, "painting/x,10,dddd\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	cfg := filepath.Join(dir, "local_cdn.json")
	body := fmt.Sprintf(`{"enabled": true, "upstream": %q, "overrides": {"scripts64": %q, "ui/anttffscenariopage": %q, "dependencies": %q}, "added": ["ui/anttffscenariopage"]}`,
		upstream.URL, scripts, screen, deps)
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_LOCAL_CDN", cfg)
	c := &localCDN{client: http.DefaultClient}
	c.mu.Lock()
	if err := c.load(); err != nil {
		t.Fatal(err)
	}
	c.mu.Unlock()
	srv := httptest.NewServer(http.HandlerFunc(c.serve))
	defer srv.Close()

	get := func(path string) string {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}

	main := get("/android/hash/$azhash$9$3$397$x")
	want := fmt.Sprintf("scripts64,15,%s\r\ndependencies,10,%s\r\nui/other,30,cccc\r\nui/anttffscenariopage,14,%s\r\n", scriptsMD5, depsMD5, screenMD5)
	if main != want {
		t.Fatalf("main list:\n%q\nwant\n%q", main, want)
	}
	if got := get("/android/hash/$paintinghash$674$x"); got != "painting/x,10,dddd\n" {
		t.Fatalf("painting list changed: %q", got)
	}
	if got := get("/android/resource/" + screenMD5); got != "rescued screen" {
		t.Fatalf("rescued bundle: %q", got)
	}

	// an added bundle the list already names is replaced in place, once
	out, changed, appended := patchHashList([]byte("ui/anttffscenariopage,1,zz\n"), c.overrides, c.added)
	if string(out) != fmt.Sprintf("ui/anttffscenariopage,14,%s\n", screenMD5) || changed != 1 || appended != 0 {
		t.Fatalf("named already: %q %d %d", out, changed, appended)
	}

	// an "added" name without its override file is a config error
	os.WriteFile(cfg, []byte(`{"enabled": true, "overrides": {}, "added": ["ui/x"]}`), 0o644)
	c.mu.Lock()
	err := c.load()
	c.mu.Unlock()
	if err == nil {
		t.Fatal("added without override: no error")
	}
}

// TestLocal_CDN_TablesOfTheServer: with "server_tables" the file the server
// makes of its table changes is listed in the main list like an added bundle
// and served by its md5; it is made for the overrides' names, once (a reload
// of the same overrides keeps it), and without the key nothing is listed.
func TestLocal_CDN_TablesOfTheServer(t *testing.T) {
	dir := t.TempDir()
	banner := filepath.Join(dir, "banner")
	if err := os.WriteFile(banner, []byte("a banner background"), 0o644); err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/hash/") {
			fmt.Fprint(w, "ui/other,30,cccc\n")
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	content := []byte("belfast-tablas\t2\tstamp\nT\tgameset\t{\"max_gold\":{\"key_value\":1}}\n")
	sum := md5.Sum(content)
	contentMD5 := hex.EncodeToString(sum[:])
	made := 0
	var madeFor []string
	original := serverTablesFile
	serverTablesFile = func(bundles []string, _ game.ClientRows) ([]byte, error) {
		made++
		madeFor = bundles
		return content, nil
	}
	defer func() { serverTablesFile = original }()

	cfg := filepath.Join(dir, "local_cdn.json")
	write := func(tables string) {
		body := fmt.Sprintf(`{"enabled": true, "upstream": %q, "overrides": {"loadingbg/bg_build_rot_5401": %q}, "added": ["loadingbg/bg_build_rot_5401"]%s}`,
			upstream.URL, banner, tables)
		if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`, "server_tables": "servidor/tablas"`)
	t.Setenv("BELFAST_LOCAL_CDN", cfg)
	c := &localCDN{client: http.DefaultClient}
	load := func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := c.load(); err != nil {
			t.Fatal(err)
		}
	}
	load()
	srv := httptest.NewServer(http.HandlerFunc(c.serve))
	defer srv.Close()
	get := func(path string) string {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}

	bannerSum := md5.Sum([]byte("a banner background"))
	want := fmt.Sprintf("ui/other,30,cccc\nloadingbg/bg_build_rot_5401,19,%s\nservidor/tablas,%d,%s\n", hex.EncodeToString(bannerSum[:]), len(content), contentMD5)
	if got := get("/android/hash/$azhash$9$3$397$x"); got != want {
		t.Fatalf("main list:\n%q\nwant\n%q", got, want)
	}
	if got := get("/android/hash/$paintinghash$674$x"); got != "ui/other,30,cccc\n" {
		t.Fatalf("another list got the file: %q", got)
	}
	if got := get("/android/resource/" + contentMD5); got != string(content) {
		t.Fatalf("the file by its md5: %q", got)
	}
	if made != 1 || len(madeFor) != 1 || madeFor[0] != "loadingbg/bg_build_rot_5401" {
		t.Fatalf("made %d times, for %v", made, madeFor)
	}
	// listing the file must not look like a change of the files on disk: the
	// overrides would be read and hashed again at every request
	c.mu.Lock()
	changed := c.signature() != c.sig
	c.mu.Unlock()
	if changed {
		t.Fatal("with the file listed, every request would reload the overrides")
	}
	load() // the same overrides: the same file
	if made != 1 {
		t.Fatalf("made again on a reload of the same overrides (%d times)", made)
	}

	write("")
	load()
	if got := get("/android/hash/$azhash$9$3$397$x"); strings.Contains(got, "servidor/tablas") {
		t.Fatalf("listed without server_tables: %q", got)
	}
	if got := get("/android/resource/" + contentMD5); got == string(content) {
		t.Fatal("served without server_tables")
	}
}

// TestLocal_CDN_TablesEachServerDay: what the server derives for the game is
// the day's (the open activities, their rate_tip and PT), so the server
// tables file is made again on a new server day (or after "$ day"), and only
// then.
func TestLocal_CDN_TablesEachServerDay(t *testing.T) {
	dir := t.TempDir()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/hash/") {
			fmt.Fprint(w, "ui/other,30,cccc\n")
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()
	made := 0
	original := serverTablesFile
	serverTablesFile = func(bundles []string, _ game.ClientRows) ([]byte, error) {
		made++
		return []byte(fmt.Sprintf("belfast-tablas\t2\tday%d\n", made)), nil
	}
	defer func() { serverTablesFile = original }()
	cfg := filepath.Join(dir, "local_cdn.json")
	body := fmt.Sprintf(`{"enabled": true, "upstream": %q, "server_tables": "servidor/tablas"}`, upstream.URL)
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_LOCAL_CDN", cfg)
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, region.Zone())
	c := &localCDN{client: http.DefaultClient, clock: func() time.Time { return now }}
	c.mu.Lock()
	if err := c.load(); err != nil {
		t.Fatal(err)
	}
	c.mu.Unlock()
	list := func() {
		c.snapshot()
	}
	list()
	now = now.Add(time.Hour)
	list()
	if made != 1 {
		t.Fatalf("made %d times within one day", made)
	}
	now = now.Add(24 * time.Hour)
	list()
	if made != 2 {
		t.Fatalf("made %d times after a new day, 2 expected", made)
	}
}
