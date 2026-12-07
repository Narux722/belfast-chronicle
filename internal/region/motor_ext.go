package region

import (
	"sync/atomic"
	"time"
)

// Extension points of the region: what a build changes without touching its
// code, each one with the official behavior as its default.

// zoneOverride replaces the region's server clock while it holds a zone
// (default nil: the region's own clock). It is read on every request, so it
// can move while the server runs.
var zoneOverride atomic.Pointer[time.Location]
