package admin

import "github.com/ggmolly/belfast/internal/game"

// Extension points of the panel: what a build adds without changing its
// code, each one with the official behavior as its default.

// rivalRowExt is the exercise view's row for a rival that has no commander
// to read one from (default: none, every rival is a commander).
var rivalRowExt = func(server *Server, rival game.ExerciseRival) (exerciseRival, bool) {
	return exerciseRival{}, false
}
