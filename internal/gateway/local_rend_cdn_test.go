//go:build !core

package gateway

// Benchmarks of the local CDN: the baseline that later changes are measured
// against. Run alone:
//
//	go test ./internal/gateway/ -run '^$' -bench Rend -benchmem -count 6

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// rendCDN builds a local CDN with n override bundles of size bytes each (all
// of them appended to the main list, as the rescued screens are) and returns
// it with the md5 of the first one.
func rendCDN(b *testing.B, n, size int) (*localCDN, string) {
	b.Helper()
	dir := b.TempDir()
	overrides := map[string]string{}
	added := []string{}
	first := ""
	body := make([]byte, size)
	for i := range n {
		body[0] = byte(i)
		body[1] = byte(i >> 8)
		path := filepath.Join(dir, fmt.Sprintf("bundle%d", i))
		if err := os.WriteFile(path, body, 0o644); err != nil {
			b.Fatal(err)
		}
		name := fmt.Sprintf("ui/rend%d", i)
		overrides[name] = path
		added = append(added, name)
		if i == 0 {
			sum := md5.Sum(body)
			first = hex.EncodeToString(sum[:])
		}
	}
	raw, err := json.Marshal(map[string]any{"enabled": true, "upstream": "http://127.0.0.1:9", "overrides": overrides, "added": added})
	if err != nil {
		b.Fatal(err)
	}
	cfg := filepath.Join(dir, "local_cdn.json")
	if err := os.WriteFile(cfg, raw, 0o644); err != nil {
		b.Fatal(err)
	}
	b.Setenv("BELFAST_LOCAL_CDN", cfg)
	c := &localCDN{}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.load(); err != nil {
		b.Fatal(err)
	}
	return c, first
}

// BenchmarkRend_CDN_Firma: the signature over the config and 1 000 override
// files (the change check).
func BenchmarkRend_CDN_Firma(b *testing.B) {
	c, _ := rendCDN(b, 1000, 64)
	for b.Loop() {
		c.mu.Lock()
		c.signature()
		c.mu.Unlock()
	}
}

// BenchmarkRend_CDN_Paquete: one 1 MB override bundle served by its md5.
func BenchmarkRend_CDN_Paquete(b *testing.B) {
	c, sum := rendCDN(b, 1, 1<<20)
	for b.Loop() {
		w := httptest.NewRecorder()
		c.serve(w, httptest.NewRequest("GET", "/android/resource/"+sum, nil))
		if w.Code != 200 || w.Body.Len() != 1<<20 {
			b.Fatalf("status %d, %d bytes", w.Code, w.Body.Len())
		}
	}
}
