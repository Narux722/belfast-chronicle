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
)

// TestLocal_CDN_Agregados: the bundles rescued from older official lists
// are appended to the main list
// ($azhash$) and served by their md5; the other lists (paintings, Live2D)
// don't get them, and an override already in the list is still replaced in
// place, not appended twice.
func TestLocal_CDN_Agregados(t *testing.T) {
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
