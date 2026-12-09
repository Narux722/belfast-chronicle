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
	"flag"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/game"
)

// TestMain turns the INFO lines off while benchmarks run: the local CDN logs
// one for each bundle it serves, and here it serves thousands. What a
// benchmark measures is the request, not the console.
func TestMain(m *testing.M) {
	flag.Parse()
	if bench := flag.Lookup("test.bench"); bench != nil && bench.Value.String() != "" && os.Getenv("LOG_LEVEL") == "" {
		os.Setenv("LOG_LEVEL", "warn")
	}
	os.Exit(m.Run())
}

// rendCDN builds a local CDN with n override bundles of size bytes each (all
// of them appended to the main list, as the rescued screens are) and returns
// it with the md5 of the first one. With tables it also lists the file of the
// server's table changes, as an installation with a patched client does.
// The bundles are an hour old, as the ones of an installation are when its
// server starts.
func perfCDN(b *testing.B, n, size int, tables bool) (*localCDN, string) {
	b.Helper()
	dir := b.TempDir()
	old := time.Now().Add(-time.Hour)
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
		if err := os.Chtimes(path, old, old); err != nil {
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
	config := map[string]any{"enabled": true, "upstream": "http://127.0.0.1:9", "overrides": overrides, "added": added}
	if tables {
		config["server_tables"] = "servidor/tablas"
		original := serverTablesFile
		serverTablesFile = func([]string, game.ClientRows) ([]byte, error) { return []byte("rows"), nil }
		b.Cleanup(func() { serverTablesFile = original })
	}
	raw, err := json.Marshal(config)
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

// BenchmarkPerf_CDN_Signature: the signature over the config and 1 000 override
// files (the change check).
func BenchmarkPerf_CDN_Signature(b *testing.B) {
	c, _ := perfCDN(b, 1000, 64, false)
	for b.Loop() {
		c.mu.Lock()
		c.signature()
		c.mu.Unlock()
	}
}

// BenchmarkPerf_CDN_Bundle: one 1 MB override bundle served by its md5.
func BenchmarkPerf_CDN_Bundle(b *testing.B) {
	c, sum := perfCDN(b, 1, 1<<20, false)
	for b.Loop() {
		w := httptest.NewRecorder()
		c.serve(w, httptest.NewRequest("GET", "/android/resource/"+sum, nil))
		if w.Code != 200 || w.Body.Len() != 1<<20 {
			b.Fatalf("status %d, %d bytes", w.Code, w.Body.Len())
		}
	}
}

// BenchmarkPerf_CDN_Request: one small bundle served by its md5 out of 1 000
// overrides, with the server tables file listed: what every request pays
// before the bundle itself.
func BenchmarkPerf_CDN_Request(b *testing.B) {
	c, sum := perfCDN(b, 1000, 64, true)
	for b.Loop() {
		w := httptest.NewRecorder()
		c.serve(w, httptest.NewRequest("GET", "/android/resource/"+sum, nil))
		if w.Code != 200 || w.Body.Len() != 64 {
			b.Fatalf("status %d, %d bytes", w.Code, w.Body.Len())
		}
	}
}

// BenchmarkPerf_CDN_Requests16: the same request 16 times at once, as a client
// downloading its bundles does; the time is the one of the 16.
func BenchmarkPerf_CDN_Requests16(b *testing.B) {
	c, sum := perfCDN(b, 1000, 64, true)
	for b.Loop() {
		var wg sync.WaitGroup
		for range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				w := httptest.NewRecorder()
				c.serve(w, httptest.NewRequest("GET", "/android/resource/"+sum, nil))
				if w.Code != 200 || w.Body.Len() != 64 {
					b.Errorf("status %d, %d bytes", w.Code, w.Body.Len())
				}
			}()
		}
		wg.Wait()
	}
}

// BenchmarkPerf_CDN_Load: the config and 200 override bundles of 256 KB
// read by a local CDN that starts, with the files as a previous start left
// them.
func BenchmarkPerf_CDN_Load(b *testing.B) {
	perfCDN(b, 200, 256<<10, false)
	for b.Loop() {
		c := &localCDN{}
		c.mu.Lock()
		err := c.load()
		c.mu.Unlock()
		if err != nil {
			b.Fatal(err)
		}
	}
}
