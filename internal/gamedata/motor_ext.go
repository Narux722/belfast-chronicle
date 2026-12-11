package gamedata

import "path/filepath"

// Extension points of the game data: what a build adds without changing the
// loader, each one with the official behavior as its default.

// tableRulesExt are the rules a build applies to a table after its overlay
// (default: none, the client's rows as they are).
var tableRulesExt = func(name string) []Rule { return nil }

// serverFilePathExt is the file a piece of server content is read from
// (default: <region>/server/<name>).
var serverFilePathExt = func(name string) string { return filepath.Join(RegionDir(), "server", name) }
