package entrypoint

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/luatable"
)

// luaTableCommand converts one of the client's configuration tables (a Lua
// file of a client dump, as AzurLaneTools/AzurLaneLuaScripts publishes them)
// into the JSON the server's data uses, to add a table the data lacks or to
// compare a row with the client's.
func luaTableCommand(*string) *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:     "lua-table <file.lua> <table>",
		Short:   "Convert a client configuration table from Lua to the server's JSON",
		Example: "  belfast lua-table sharecfg/pay_data_display.lua pay_data_display --out pay_data_display.json",
		Args:    cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			src, err := os.ReadFile(args[0])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			rows, err := luatable.Rows(string(src), args[1])
			if err == nil && len(rows) == 0 {
				err = fmt.Errorf("no row of %s in %s (rows read: pg.base.%s[id] = {...})", args[1], args[0], args[1])
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			data, err := luatable.JSON(rows)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if out == "" {
				os.Stdout.Write(append(data, '\n'))
				return
			}
			if err := os.WriteFile(out, data, 0o644); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "%d rows of %s -> %s\n", len(rows), args[1], out)
		},
	}
	cmd.Flags().StringVarP(&out, "out", "o", "", "the JSON file to write (default: standard output)")
	return cmd
}
