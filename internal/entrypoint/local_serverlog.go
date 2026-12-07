//go:build !core

package entrypoint

// The server log in files (local):
// <data dir>/<region>/server/server_log.json turns it on for the server
// (belfast without a subcommand; events check and the other commands keep
// the console only):
//
//	{"enabled": true, "dir": "logs", "max_file_mb": 50, "keep_days": 14, "max_total_mb": 500}
//
// dir is relative to the folder the server runs in (belfast\). The main
// server (port 80) writes belfast-YYYY-MM-DD.log; another port, its own
// files (belfast-18080-YYYY-MM-DD.log: the test server shares the folder). It starts
// before anything else is logged, so the startup is in the file too. A
// missing file or "enabled": false keeps the console only; an unreadable one
// too, logged.

import (
	"fmt"
	"net"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
)

const serverLogFile = "server_log.json"

type serverLogConfig struct {
	Enabled    bool   `json:"enabled"`
	Dir        string `json:"dir"`
	MaxFileMB  int    `json:"max_file_mb"`
	KeepDays   int    `json:"keep_days"`
	MaxTotalMB int    `json:"max_total_mb"`
}

// localServerLog starts the file log for the server command, passing on the
// error it gets (PersistentPreRunE's hook).
func localServerLog(cmd *cobra.Command, err error) error {
	if err != nil || cmd.HasParent() {
		return err
	}
	raw, readErr := gamedata.ServerFile(serverLogFile)
	if readErr != nil || raw == nil {
		if readErr != nil {
			logger.WithFields("ServerLog", logger.FieldValue("file", serverLogFile)).Warn(readErr.Error() + ": the log stays on the console only")
		}
		return nil
	}
	var config serverLogConfig
	if jsonErr := gamedata.DecodeStrict(raw, &config); jsonErr != nil {
		logger.WithFields("ServerLog", logger.FieldValue("file", serverLogFile)).Warn(jsonErr.Error() + ": the log stays on the console only")
		return nil
	}
	if !config.Enabled {
		return nil
	}
	if config.Dir == "" {
		config.Dir = "logs"
	}
	prefix := "belfast-"
	if listen, _ := cmd.Flags().GetString("listen"); listen != "" {
		if _, port, splitErr := net.SplitHostPort(listen); splitErr == nil && port != "80" {
			prefix += port + "-"
		}
	}
	settings := logger.FileLogConfig{Dir: config.Dir, Prefix: prefix, MaxFileMB: config.MaxFileMB, KeepDays: config.KeepDays, MaxTotalMB: config.MaxTotalMB}
	if startErr := logger.StartFileLog(settings); startErr != nil {
		logger.WithFields("ServerLog", logger.FieldValue("dir", config.Dir)).Warn(startErr.Error() + ": the log stays on the console only")
		return nil
	}
	logger.WithFields("ServerLog").Info(fmt.Sprintf("on: the log also goes to %s, %sYYYY-MM-DD.log (a file a day, %d MB a file at most, %d days and %d MB kept)",
		config.Dir, prefix, orDefault(config.MaxFileMB, 50), orDefault(config.KeepDays, 14), orDefault(config.MaxTotalMB, 500)))
	return nil
}

// localServerLogClose writes what the file log holds before the server exits.
func localServerLogClose() {
	logger.CloseFileLog()
}

func orDefault(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}

// The server log in files starts first, then the server clock (local_clock.go),
// so the clock's line lands in the file too; the log is flushed at exit.
func init() {
	startupExt = func(cmd *cobra.Command, err error) error { return localServerClock(localServerLog(cmd, err)) }
	exitExt = localServerLogClose
}
