package entrypoint

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/region"
)

// fakeDevice is an Android device for the hosts command: it keeps a hosts
// file and runs the echo and sed edits the command sends.
type fakeDevice struct {
	hosts string
	root  bool
	edits []string
}

var (
	fakeAppend = regexp.MustCompile(`^echo '(\S+)\s+(\S+)' >> /system/etc/hosts$`)
	fakeDelete = regexp.MustCompile(`^sed -i -E '/(.+)/d' /system/etc/hosts$`)
)

func (d *fakeDevice) run(args ...string) (string, error) {
	switch {
	case len(args) == 3 && args[0] == "shell" && args[1] == "echo":
		return "ok\n", nil
	case len(args) == 3 && args[0] == "shell" && args[1] == "cat":
		return d.hosts, nil
	case len(args) == 1 && args[0] == "root":
		return "", nil
	case len(args) == 3 && args[0] == "shell" && args[1] == "id":
		if d.root {
			return "0\n", nil
		}
		return "2000\n", nil
	case len(args) == 2 && args[0] == "shell":
		d.edits = append(d.edits, args[1])
		if m := fakeAppend.FindStringSubmatch(args[1]); m != nil {
			d.hosts += m[1] + "        " + m[2] + "\n"
			return "", nil
		}
		if m := fakeDelete.FindStringSubmatch(args[1]); m != nil {
			pattern := regexp.MustCompile(strings.ReplaceAll(m[1], "[[:space:]]", `\s`))
			var kept []string
			for _, line := range strings.SplitAfter(d.hosts, "\n") {
				if line != "" && !pattern.MatchString(strings.TrimRight(line, "\n")) {
					kept = append(kept, line)
				}
			}
			d.hosts = strings.Join(kept, "")
			return "", nil
		}
	}
	return "", errors.New("unknown command: " + strings.Join(args, " "))
}

// TestEngine_Hosts_Redirect: redirect sends the EN gateway and its fallback
// to the target, keeping a copy of the file first; a line that sent a name
// elsewhere is replaced, and the other lines stay.
func TestEngine_Hosts_Redirect(t *testing.T) {
	if region.Current() != "EN" {
		t.Skip("the EN gateways")
	}
	device := &fakeDevice{root: true, hosts: "127.0.0.1       localhost\n192.168.0.9     blhxusgate.yo-star.com\n"}
	opts := hostsOptions{device: "emulator-5554", target: "10.0.2.2", backups: t.TempDir()}
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	out, err := runHosts("redirect", opts, device.run, now)
	if err != nil {
		t.Fatalf("redirect: %v (%v)", err, out)
	}
	for _, name := range []string{"blhxusgate.yo-star.com", "blhxusproxy.yo-star.com"} {
		if got := hostTarget(device.hosts, name); got != "10.0.2.2" {
			t.Errorf("%s -> %q, wanted 10.0.2.2\n%s", name, got, device.hosts)
		}
	}
	if hostTarget(device.hosts, "localhost") != "127.0.0.1" || strings.Contains(device.hosts, "192.168.0.9") {
		t.Errorf("the other lines changed, or the old one stayed:\n%s", device.hosts)
	}
	saved, err := os.ReadFile(filepath.Join(opts.backups, "android-hosts-20261209-150000.orig"))
	if err != nil || !strings.Contains(string(saved), "192.168.0.9") {
		t.Errorf("the copy of the file before the change: %q (%v)", saved, err)
	}
	if !strings.Contains(strings.Join(out, "\n"), "the game only reaches this server") {
		t.Errorf("the status after redirecting: %v", out)
	}
	// a second run changes nothing
	device.edits = nil
	if out, err := runHosts("redirect", opts, device.run, now); err != nil || len(device.edits) != 0 || out[0] != "nothing to change" {
		t.Errorf("redirect again: %v, %v, edits %v", out, err, device.edits)
	}
}

// TestEngine_Hosts_Release: release takes out both gateways' lines and
// nothing else.
func TestEngine_Hosts_Release(t *testing.T) {
	if region.Current() != "EN" {
		t.Skip("the EN gateways")
	}
	device := &fakeDevice{root: true, hosts: "127.0.0.1 localhost\n10.0.2.2  blhxusgate.yo-star.com\n10.0.2.2  blhxusproxy.yo-star.com # fallback\n10.0.2.2  blhxusgate.yo-star.com.example\n"}
	opts := hostsOptions{device: "127.0.0.1:16384", target: "10.0.2.2", backups: t.TempDir()}
	out, err := runHosts("release", opts, device.run, time.Now())
	if err != nil {
		t.Fatalf("release: %v (%v)", err, out)
	}
	if hostTarget(device.hosts, "blhxusgate.yo-star.com") != "" || hostTarget(device.hosts, "blhxusproxy.yo-star.com") != "" {
		t.Errorf("a gateway is still redirected:\n%s", device.hosts)
	}
	if hostTarget(device.hosts, "localhost") == "" || hostTarget(device.hosts, "blhxusgate.yo-star.com.example") == "" {
		t.Errorf("another line went too:\n%s", device.hosts)
	}
}

// TestEngine_Hosts_StatusAndRoot: status only reads, and says when the
// fallback is left open; without root nothing is changed or copied.
func TestEngine_Hosts_StatusAndRoot(t *testing.T) {
	if region.Current() != "EN" {
		t.Skip("the EN gateways")
	}
	device := &fakeDevice{hosts: "10.0.2.2 blhxusgate.yo-star.com\n"}
	opts := hostsOptions{device: "127.0.0.1:16384", target: "10.0.2.2", backups: t.TempDir()}
	out, err := runHosts("status", opts, device.run, time.Now())
	if err != nil || !strings.Contains(strings.Join(out, "\n"), "OPEN") || len(device.edits) != 0 {
		t.Errorf("status: %v, %v, edits %v", out, err, device.edits)
	}
	if _, err := runHosts("redirect", opts, device.run, time.Now()); err == nil || !strings.Contains(err.Error(), "root") {
		t.Errorf("redirect without root: %v", err)
	}
	if entries, _ := os.ReadDir(opts.backups); len(device.edits) != 0 || len(entries) != 0 {
		t.Errorf("without root: edits %v, copies %d", device.edits, len(entries))
	}
}

// TestEngine_Hosts_TargetIsAnAddress: the target goes into a command of the
// device's shell, run as root, so anything but an IP address is refused
// before the device is touched.
func TestEngine_Hosts_TargetIsAnAddress(t *testing.T) {
	if region.Current() != "EN" {
		t.Skip("the EN gateways")
	}
	for _, target := range []string{"10.0.2.2'; reboot; echo '", "10.0.2.2 extra", "example.com", ""} {
		device := &fakeDevice{root: true, hosts: "127.0.0.1       localhost\n"}
		opts := hostsOptions{device: "emulator-5554", target: target, backups: t.TempDir()}
		if _, err := runHosts("redirect", opts, device.run, time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)); err == nil {
			t.Errorf("target %q was accepted", target)
		}
		if len(device.edits) != 0 || device.hosts != "127.0.0.1       localhost\n" {
			t.Errorf("target %q: the device was changed: %v", target, device.edits)
		}
	}
}
