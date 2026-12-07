//go:build !core

package entrypoint

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/game"
)

// metaDedupeCommand is `belfast meta-dedupe [--commander N] [--apply]`: the
// commander's META ships held several times merged into one, the others
// turned into their crystals (game/metamerge.go). Without --apply it only
// reports. Stop the server first and back the database up.
func metaDedupeCommand(dbPath *string) *cobra.Command {
	var commander uint32
	var apply bool
	cmd := &cobra.Command{
		Use:   "meta-dedupe",
		Short: "Merge a commander's duplicate META ships into one (the rest become crystals)",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if err := game.LoadGameData(); err != nil {
				fail(err)
			}
			store, err := db.Open(*dbPath)
			if err != nil {
				fail(err)
			}
			report, err := game.MergeMetaDuplicates(context.Background(), store, commander, apply)
			if err != nil {
				fail(err)
			}
			mode := "simulación (sin --apply no se cambia nada)"
			if apply {
				mode = "aplicado"
			}
			fmt.Printf("meta-dedupe, comandante %d, %s (%s):\n", commander, mode, *dbPath)
			for _, line := range report {
				fmt.Println("  " + line)
			}
		},
	}
	cmd.Flags().Uint32Var(&commander, "commander", 1, "commander id")
	cmd.Flags().BoolVar(&apply, "apply", false, "write the changes (default: report only)")
	return cmd
}

func init() { commandsExt = append(commandsExt, metaDedupeCommand) }
