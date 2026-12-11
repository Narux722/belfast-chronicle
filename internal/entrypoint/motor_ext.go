package entrypoint

import (
	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/db"
)

// Extension points of the command line and the server's start: what a build
// adds without changing its code, each one with the official behavior as its
// default.

// startupExt runs before every command, once the region is set: it gets the
// command and the error so far and returns the one the command starts with
// (default: nothing more).
var startupExt = func(cmd *cobra.Command, err error) error { return err }

// commandsExt are the subcommands a build adds to belfast (default: none).
var commandsExt []func(dbPath *string) *cobra.Command

// databaseOpenedExt checks the database the server opened before anything
// is served; an error stops the start (default: nothing to check).
var databaseOpenedExt = func(queries *db.Queries) error { return nil }

// serveExt runs once the gateway is registered, before the game server
// (default: nothing).
var serveExt = func() {}

// exitExt runs right before the server exits (default: nothing).
var exitExt = func() {}
