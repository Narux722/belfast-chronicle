package admin

import "github.com/ggmolly/belfast/internal/game"

// Extension points of the panel: what a build adds without changing its
// code, each one with the official behavior as its default.

// rivalRowExt is the exercise view's row for a rival that has no commander
// to read one from (default: none, every rival is a commander).
var rivalRowExt = func(server *Server, rival game.ExerciseRival) (exerciseRival, bool) {
	return exerciseRival{}, false
}

// assetExt is a file of the game's resource server ("resource/<md5>",
// "hash/<version>") at hand without asking the official one (default: none).
// The official server doesn't have the bundles that come inside the game's
// package, most icons since the client 9.4.
var assetExt = func(file string) ([]byte, bool) { return nil, false }
