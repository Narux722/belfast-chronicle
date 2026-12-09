package entrypoint

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/db"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/gateway"
	"github.com/ggmolly/belfast/internal/region"
)

// doctorCommand is `belfast doctor`: it looks at what a private server needs
// in place before the game is opened, and tells what is wrong and how it is
// fixed. It changes nothing.
//
//   - the data directory of the region and the database (sound, and at
//     which schema version);
//   - the version pin: without it the gateway relays the official version
//     reply and the client updates itself;
//   - the listen address: free, or a server answering on it;
//   - with adb at hand, the Android device the game runs on: the official
//     gateways redirected in its hosts file (otherwise the game reaches the
//     official server), the game installed and the version of its assets
//     against the pinned one.
func doctorCommand(dbPath *string) *cobra.Command {
	var opts doctorOptions
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check what the server and the game's device need before playing",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			opts.db = *dbPath
			var device adbRunner
			if adb := findADB(opts.adb); adb != "" {
				device = realADB(adb, opts.device)
			}
			findings := runDoctor(opts, device)
			problems := 0
			for _, f := range findings {
				fmt.Printf("  %-4s  %s\n", f.level, f.text)
				if f.level == levelFix {
					problems++
				}
			}
			if problems > 0 {
				fmt.Printf("%d thing(s) to fix before opening the game.\n", problems)
				os.Exit(1)
			}
			fmt.Println("Everything in place.")
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&opts.listen, "listen", "127.0.0.1:80", "the server's listen address")
	flags.StringVar(&opts.adb, "adb", "", "adb executable (default: $ADB, or the one in PATH)")
	flags.StringVar(&opts.device, "device", "127.0.0.1:16384", "the Android device, as adb names it")
	flags.StringVar(&opts.pkg, "package", "", "the game's Android package (default: the region's, when known)")
	return cmd
}

type doctorOptions struct {
	db, listen, adb, device, pkg string
}

// A finding's level: fine, something to fix, or something to know.
const (
	levelOK   = "ok"
	levelFix  = "fix"
	levelNote = "note"
)

type finding struct{ level, text string }

// adbRunner runs an adb command on the device and returns its output.
type adbRunner func(args ...string) (string, error)

// gamePackages are the game's Android package per region, where known.
var gamePackages = map[string]string{"EN": "com.YoStarEN.AzurLane"}

// fallbackGateways are the gateways the client tries when the first one
// fails (ConnectionMgr:ConnectByProxy), per region, where known: left to the
// official address, a client whose first try fails reaches the official
// server.
var fallbackGateways = map[string][]string{"EN": {"blhxusproxy.yo-star.com"}}

func runDoctor(opts doctorOptions, device adbRunner) []finding {
	var out []finding
	out = append(out, checkData()...)
	out = append(out, checkDatabase(opts.db)...)
	pin, pinned := checkPin()
	out = append(out, pin...)
	out = append(out, checkListen(opts.listen)...)
	if device == nil {
		return append(out, finding{levelNote, "no adb found: the game's device was not checked (--adb, or $ADB)"})
	}
	pkg := opts.pkg
	if pkg == "" {
		pkg = gamePackages[region.Current()]
	}
	return append(out, checkDevice(device, region.Current(), pkg, pinned)...)
}

// checkData looks at the region's data directory.
func checkData() []finding {
	dir := gamedata.RegionDir()
	for _, sub := range []string{"ShareCfg", "server"} {
		if info, err := os.Stat(filepath.Join(dir, sub)); err != nil || !info.IsDir() {
			return []finding{{levelFix, fmt.Sprintf("the data directory %s has no %s: start the server from the directory that holds data, or set BELFAST_DATA", dir, sub)}}
		}
	}
	return []finding{{levelOK, "data directory " + dir}}
}

// checkDatabase looks at the database without changing it.
func checkDatabase(path string) []finding {
	if _, err := os.Stat(path); err != nil {
		return []finding{{levelNote, fmt.Sprintf("no database at %s yet: the server makes one when it starts", path)}}
	}
	version, err := db.Check(context.Background(), path)
	if err != nil {
		return []finding{{levelFix, fmt.Sprintf("database %s: %v", path, err)}}
	}
	switch own := db.SchemaVersion(); {
	case version > own:
		return []finding{{levelFix, fmt.Sprintf("database %s is at schema %d and this binary knows up to %d: it was used by a newer server", path, version, own)}}
	case version < own:
		return []finding{{levelNote, fmt.Sprintf("database %s is sound, at schema %d: the server brings it to %d when it starts", path, version, own)}}
	}
	return []finding{{levelOK, fmt.Sprintf("database %s is sound, at schema %d", path, version)}}
}

// checkPin looks at the version pin and returns the version it holds, ""
// when it holds none or several.
func checkPin() ([]finding, string) {
	pinned, versions, err := gateway.PinState()
	switch {
	case err != nil:
		return []finding{{levelFix, "version pin: " + err.Error()}}, ""
	case len(versions) == 0:
		return []finding{{levelFix, "no client version is stored: the gateway relays the official reply and the client updates itself when the official server moves on (start the server once with the game on the wanted version, then pin it)"}}, ""
	case !pinned:
		return []finding{{levelFix, fmt.Sprintf("the version pin is off (it holds %s): the client updates itself when the official server moves on", strings.Join(versions, ", "))}}, ""
	case len(versions) > 1:
		return []finding{{levelNote, "the version pin holds several versions: " + strings.Join(versions, ", ")}}, ""
	}
	return []finding{{levelOK, "client version pinned at " + versions[0]}}, versions[0]
}

// checkListen tells whether the listen address is free or a server of ours
// answers on it.
func checkListen(address string) []finding {
	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		return []finding{{levelOK, fmt.Sprintf("nothing listens on %s: the server can start", address)}}
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	fmt.Fprint(conn, "GET /?cmd=test? HTTP/1.1\r\nHost: probe\r\n\r\n")
	reply, _ := io.ReadAll(io.LimitReader(conn, 512))
	if strings.Contains(string(reply), "bad args") {
		return []finding{{levelOK, fmt.Sprintf("a server answers on %s", address)}}
	}
	return []finding{{levelFix, fmt.Sprintf("something else listens on %s: the server can't start there", address)}}
}

var (
	versionName = regexp.MustCompile(`versionName=(\S+)`)
	accounts    = regexp.MustCompile(`Accounts:\s*(\d+)`)
)

// checkDevice looks at the Android device the game runs on.
func checkDevice(adb adbRunner, regionName, pkg, pinned string) []finding {
	if _, err := adb("shell", "echo", "ok"); err != nil {
		return []finding{{levelNote, "the Android device doesn't answer (is the emulator on?): it was not checked"}}
	}
	var out []finding
	// the gateways: redirected in the hosts file, or the game reaches the official server
	hosts, err := adb("shell", "cat", "/system/etc/hosts")
	if err != nil {
		out = append(out, finding{levelFix, "the device's hosts file can't be read: " + err.Error()})
	} else {
		official, _, _ := strings.Cut(gateway.Official[regionName], ":")
		names := append([]string{official}, fallbackGateways[regionName]...)
		for i, name := range names {
			target := hostTarget(hosts, name)
			switch {
			case name == "":
			case target == "" && i == 0:
				out = append(out, finding{levelFix, fmt.Sprintf("the device's hosts file doesn't redirect %s: DO NOT open the game, it would reach the official server and update itself", name)})
			case target == "":
				out = append(out, finding{levelFix, fmt.Sprintf("the device's hosts file doesn't redirect the backup gateway %s: with the server stopped the game would reach the official one", name)})
			default:
				out = append(out, finding{levelOK, fmt.Sprintf("the device sends %s to %s", name, target)})
			}
		}
	}
	if pkg == "" {
		return append(out, finding{levelNote, "the game's package of this region is not known here: pass --package to check the game installed"})
	}
	dump, err := adb("shell", "dumpsys", "package", pkg)
	name := versionName.FindStringSubmatch(dump)
	switch {
	case err != nil:
		out = append(out, finding{levelFix, "the installed apps can't be read: " + err.Error()})
	case name == nil:
		out = append(out, finding{levelFix, pkg + " is not installed on the device"})
	default:
		out = append(out, finding{levelOK, fmt.Sprintf("the game is installed (%s %s)", pkg, name[1])})
	}
	// the assets the game has, against the pinned version
	if assets, err := adb("shell", "cat", "/sdcard/Android/data/"+pkg+"/files/version.txt"); err != nil {
		out = append(out, finding{levelNote, "the game's asset version can't be read yet (it has not been opened?)"})
	} else if got := strings.TrimSpace(assets); pinned == "" {
		out = append(out, finding{levelNote, "the game's assets are at " + got})
	} else if got == pinned {
		out = append(out, finding{levelOK, "the game's assets are at the pinned version, " + got})
	} else {
		out = append(out, finding{levelFix, fmt.Sprintf("the game's assets are at %s and the pin holds %s: the game updated itself elsewhere", got, pinned)})
	}
	if dump, err := adb("shell", "dumpsys", "account"); err == nil {
		if n := accounts.FindStringSubmatch(dump); n != nil && n[1] != "0" {
			out = append(out, finding{levelNote, n[1] + " account(s) on the device: a store app with one may update the game by itself"})
		}
	}
	return out
}

// hostTarget is the address a hosts file sends name to, "" when it has no
// line for it.
func hostTarget(hosts, name string) string {
	scanner := bufio.NewScanner(strings.NewReader(hosts))
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		fields := strings.Fields(line)
		for _, host := range fields[min(1, len(fields)):] {
			if strings.EqualFold(host, name) {
				return fields[0]
			}
		}
	}
	return ""
}

// findADB is the adb to use: the one asked for, $ADB, or the one in PATH;
// "" for none.
func findADB(asked string) string {
	for _, candidate := range []string{asked, os.Getenv("ADB")} {
		if candidate == "" {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if path, err := exec.LookPath("adb"); err == nil {
		return path
	}
	return ""
}

// realADB runs adb on a device, connecting to it first when it is a network
// address.
func realADB(adb, device string) adbRunner {
	run := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, adb, args...).CombinedOutput()
		return string(out), err
	}
	network := strings.Contains(device, ":")
	if network {
		run("connect", device)
	}
	return func(args ...string) (string, error) {
		out, err := run(append([]string{"-s", device}, args...)...)
		if network && len(args) == 1 && args[0] == "root" {
			// adbd restarts as root and drops a network connection
			time.Sleep(time.Second)
			run("connect", device)
		}
		return out, err
	}
}
