//go:build !core

package entrypoint

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// shopResetCommand is `belfast shop-reset [--commander N]`: forgets the packs
// a commander bought, so they are on sale again (asked for on 2026-11-30 to start each rotation's shop afresh):
// the
// real-money packs counted by game/shopscheme.go and the gem packs
// (shop_template gift_package / gift_package_act purchases). Stop the server
// first (it is the same database) and back the database up.
func shopResetCommand(dbPath *string) *cobra.Command {
	var commander uint32
	cmd := &cobra.Command{
		Use:   "shop-reset",
		Short: "Forget the packs bought (real-money and gem packs), to sell them again",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			shop, err := gamedata.Table[struct {
				Genre string `json:"genre"`
			}]("shop_template")
			if err != nil {
				fail(err)
			}
			var packs []uint32
			for id, row := range shop {
				if strings.HasPrefix(row.Genre, "gift_package") {
					packs = append(packs, id)
				}
			}
			store, err := db.Open(*dbPath)
			if err != nil {
				fail(err)
			}
			pay, gift, err := store.ResetShopPurchases(context.Background(), commander, packs)
			if err != nil {
				fail(err)
			}
			fmt.Printf("shop-reset: %d real-money pack counts and %d gem pack purchases forgotten (%s)\n", pay, gift, *dbPath)
		},
	}
	cmd.Flags().Uint32Var(&commander, "commander", 0, "only this commander (default: all)")
	return cmd
}

func init() { commandsExt = append(commandsExt, shopResetCommand) }
