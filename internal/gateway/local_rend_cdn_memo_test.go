//go:build !core

package gateway

// What the local CDN keeps between requests and between starts, and what
// makes it drop each thing.

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func rendSum(content string) string {
	sum := md5.Sum([]byte(content))
	return hex.EncodeToString(sum[:])
}

// rendConfig writes a local CDN config with those overrides (name -> file)
// and points the package at it.
func rendConfig(t *testing.T, dir string, overrides map[string]string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"enabled": true, "upstream": "http://127.0.0.1:9", "overrides": overrides})
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "local_cdn.json")
	if err := os.WriteFile(cfg, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_LOCAL_CDN", cfg)
	return cfg
}

// TestRend_CDN_VeUnOverrideNuevo: the requests don't compare every override
// file with the loaded ones each time, and still see what changes. A change
// of the config is seen by the next request; a bundle rewritten under the
// same config, once cdnRecheck has passed since the files were last compared.
func TestRend_CDN_VeUnOverrideNuevo(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	scripts := write("scripts64", "patched scripts")
	screen := write("screen", "a rescued screen")
	rendConfig(t, dir, map[string]string{"scripts64": scripts})

	clock := time.Now()
	c := &localCDN{clock: func() time.Time { return clock }}
	served := func(name string) string {
		_, overrides, _, _, _ := c.snapshot()
		if o, ok := overrides[name]; ok {
			return o.md5
		}
		return ""
	}
	if got := served("scripts64"); got != rendSum("patched scripts") {
		t.Fatalf("first request: %q", got)
	}

	// the config names another bundle: the very next request serves it
	rendConfig(t, dir, map[string]string{"scripts64": scripts, "ui/screen": screen})
	if got := served("ui/screen"); got != rendSum("a rescued screen") {
		t.Fatalf("a bundle the config just named: %q", got)
	}

	// a bundle is rewritten and the config is not: seen when the files are
	// compared again, cdnRecheck after the last time
	write("scripts64", "patched scripts, built again")
	clock = clock.Add(cdnRecheck)
	if got := served("scripts64"); got != rendSum("patched scripts, built again") {
		t.Fatalf("a bundle rewritten %s ago still has its previous md5: %q", cdnRecheck, got)
	}
	if got := served("ui/screen"); got != rendSum("a rescued screen") {
		t.Fatalf("the other bundle after the reload: %q", got)
	}

	// a config that stops being valid keeps what was served, and is not read
	// again at every request
	if err := os.WriteFile(filepath.Join(dir, "local_cdn.json"), []byte(`{"enabled": true, "overrides": {}, "added": ["ui/x"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := served("scripts64"); got != rendSum("patched scripts, built again") {
		t.Fatalf("after a config with an error: %q", got)
	}
	c.mu.Lock()
	settled := c.signature() == c.sig
	c.mu.Unlock()
	if !settled {
		t.Fatal("a config with an error would be loaded again at every request")
	}
}

// TestRend_CDN_MD5CambiaConElArchivo: the md5 of a bundle is kept between
// starts for the size and the modification time it was hashed with, and only
// for those. A bundle with other content and another time gets its new md5
// though its size is the same; one modified a moment ago is not kept at all,
// so a second change within the clock's tick is seen too; and a sums file
// that is missing or damaged only costs the hashing.
func TestRend_CDN_MD5CambiaConElArchivo(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "scripts64")
	write := func(content string, modified time.Time) {
		t.Helper()
		if err := os.WriteFile(bundle, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(bundle, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	rendConfig(t, dir, map[string]string{"scripts64": bundle})
	// a start of the server: a local CDN that knows nothing but the files
	start := func() string {
		t.Helper()
		c := &localCDN{}
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := c.load(); err != nil {
			t.Fatal(err)
		}
		return c.overrides["scripts64"].md5
	}
	kept := func() string {
		raw, _ := os.ReadFile(filepath.Join(dir, cdnSumsFile))
		return string(raw)
	}
	hour := time.Now().Add(-time.Hour).Truncate(time.Second)

	write("content one", hour)
	if got := start(); got != rendSum("content one") {
		t.Fatalf("first start: %q", got)
	}
	if !strings.Contains(kept(), rendSum("content one")) {
		t.Fatalf("the sum of a settled bundle is not kept: %s", kept())
	}

	// the kept sum is what a start uses: the same size and the same time are
	// the same file, as they are for the change check between requests
	write("content two", hour)
	if got := start(); got != rendSum("content one") {
		t.Fatalf("same size and time: hashed again (%q), so nothing is kept", got)
	}

	// the same size, other content, another time: the new md5
	write("content two", hour.Add(time.Minute))
	if got := start(); got != rendSum("content two") {
		t.Fatalf("same size, another time: %q", got)
	}

	// modified a moment ago: its sum is not kept, so a change that leaves
	// the size and the time as they were is seen
	now := time.Now()
	write("content six", now)
	if got := start(); got != rendSum("content six") {
		t.Fatalf("a bundle just written: %q", got)
	}
	if strings.Contains(kept(), rendSum("content six")) {
		t.Fatalf("the sum of a bundle modified a moment ago was kept: %s", kept())
	}
	write("content ten", now)
	if got := start(); got != rendSum("content ten") {
		t.Fatalf("changed again within the same moment: %q", got)
	}

	// without the sums file, or with one that is not what was written,
	// everything is hashed
	write("content one", hour)
	for _, damage := range []func() error{
		func() error { return os.Remove(filepath.Join(dir, cdnSumsFile)) },
		func() error { return os.WriteFile(filepath.Join(dir, cdnSumsFile), []byte("{not json"), 0o644) },
		func() error {
			// the bundle's own size and time, and something that is not an md5
			entry, _ := json.Marshal(map[string]any{"files": map[string]keptSum{bundle: {Size: 11, Time: hour.UnixNano(), MD5: "zz"}}})
			return os.WriteFile(filepath.Join(dir, cdnSumsFile), entry, 0o644)
		},
	} {
		if err := damage(); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if got := start(); got != rendSum("content one") {
			t.Fatalf("with the sums file missing or damaged: %q", got)
		}
	}
	if !strings.Contains(kept(), rendSum("content one")) {
		t.Fatalf("the sums file was not written again: %s", kept())
	}
}
