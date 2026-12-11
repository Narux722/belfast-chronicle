//go:build !core

package entrypoint

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/game"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/gateway"
)

// clientTablesCommand is `belfast client-tables [--out file]`: what the
// server changes in the config tables the client also has, as JSON:
//
//	{"tables": what the table rules change (table_overrides.json, the event
//	           rotation; gamedata/clientdiff.go),
//	 "derived": what local features change in code (game/clienttables.go)}
//
// A client-side table patch is made from it. With --file it writes instead
// the file the local CDN serves to the client (game.ClientTablesFile), for
// the bundles local_cdn.json names: what the game reads at start.
func clientTablesCommand() *cobra.Command {
	var out, dump string
	var file bool
	cmd := &cobra.Command{
		Use:   "client-tables",
		Short: "Write what the server changes in the client's tables (JSON)",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if dump != "" {
				// --dump t1,t2: those tables whole, as the server reads them
				// (overlay, deleted runs, table rules and the active rotation),
				// {"<table>": {"<id>": row}}: what an outside tool
				// audits a rotation with
				result := map[string]map[uint32]json.RawMessage{}
				for _, name := range strings.Split(dump, ",") {
					rows, err := gamedata.Table[json.RawMessage](strings.TrimSpace(name))
					if err != nil {
						// a table the data dir lacks: told, and the rest go on
						fmt.Fprintln(os.Stderr, "client-tables --dump:", err)
						continue
					}
					result[strings.TrimSpace(name)] = rows
				}
				data, err := json.Marshal(result)
				if err != nil {
					fail(err)
				}
				if out == "" || out == "-" {
					os.Stdout.Write(append(data, '\n'))
					return
				}
				if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
					fail(err)
				}
				return
			}
			if file {
				if err := game.LoadGameData(); err != nil {
					fail(err)
				}
				bundles, rows, err := gateway.LocalCDNClient()
				if err != nil {
					fail(err)
				}
				data, err := game.ClientTablesFile(time.Now(), bundles, rows)
				if err != nil {
					fail(err)
				}
				if out == "" || out == "-" {
					os.Stdout.Write(data)
					return
				}
				if err := os.WriteFile(out, data, 0o644); err != nil {
					fail(err)
				}
				return
			}
			tables, err := gamedata.ClientDiff()
			if err != nil {
				fail(err)
			}
			if err := game.LoadGameData(); err != nil {
				fail(err)
			}
			result := map[string]any{"tables": tables, "derived": game.ClientDerived(time.Now())}
			data, err := json.MarshalIndent(result, "", "  ")
			if err != nil {
				fail(err)
			}
			if out == "" || out == "-" {
				os.Stdout.Write(append(data, '\n'))
				return
			}
			if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
				fail(err)
			}
		},
	}
	cmd.Flags().StringVar(&out, "out", "", "output file (default: standard output)")
	cmd.Flags().StringVar(&dump, "dump", "", "write these tables whole, as the server reads them (comma separated), instead of the differences")
	cmd.Flags().BoolVar(&file, "file", false, "write the file the local CDN serves to the client instead of the JSON")
	return cmd
}

func init() {
	commandsExt = append(commandsExt, func(*string) *cobra.Command { return clientTablesCommand() })
}
