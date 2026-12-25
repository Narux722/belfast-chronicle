//go:build !core

package entrypoint

// The profile a database is played with (local). A database keeps the
// economy of the profile it was played with, so the server refuses to start
// it with another one: switching is `belfast profile use <name>`, with the
// server stopped, which backs the database up first and moves the stamp.
//
//	belfast profile list         the profiles of the server folder
//	belfast profile show         the active one and the database's stamp
//	belfast profile use <name>   switch ("base" for the server folder alone)

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// profileStampKey is the settings key with the profile a database is played
// with.
const profileStampKey = "local.profile"

// baseProfile names the server folder alone, without a profile: the
// vanilla one.
const baseProfile = "vanilla"

func init() {
	databaseOpenedExt = func(queries *db.Queries) error {
		if err := checkProfileStamp(queries); err != nil {
			return err
		}
		startRotation() // before anything reads the tables
		return nil
	}
	commandsExt = append(commandsExt, profileCommand)
}

// activeProfile is the profile the server runs, "vanilla" without one.
func activeProfile() string {
	if name := gamedata.ProfileName(); name != "" {
		return name
	}
	return baseProfile
}

// checkProfileStamp stamps a database the first time and refuses to serve
// one stamped with another profile.
func checkProfileStamp(queries *db.Queries) error {
	return stampCheck(context.Background(), queries, activeProfile())
}

func stampCheck(ctx context.Context, queries *db.Queries, want string) error {
	got, err := queries.GetLocalSetting(ctx, profileStampKey)
	if err != nil {
		return err
	}
	if got == nil {
		return queries.SetLocalSetting(ctx, profileStampKey, []byte(want))
	}
	if string(got) != want {
		return fmt.Errorf("the database was played with the profile %q and the server runs %q: start it with %q, or switch with `belfast profile use %s` (it backs the database up first)", got, want, got, want)
	}
	return nil
}

// profileNames lists the folders of <server>/profiles.
func profileNames(server string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(server, "profiles"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// useProfile switches the server folder to name and the database's stamp
// with it, after a backup of the database next to it.
func useProfile(ctx context.Context, server, dbPath, name string, now time.Time) (string, error) {
	if name != baseProfile {
		names, err := profileNames(server)
		if err != nil {
			return "", err
		}
		if i := sort.SearchStrings(names, name); i == len(names) || names[i] != name {
			return "", fmt.Errorf("there is no profile %q in %s", name, filepath.Join(server, "profiles"))
		}
	}
	backup := ""
	if _, err := os.Stat(dbPath); err == nil {
		backup = filepath.Join(filepath.Dir(dbPath), "profile-backups", now.Format("20060102-150405")+".db")
		if err := os.MkdirAll(filepath.Dir(backup), 0o755); err != nil {
			return "", err
		}
		if _, err := db.Backup(ctx, dbPath, backup); err != nil {
			return "", fmt.Errorf("backing the database up: %w", err)
		}
	}
	file := filepath.Join(server, "profile.json")
	if name == baseProfile {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	} else {
		data, _ := json.MarshalIndent(map[string]string{"profile": name}, "", "  ")
		if err := os.WriteFile(file, append(data, '\n'), 0o644); err != nil {
			return "", err
		}
	}
	if backup == "" {
		return "", nil
	}
	store, err := db.Open(dbPath)
	if err != nil {
		return backup, err
	}
	defer store.Close()
	return backup, store.Queries.SetLocalSetting(ctx, profileStampKey, []byte(name))
}

func profileCommand(dbPath *string) *cobra.Command {
	server := func() string { return filepath.Join(gamedata.RegionDir(), "server") }
	cmd := &cobra.Command{Use: "profile", Short: "Show or switch the profile of the single-player layer"}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List the profiles of the server folder",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			names, err := profileNames(server())
			if err != nil {
				return err
			}
			fmt.Println(baseProfile)
			for _, name := range names {
				fmt.Println(name)
			}
			return nil
		},
	}, &cobra.Command{
		Use:   "show",
		Short: "Show the active profile and the profile the database is played with",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Printf("active: %s\n", activeProfile())
			store, err := db.Open(*dbPath)
			if err != nil {
				return err
			}
			defer store.Close()
			stamp, err := store.Queries.GetLocalSetting(context.Background(), profileStampKey)
			if err != nil {
				return err
			}
			if stamp == nil {
				fmt.Println("database: not stamped yet (the next start stamps it)")
			} else {
				fmt.Printf("database: %s\n", stamp)
			}
			return nil
		},
	}, &cobra.Command{
		Use:   "use <name>",
		Short: "Switch the profile, with the server stopped (the database is backed up first)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			backup, err := useProfile(context.Background(), server(), *dbPath, args[0], time.Now())
			if err != nil {
				return err
			}
			if backup != "" {
				fmt.Printf("database backed up to %s\n", backup)
			}
			fmt.Printf("profile: %s (start the server again)\n", args[0])
			return nil
		},
	})
	return cmd
}
