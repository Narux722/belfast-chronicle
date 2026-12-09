//go:build !core

package gamedata

import (
	"os"
	"path/filepath"
)

// The local CDN's configuration file. An installation may keep its own in
// data/<region>/server/local_cdn.json. The client pack, cloned beside the
// data folder as client-pack/, brings one with paths relative to it, used
// when the installation has none. $BELFAST_LOCAL_CDN overrides both.

const localCDNFile = "local_cdn.json"

// ClientPackDir is where the client pack goes: beside the data folder.
func ClientPackDir() string {
	return filepath.Join(filepath.Dir(filepath.Clean(Dir())), "client-pack")
}

// LocalCDNConfigPath is the local CDN's configuration file to read: the
// installation's own when it has one, else the client pack's when it is
// there, else the installation's (missing: the local CDN stays off).
func LocalCDNConfigPath() string {
	if path := os.Getenv("BELFAST_LOCAL_CDN"); path != "" {
		return path
	}
	own := filepath.Join(RegionDir(), "server", localCDNFile)
	if _, err := os.Stat(own); err == nil {
		return own
	}
	pack := filepath.Join(ClientPackDir(), localCDNFile)
	if _, err := os.Stat(pack); err == nil {
		return pack
	}
	return own
}
