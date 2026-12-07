//go:build !core

package entrypoint

import "github.com/ggmolly/belfast/internal/gateway"

// The local CDN for the client mods starts with the server (gateway/local_cdn.go).
func init() { serveExt = gateway.StartLocalCDN }
