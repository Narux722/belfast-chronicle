package entrypoint

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/gateway"
	"github.com/ggmolly/belfast/internal/region"
)

// The game reaches its region's gateway by name (gateway.Official) and, when
// that first connection fails, the fallback gateways (ConnectionMgr:
// ConnectByProxy, "switch proxy! reason: first connect error"). A device
// whose hosts file sends the first one to this server but not the fallback
// reaches the official server whenever this one is down, and the official
// server makes the game update itself. `belfast hosts` points both at the
// server, or takes them back, on the Android device the game runs on; doctor
// only looks.

const deviceHostsFile = "/system/etc/hosts"

func hostsCommand(*string) *cobra.Command {
	var opts hostsOptions
	run := func(action string) func(*cobra.Command, []string) {
		return func(cmd *cobra.Command, args []string) {
			adb := findADB(opts.adb)
			if adb == "" {
				fmt.Fprintln(os.Stderr, "no adb found: pass --adb, or set $ADB")
				os.Exit(1)
			}
			lines, err := runHosts(action, opts, realADB(adb, opts.device), time.Now())
			for _, line := range lines {
				fmt.Println(line)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
	}
	cmd := &cobra.Command{
		Use:   "hosts",
		Short: "Show or change where the game's Android device sends the official gateways",
		Args:  cobra.NoArgs,
		Run:   run("status"),
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show where the device sends the region's gateways (the default)",
		Args:  cobra.NoArgs,
		Run:   run("status"),
	}, &cobra.Command{
		Use:   "redirect",
		Short: "Send the region's gateway and its fallbacks to --target (needs root on the device)",
		Args:  cobra.NoArgs,
		Run:   run("redirect"),
	}, &cobra.Command{
		Use:   "release",
		Short: "Remove the lines for the region's gateways: the game reaches the official servers again",
		Args:  cobra.NoArgs,
		Run:   run("release"),
	})
	flags := cmd.PersistentFlags()
	flags.StringVar(&opts.adb, "adb", "", "adb executable (default: $ADB, or the one in PATH)")
	flags.StringVar(&opts.device, "device", "127.0.0.1:16384", "the Android device, as adb names it")
	flags.StringVar(&opts.target, "target", "10.0.2.2", "the address the device reaches this server at (10.0.2.2 is the host's loopback in an Android emulator)")
	flags.StringVar(&opts.backups, "backups", filepath.Join(".cache", "hosts-backups"), "folder for a copy of the device's hosts file before each change")
	return cmd
}

type hostsOptions struct {
	adb, device, target, backups string
}

// gatewayNames are the host names the game of a region connects to: its
// gateway first, then the fallbacks.
func gatewayNames(regionName string) []string {
	official, _, _ := strings.Cut(gateway.Official[regionName], ":")
	if official == "" {
		return nil
	}
	return append([]string{official}, fallbackGateways[regionName]...)
}

// runHosts does one hosts action on the device and returns what to print.
func runHosts(action string, opts hostsOptions, adb adbRunner, now time.Time) ([]string, error) {
	names := gatewayNames(region.Current())
	if len(names) == 0 {
		return nil, fmt.Errorf("the gateway of region %s is not known", region.Current())
	}
	// the target goes into a command of the device's shell, run as root:
	// only an IP address gets there
	if _, err := netip.ParseAddr(opts.target); err != nil {
		return nil, fmt.Errorf("--target %q is not an IP address", opts.target)
	}
	if _, err := adb("shell", "echo", "ok"); err != nil {
		return nil, fmt.Errorf("the device %s doesn't answer (is the emulator on?): %v", opts.device, err)
	}
	hosts, err := adb("shell", "cat", deviceHostsFile)
	if err != nil {
		return nil, fmt.Errorf("the device's hosts file can't be read: %v", err)
	}
	if action == "status" {
		return hostsStatus(hosts, names, opts.target), nil
	}
	var edits []string
	for _, name := range names {
		current := hostTarget(hosts, name)
		switch {
		case action == "redirect" && current == opts.target:
		case action == "redirect" && current == "":
			edits = append(edits, appendHostLine(opts.target, name))
		case action == "redirect":
			edits = append(edits, deleteHostLines(name), appendHostLine(opts.target, name))
		case current != "":
			edits = append(edits, deleteHostLines(name))
		}
	}
	if len(edits) == 0 {
		return append([]string{"nothing to change"}, hostsStatus(hosts, names, opts.target)...), nil
	}
	// the hosts file is on the system partition: adb has to run as root
	adb("root")
	if uid, err := adb("shell", "id", "-u"); err != nil || strings.TrimSpace(uid) != "0" {
		return nil, fmt.Errorf("adb is not root on the device: enable root in the emulator's settings")
	}
	saved, err := saveHosts(opts.backups, hosts, now)
	if err != nil {
		return nil, fmt.Errorf("no copy of the hosts file could be kept, nothing was changed: %v", err)
	}
	out := []string{"copy of the hosts file: " + saved}
	for _, edit := range edits {
		if reply, err := adb("shell", edit); err != nil {
			return out, fmt.Errorf("the hosts file could not be changed (is the system partition writable?): %v %s", err, strings.TrimSpace(reply))
		}
	}
	after, err := adb("shell", "cat", deviceHostsFile)
	if err != nil {
		return out, fmt.Errorf("the hosts file can't be read back: %v", err)
	}
	return append(out, hostsStatus(after, names, opts.target)...), nil
}

// hostsStatus says where the hosts file sends each name and what that means
// for the game.
func hostsStatus(hosts string, names []string, target string) []string {
	var out []string
	toServer := 0
	for i, name := range names {
		role := "gateway"
		if i > 0 {
			role = "fallback"
		}
		switch to := hostTarget(hosts, name); to {
		case "":
			out = append(out, fmt.Sprintf("  %-8s %s: not redirected (official server)", role, name))
		default:
			out = append(out, fmt.Sprintf("  %-8s %s -> %s", role, name, to))
			if to == target {
				toServer++
			}
		}
	}
	switch {
	case toServer == len(names):
		out = append(out, "the game only reaches this server")
	case hostTarget(hosts, names[0]) == target:
		out = append(out, "OPEN: with this server stopped, the game falls back to the official server and updates itself")
	default:
		out = append(out, "the game reaches the official server")
	}
	return out
}

// appendHostLine is the shell command that adds "target name" to the hosts
// file.
func appendHostLine(target, name string) string {
	return fmt.Sprintf("echo '%s        %s' >> %s", target, name, deviceHostsFile)
}

// deleteHostLines is the shell command that removes every line naming name
// from the hosts file.
func deleteHostLines(name string) string {
	return fmt.Sprintf("sed -i -E '/[[:space:]]%s([[:space:]#]|$)/d' %s", strings.ReplaceAll(name, ".", "[.]"), deviceHostsFile)
}

// saveHosts keeps a copy of the device's hosts file in folder.
func saveHosts(folder, hosts string, now time.Time) (string, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(folder, "android-hosts-"+now.Format("20060102-150405")+".orig")
	return path, os.WriteFile(path, []byte(hosts), 0o644)
}
