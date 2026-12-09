//go:build !core

package gamedata

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLocal_LocalCDNConfigPath: the installation's own file wins, the client
// pack's beside the data folder is used without it, and $BELFAST_LOCAL_CDN
// wins over both.
func TestLocal_LocalCDNConfigPath(t *testing.T) {
	root := t.TempDir()
	t.Setenv("BELFAST_DATA", filepath.Join(root, "data"))
	t.Setenv("BELFAST_LOCAL_CDN", "")
	own := filepath.Join(RegionDir(), "server", "local_cdn.json")
	pack := filepath.Join(root, "client-pack", "local_cdn.json")
	put := func(path string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if got := LocalCDNConfigPath(); got != own {
		t.Fatalf("with neither file: %s, %s expected", got, own)
	}
	put(pack)
	if got := LocalCDNConfigPath(); got != pack {
		t.Fatalf("with the client pack only: %s, %s expected", got, pack)
	}
	put(own)
	if got := LocalCDNConfigPath(); got != own {
		t.Fatalf("with both: %s, %s expected", got, own)
	}
	t.Setenv("BELFAST_LOCAL_CDN", filepath.Join(root, "other.json"))
	if got := LocalCDNConfigPath(); got != filepath.Join(root, "other.json") {
		t.Fatalf("with BELFAST_LOCAL_CDN: %s", got)
	}
}
