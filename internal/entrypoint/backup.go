package entrypoint

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
)

// backupCommand is `belfast backup --to <dir>`: what a start needs to go
// back to, copied into a directory, next to a running server or not.
//
//   - the database as it is at one moment, in a single file, checked before
//     the command ends (db.Backup);
//   - the server's own config files (data/<region>/server);
//   - this binary.
//
// --only-db leaves the last two out (a copy to test on).
func backupCommand(dbPath *string) *cobra.Command {
	var to string
	var onlyDB bool
	cmd := &cobra.Command{
		Use:   "backup",
		Short: "Copy the database (and the server's config and binary) while the server runs",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			lines, err := runBackup(*dbPath, to, onlyDB)
			for _, line := range lines {
				fmt.Println(line)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "backup:", err)
				os.Exit(1)
			}
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "directory to copy into (created if needed)")
	cmd.Flags().BoolVar(&onlyDB, "only-db", false, "copy the database only")
	cmd.MarkFlagRequired("to")
	return cmd
}

// runBackup makes the copy and returns what it did, a line per part.
func runBackup(dbPath, to string, onlyDB bool) ([]string, error) {
	if to == "" {
		return nil, fmt.Errorf("--to is required")
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return nil, err
	}
	target := filepath.Join(to, filepath.Base(dbPath))
	size, err := db.Backup(context.Background(), dbPath, target)
	if err != nil {
		return nil, err
	}
	lines := []string{fmt.Sprintf("database: %s (%d bytes, integrity ok)", target, size)}
	if onlyDB {
		return lines, nil
	}

	config := filepath.Join(gamedata.RegionDir(), "server")
	files, err := copyTree(config, filepath.Join(to, "server"))
	if err != nil {
		return lines, fmt.Errorf("config %s: %w", config, err)
	}
	lines = append(lines, fmt.Sprintf("config: %d files of %s", files, config))

	binary, err := os.Executable()
	if err != nil {
		return lines, err
	}
	if err := copyFile(binary, filepath.Join(to, filepath.Base(binary))); err != nil {
		return lines, fmt.Errorf("binary %s: %w", binary, err)
	}
	return append(lines, "binary: "+filepath.Base(binary)), nil
}

// copyTree copies the files under from into to and returns how many.
func copyTree(from, to string) (int, error) {
	files := 0
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		files++
		return copyFile(path, filepath.Join(to, rel))
	})
	return files, err
}

// copyFile copies one file, which must not exist yet.
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
