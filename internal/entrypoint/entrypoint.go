package entrypoint

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/admin"
	"github.com/ggmolly/belfast/internal/connection"
	"github.com/ggmolly/belfast/internal/consts"
	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/game"
	"github.com/ggmolly/belfast/internal/gateway"
	"github.com/ggmolly/belfast/internal/live"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/packets"
	"github.com/ggmolly/belfast/internal/region"
)

// serveOptions are the server's flags (belfast without a subcommand).
type serveOptions struct {
	listen        string
	serverHost    string
	serverPort    uint
	upstream      string
	admin         string
	adminPassword string
}

func Run() {
	if err := rootCommand().Execute(); err != nil {
		os.Exit(1)
	}
}

// rootCommand is `belfast [flags]`, the server, with the database tools as
// subcommands. --region and --db apply to every command.
func rootCommand() *cobra.Command {
	var regionName, dbPath string
	var opts serveOptions
	root := &cobra.Command{
		Use:          "belfast",
		Short:        "Azur Lane private server: gateway and game server on one port",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return startupExt(cmd, region.Set(regionName)) // motor: an extension point (motor_ext.go)
		},
		Run: func(cmd *cobra.Command, args []string) {
			serve(dbPath, opts)
		},
	}
	persistent := root.PersistentFlags()
	persistent.StringVar(&regionName, "region", region.Default, "client region ("+strings.Join(region.All, ", ")+"), the game data is read from $BELFAST_DATA/<region>")
	persistent.StringVar(&dbPath, "db", ".cache/belfast.db", "SQLite database path")
	root.RegisterFlagCompletionFunc("region", cobra.FixedCompletions(region.All, cobra.ShellCompDirectiveNoFileComp))

	flags := root.Flags()
	flags.StringVar(&opts.listen, "listen", "127.0.0.1:80", "listen address (gateway and game server share it)") // motor: loopback only by default (upstream: 0.0.0.0:80)
	flags.StringVar(&opts.serverHost, "server-host", "127.0.0.1", "game server host handed to clients in the server list")
	flags.UintVar(&opts.serverPort, "server-port", 80, "game server port handed to clients in the server list")
	flags.StringVar(&opts.upstream, "upstream-gateway", "", "official gateway, CS_10800 is relayed there for the asset hashes (default: the region's official gateway)")
	flags.StringVar(&opts.admin, "admin", "127.0.0.1:8081", "back-office listen address, empty to disable")
	flags.StringVar(&opts.adminPassword, "admin-password", os.Getenv("BELFAST_ADMIN_PASSWORD"), "back-office password (default $BELFAST_ADMIN_PASSWORD)")

	root.AddCommand(mailCommand(&dbPath), noticeCommand(&dbPath))
	root.AddCommand(backupCommand(&dbPath))   // motor: a copy of the database while the server runs (backup.go)
	root.AddCommand(doctorCommand(&dbPath))   // motor: what the server and the game's device need in place (doctor.go)
	root.AddCommand(accountCommand(&dbPath))  // motor: the own-login accounts from the command line (account.go)
	root.AddCommand(hostsCommand(&dbPath))    // motor: the gateways in the game device's hosts file (hosts.go)
	root.AddCommand(luaTableCommand(&dbPath)) // motor: a client table from Lua to the data's JSON (luatable.go)
	for _, command := range commandsExt {     // motor: an extension point (motor_ext.go)
		root.AddCommand(command(&dbPath))
	}
	return root
}

func serve(dbPath string, opts serveOptions) {
	upstream := opts.upstream
	if upstream == "" {
		upstream = gateway.Official[region.Current()]
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		fatal(err)
	}
	store, err := db.Open(dbPath)
	if err != nil {
		fatal(fmt.Errorf("database %s: %w", dbPath, err))
	}
	if err := databaseOpenedExt(store.Queries); err != nil { // motor: an extension point (motor_ext.go)
		fatal(err)
	}
	ticketKey, err := gateway.LoadTicketKey(context.Background(), store.Queries)
	if err != nil {
		fatal(err)
	}

	gw := &gateway.Gateway{
		Upstream:  upstream,
		DB:        store,
		TicketKey: ticketKey,
		Servers:   []gateway.Server{{ID: 1, Name: "Belfast", Host: opts.serverHost, Port: uint32(opts.serverPort)}},
	}
	gw.Register()
	serveExt() // motor: an extension point (motor_ext.go)
	gameServer := &game.Game{DB: store, Live: &live.Broker{}}
	gameServer.Register()
	if opts.admin != "" {
		backOffice := &admin.Server{
			Addr:       opts.admin,
			Password:   opts.adminPassword,
			Store:      store,
			Game:       gameServer,
			Gateway:    gw,
			AssetDir:   filepath.Join(filepath.Dir(dbPath), "assets"),
			ListenAddr: opts.listen,
			DBPath:     dbPath,
		}
		warnBeyondLoopback("Admin", "the back-office", opts.admin) // motor: a warning beyond the loopback (listenaddr.go)
		go func() {
			if err := backOffice.Run(); err != nil {
				logger.LogEvent("Admin", "Run", err.Error(), logger.LOG_LEVEL_ERROR)
			}
		}()
	}

	warnBeyondLoopback("Server", "the game server", opts.listen) // motor: a warning beyond the loopback (listenaddr.go)
	// motor: a game that comes back without asking for its data (game/reconnect.go)
	server := connection.NewServer(opts.listen, gameServer.Resuming(packets.Dispatch))
	server.HTTPResponse = gateway.ProbeResponse

	restoreConsole := logger.NoConsoleSelection() // motor: a click in the console's window doesn't stop the server (logger/console.go)
	// wait for SIGINT
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, stopSignals...) // motor: a closed console or a service stop too (shutdown.go)
	go func() {
		<-sigChannel
		stop(server, store, sigChannel, consts.DR_CONNECTION_TO_SERVER_LOST) // motor: an orderly stop instead of only disconnecting (shutdown.go)
		exitExt()                                                            // motor: an extension point (motor_ext.go)
		restoreConsole()                                                     // motor: the window is left as it was (logger/console.go)
		os.Exit(0)
	}()
	if err := server.Run(); err != nil {
		fatal(err)
	}
	select {} // motor: Run returned because the server is stopping; the stop ends the process (shutdown.go)
}

func fatal(err error) {
	logger.LogEvent("Server", "Run", fmt.Sprintf("%v", err), logger.LOG_LEVEL_ERROR)
	exitExt() // motor: an extension point (motor_ext.go)
	os.Exit(1)
}
