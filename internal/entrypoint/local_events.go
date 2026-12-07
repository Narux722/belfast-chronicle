//go:build !core

package entrypoint

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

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
		fmt.Printf("%s %-6s %s\n         %s\n", mark, rotation.ID, rotation.Name, strings.Join(names, " | "))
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
	config, raw := readRotationOrExit()
	if id != "" {
		if _, ok := config.Find(id); !ok {
			fmt.Fprintf(os.Stderr, "no rotation %q (see belfast events list)\n", id)
			os.Exit(1)
		}
	}
	today := time.Now().In(gamedata.Zone()).Format(time.DateOnly)
	started := config.Started
	if started == nil {
		started = map[string]string{}
	}
	since := today
	if id != "" {
		if day, ok := started[id]; ok && !restart {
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
		// changes nothing; auditoría estática C, M4)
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
	if err := os.WriteFile(gamedata.RotationPath(), []byte(out.String()), 0o644); err != nil {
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
	fmt.Printf("rotation %s active (%s; its timeline starts %s). Restart the server and log in again.\n", id, how, since)
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

