//go:build !core

package entrypoint

import (
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/ggmolly/belfast/internal/gateway"
	"github.com/ggmolly/belfast/internal/protobuf"
)

// versionCommand is `belfast version [pin|unpin]`: the client version pin
// (gateway/pin.go) in the region's server/version_pin.json. Restart the
// server after changing it.
func versionCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Show, pin or unpin the client version (server/version_pin.json)",
		Long: `While pinned, the server answers the client's version check with the stored
reply instead of the official gateway's: the client stops downloading updates.`,
		Args: cobra.NoArgs,
		Run:  func(cmd *cobra.Command, args []string) { showPin() },
	}
	var state uint
	pin := &cobra.Command{
		Use:   "pin",
		Short: "Store the official gateway's current version and pin it",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			msg, key, err := gateway.FetchOfficial(uint32(state))
			if err != nil {
				fail(err)
			}
			if err := gateway.StoreReply(key, msg, true); err != nil {
				fail(err)
			}
			fmt.Printf("pinned %s at %s. Restart the server.\n", key, gateway.VersionSummary(msg))
		},
	}
	pin.Flags().UintVar(&state, "state", uint(gateway.CapturedState), "CS_10800.state to ask with")
	cmd.AddCommand(pin, &cobra.Command{
		Use:   "unpin",
		Short: "Relay the version check to the official gateway again (the client updates)",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			file, ok, err := gateway.ReadPin()
			if err != nil {
				fail(err)
			}
			if !ok {
				fmt.Println("not pinned (no file)")
				return
			}
			file.Pin = false
			if err := gateway.WritePin(file); err != nil {
				fail(err)
			}
			fmt.Println("unpinned: the client updates at its next login. Restart the server.")
		},
	})
	// official (2026-12-04): what the official gateway offers now, without
	// storing or pinning it. Its asset lists ("$azhash$9$3$400$…" without
	// "$azhash$") name a new version's bundles, which can then be fetched on the
	// PC with the game untouched.
	var officialState uint
	official := &cobra.Command{
		Use:   "official",
		Short: "Show the official gateway's current version (stores nothing)",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			msg, _, err := gateway.FetchOfficial(uint32(officialState))
			if err != nil {
				fail(err)
			}
			fmt.Printf("official: %s\n", gateway.VersionSummary(msg))
			for _, v := range msg.GetVersion() {
				fmt.Println("  " + v)
			}
		},
	}
	official.Flags().UintVar(&officialState, "state", uint(gateway.CapturedState), "CS_10800.state to ask with")
	cmd.AddCommand(official)
	return cmd
}

func showPin() {
	file, ok, err := gateway.ReadPin()
	if err != nil {
		fail(err)
	}
	if !ok {
		fmt.Printf("%s: none, the version check is relayed to the official gateway\n", gateway.PinPath())
		return
	}
	state := "NOT pinned (relayed)"
	if file.Pin {
		state = "pinned"
	}
	fmt.Printf("%s: %s\n", gateway.PinPath(), state)
	keys := make([]string, 0, len(file.Replies))
	for key := range file.Replies {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		msg := &protobuf.SC_10801{}
		if err := protojson.Unmarshal(file.Replies[key], msg); err != nil {
			fmt.Printf("  %s: unreadable (%v)\n", key, err)
			continue
		}
		at := time.Unix(file.CapturedAt[key], 0).Format(time.DateTime)
		fmt.Printf("  %s: %s (captured %s)\n", key, gateway.VersionSummary(msg), at)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func init() {
	commandsExt = append(commandsExt, func(*string) *cobra.Command { return versionCommand() })
}
