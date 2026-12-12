//go:build !core

package admin

import "github.com/ggmolly/belfast/internal/gateway"

// The back-office's art comes from the local CDN first: its mirror and the
// client files it is given have the bundles the official CDN doesn't.
func init() { assetExt = gateway.LocalAsset }
