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
	"github.com/ggmolly/belfast/internal/logger"
)

// eventsCommand is `belfast events [list|show|check|use|official]`: it reads and
// switches the event rotation (gamedata/rotation.go) in the region's
// server/event_rotation.json. The server reads the rotation at startup:
// restart it, then log in again, after switching.
func eventsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "events",
		Short: "List and switch the event rotation (server/event_rotation.json)",
		Long: `The event rotation replaces the official event calendar: the active
rotation's events are open from the day it is activated and never end by
themselves. Restart the server, and log in again, after switching.`,
		Args: cobra.NoArgs,
		Run:  func(cmd *cobra.Command, args []string) { listRotations() },
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List the rotations, the active one marked",
		Args:  cobra.NoArgs,
		Run:   func(cmd *cobra.Command, args []string) { listRotations() },
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "show [rotation id]",
		Short: "Show a rotation's events (the active one by default)",
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			id := ""
			if len(args) == 1 {
				id = args[0]
			}
			showRotation(id)
		},
	})
	var restart bool
	use := &cobra.Command{
		Use:   "use <rotation id>",
		Short: "Make a rotation the active one: resumed where it was left, or started today",
		Long: `Makes a rotation the active one. The first time, it starts today; a rotation
that was active before is resumed on its own timeline and with the event
progress the commander had in it (the server keeps each rotation's event state
in its own slot, game/local_rotationswitch.go). --restart starts it over from
today: the progress saved for it is set apart, not restored.
Stop the server before, and restart it after.`,
		Args: cobra.ExactArgs(1),
		Run:  func(cmd *cobra.Command, args []string) { setRotation(args[0], restart) },
	}
	use.Flags().BoolVar(&restart, "restart", false, "start the rotation over from today (its saved event progress is set apart)")
	cmd.AddCommand(use)
	cmd.AddCommand(&cobra.Command{
		Use:   "check [rotation id]",
		Short: "Check a rotation piece by piece before activating it (the active one by default)",
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			id := ""
			if len(args) == 1 {
				id = args[0]
			}
			checkRotation(id)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "official",
		Short: "Go back to the official event calendar",
		Args:  cobra.NoArgs,
		Run:   func(cmd *cobra.Command, args []string) { setRotation("", false) },
	})
	return cmd
}

// checkRotation prints `events check` (game/rotationcheck.go): it loads the
// game data like the server does.
func checkRotation(id string) {
	if err := game.LoadGameData(); err != nil {
		fmt.Fprintln(os.Stderr, "game data:", err)
		os.Exit(1)
	}
	if err := game.RotationCheck(id, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func readRotationOrExit() (gamedata.RotationConfig, map[string]json.RawMessage) {
	config, raw, ok, err := gamedata.ReadRotation()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", gamedata.RotationPath(), err)
		os.Exit(1)
	}
	if !ok {
		fmt.Fprintf(os.Stderr, "%s: no rotation file (official calendar)\n", gamedata.RotationPath())
		os.Exit(1)
	}
	return config, raw
}

func listRotations() {
	config, _ := readRotationOrExit()
	active := config.Active
	if active == "" {
		fmt.Println("* official calendar (no rotation active)")
	}
	for _, rotation := range config.Rotations {
		mark := " "
		if rotation.ID == active {
			mark = "*"
		}
		names := make([]string, 0, len(rotation.Events))
		for _, event := range rotation.Events {
			names = append(names, event.Name)
		}
		was := ""
		if rotation.Was != "" && rotation.Was != rotation.ID {
			was = " (was " + rotation.Was + ")"
		}
		fmt.Printf("%s %-6s %s%s\n         %s\n", mark, rotation.ID, rotation.Name, was, strings.Join(names, " | "))
	}
	if active != "" {
		fmt.Printf("\nactive: %s since %s (official calendar kept: %v)\n", active, config.ActivatedAt, config.OfficialCalendar)
	}
}

func showRotation(id string) {
	config, _ := readRotationOrExit()
	if id == "" {
		id = config.Active
	}
	rotation, ok := config.Find(id)
	if !ok {
		fmt.Fprintf(os.Stderr, "no rotation %q\n", id)
		os.Exit(1)
	}
	fmt.Printf("%s: %s\n", rotation.ID, rotation.Name)
	for _, event := range rotation.Events {
		fmt.Printf("\n  %s (official start %s)\n    activities: %v\n", event.Name, event.OfficialStart, event.Activities)
		for table, ids := range event.Tables {
			fmt.Printf("    %s: %v\n", table, ids)
		}
	}
}

// setRotation writes the active rotation, keeping the rest of the file as it
// is: its start is the day it was first activated (today the first time or
// with restart), and today is the day it was resumed.
func setRotation(id string, restart bool) {
	config, _ := readRotationOrExit()
	if id != "" {
		if _, ok := config.Find(id); !ok {
			fmt.Fprintf(os.Stderr, "no rotation %q (see belfast events list)%s\n", id, numberNow(config, id))
			os.Exit(1)
		}
	}
	since, today, err := saveRotation(id, restart)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", gamedata.RotationPath(), err)
		os.Exit(1)
	}
	if id == "" {
		fmt.Println("official calendar active. Restart the server and log in again.")
		return
	}
	how := "resumed"
	if since == today {
		how = "started"
	}
	if restart {
		how = "started over"
	}
	fmt.Printf("rotation %s active (%s; its timeline starts %s). Restart the server and log in again.%s\n", id, how, since, numberNow(config, id))
}

// startRotation gives the rotation a new installation comes with its first
// day: the file brings none, and the events count their days from it.
func startRotation() {
	config, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || config.Active == "" || config.ActivatedAt != "" {
		return // a mistake in the file is told when its tables are read
	}
	if _, found := config.Find(config.Active); !found {
		return
	}
	since, _, err := saveRotation(config.Active, false)
	if err != nil {
		logger.LogEvent("Rotation", "Start", fmt.Sprintf("%s could not be written: rotation %s starts again at every start: %v", gamedata.RotationPath(), config.Active, err), logger.LOG_LEVEL_WARN)
		return
	}
	logger.LogEvent("Rotation", "Start", fmt.Sprintf("rotation %s starts today, %s", config.Active, since), logger.LOG_LEVEL_INFO)
}

// saveRotation writes the active rotation ("" for the official calendar) and
// returns the day its timeline starts and today's, server time.
func saveRotation(id string, restart bool) (since, today string, err error) {
	config, raw, ok, err := gamedata.ReadRotation()
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", os.ErrNotExist
	}
	today = time.Now().In(gamedata.Zone()).Format(time.DateOnly)
	started := config.Started
	if started == nil {
		started = map[string]string{}
	}
	since = today
	if id != "" {
		if day, ok := started[id]; ok && !restart && day < today { // a later day is one of a clock that was ahead
			since = day
		}
		started[id] = since
	}
	raw["active"], _ = json.Marshal(id)
	raw["activated_at"], _ = json.Marshal(since)
	raw["resumed_at"], _ = json.Marshal(today)
	raw["started"], _ = json.Marshal(started)
	if restart && id != "" {
		raw["restart"], _ = json.Marshal(map[string]string{"id": id, "token": time.Now().Format(time.RFC3339)})
	} else {
		// a use without --restart takes back one still pending (the server
		// applies a restart once per token: removing one already applied
		// changes nothing)
		delete(raw, "restart")
	}
	// the known keys first, the rest after
	var out strings.Builder
	out.WriteString("{\n")
	keys := []string{"active", "activated_at", "resumed_at", "official_calendar", "system_days"}
	for key := range raw {
		if key != "rotations" && !contains(keys, key) {
			keys = append(keys, key)
		}
	}
	keys = append(keys, "rotations")
	first := true
	for _, key := range keys {
		value, ok := raw[key]
		if !ok {
			continue
		}
		if !first {
			out.WriteString(",\n")
		}
		first = false
		name, _ := json.Marshal(key)
		var indented strings.Builder
		if key == "rotations" {
			var rotations []json.RawMessage
			json.Unmarshal(value, &rotations)
			indented.WriteString("[\n")
			for i, rotation := range rotations {
				compact, _ := json.Marshal(rotation)
				indented.WriteString("    ")
				indented.Write(compact)
				if i < len(rotations)-1 {
					indented.WriteString(",")
				}
				indented.WriteString("\n")
			}
			indented.WriteString("  ]")
		} else {
			compact, _ := json.Marshal(value)
			indented.Write(compact)
		}
		fmt.Fprintf(&out, "  %s: %s", name, indented.String())
	}
	out.WriteString("\n}\n")
	return since, today, os.WriteFile(gamedata.RotationPath(), []byte(out.String()), 0o644)
}

// numberNow tells whoever types a number from before the rotations had new ones which
// rotation has it now.
func numberNow(config gamedata.RotationConfig, id string) string {
	for _, rotation := range config.Rotations {
		if rotation.Was == id && rotation.ID != id {
			return fmt.Sprintf("\nThe rotations have new numbers: what was %s is %s now.", id, rotation.ID)
		}
	}
	return ""
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func init() {
	commandsExt = append(commandsExt, func(*string) *cobra.Command { return eventsCommand() })
}
