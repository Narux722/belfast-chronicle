//go:build !core

package gateway

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLocal_CDN_BasicGroup: the main list names the group file of the basic
// download with the pack's bundles appended (once each, with the file's own
// line endings), the new file is served by its md5 and the official one is
// kept in the mirror; the other lists keep the official line. A patched bundle
// of another list changes its line there and is not in the basic download.
func TestLocal_CDN_BasicGroup(t *testing.T) {
	const group = "ui/a\r\nscreen/patched\r\n"
	dir := t.TempDir()
	put := func(name, contents string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	patched, added := put("patched", "a patched bundle"), put("added", "a rescued screen")
	room := put("room", "a patched piece of a room")
	mirror := filepath.Join(dir, "mirror")
	main := fmt.Sprintf("splitpack/group_default_res,%d,%s\r\nscreen/patched,3,aaa\r\n", len(group), md5Of(group))
	request, officialOn, cut := cdnOfTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/hash/$azhash$9$3$397$x"):
			fmt.Fprint(w, main)
		case strings.HasSuffix(r.URL.Path, "/hash/$cvhash$1$x"):
			fmt.Fprint(w, main)
		case strings.HasSuffix(r.URL.Path, "/hash/$dormhash$1$x"):
			fmt.Fprint(w, "room/lamp,3,bbb\r\n")
		case strings.HasSuffix(r.URL.Path, "/resource/"+md5Of(group)):
			fmt.Fprint(w, group)
		default:
			http.NotFound(w, r)
		}
	}, fmt.Sprintf(`, "mirror": %q, "overrides": {"screen/patched": %q, "screen/rescued": %q, "room/lamp": %q}, "added": ["screen/rescued"]`, mirror, patched, added, room))

	want := group + "screen/rescued\r\n"
	state, list := request("/android/hash/$azhash$9$3$397$x", "")
	if state != 200 {
		t.Fatalf("the main list: %d", state)
	}
	line := fmt.Sprintf("splitpack/group_default_res,%d,%s\r\n", len(want), md5Of(want))
	if !strings.HasPrefix(list, line) {
		t.Fatalf("the main list names the official group file: %q, %q expected first", list, line)
	}
	if !strings.Contains(list, fmt.Sprintf("screen/rescued,%d,%s", len("a rescued screen"), md5Of("a rescued screen"))) {
		t.Fatalf("the added bundle is not in the list: %q", list)
	}
	if state, body := request("/android/resource/"+md5Of(want), "bytes=0-"); (state != 200 && state != 206) || body != want {
		t.Fatalf("the group file with the pack: %d %q, %q expected", state, body, want)
	}
	if kept, err := os.ReadFile(filepath.Join(mirror, "android", "resource", md5Of(group))); err != nil || string(kept) != group {
		t.Fatalf("the official group file was not kept in the mirror: %v %q", err, kept)
	}
	if strings.Contains(list, "room/lamp") {
		t.Fatalf("a bundle of another list is in the main one: %q", list)
	}
	if _, dorm := request("/android/hash/$dormhash$1$x", ""); dorm != fmt.Sprintf("room/lamp,%d,%s\r\n", len("a patched piece of a room"), md5Of("a patched piece of a room")) {
		t.Fatalf("the other list with its patched bundle: %q", dorm)
	}
	if _, cv := request("/android/hash/$cvhash$1$x", ""); !strings.Contains(cv, "splitpack/group_default_res,"+fmt.Sprint(len(group))+","+md5Of(group)) {
		t.Fatalf("another list than the main one got the group file changed: %q", cv)
	}

	// made once: the next lists need the official CDN for nothing
	cut()
	before := officialOn.Load()
	if _, again := request("/android/hash/$azhash$9$3$397$x", ""); !strings.HasPrefix(again, line) {
		t.Fatalf("the main list from the mirror, with the official CDN cut off: %q", again)
	}
	if n := officialOn.Load(); n != before {
		t.Fatalf("the group file was asked for again (%d requests)", n-before)
	}
}

// TestLocal_CDN_BasicGroupWithoutTheFile: when the official group file can't
// be had the main list keeps its official line and the pack still goes in it.
func TestLocal_CDN_BasicGroupWithoutTheFile(t *testing.T) {
	dir := t.TempDir()
	added := filepath.Join(dir, "added")
	if err := os.WriteFile(added, []byte("a rescued screen"), 0o644); err != nil {
		t.Fatal(err)
	}
	const main = "splitpack/group_default_res,10,0123456789abcdef0123456789abcdef\nui/a,1,aa\n"
	request, _, _ := cdnOfTest(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/hash/$azhash$9$3$397$x") {
			fmt.Fprint(w, main)
			return
		}
		http.NotFound(w, r)
	}, fmt.Sprintf(`, "overrides": {"screen/rescued": %q}, "added": ["screen/rescued"]`, added))
	state, list := request("/android/hash/$azhash$9$3$397$x", "")
	want := main + fmt.Sprintf("screen/rescued,%d,%s\n", len("a rescued screen"), md5Of("a rescued screen"))
	if state != 200 || list != want {
		t.Fatalf("the main list without the group file: %d %q, %q expected", state, list, want)
	}
}

func TestLocal_AppendBundleNames(t *testing.T) {
	for _, c := range []struct{ group, want string }{
		{"a\r\nb\r\n", "a\r\nb\r\nc\r\n"},
		{"a\nb", "a\nb\nc\n"},
		{"", "b\nc\n"},
	} {
		names := []string{"b", "c"}
		if c.group != "" {
			names = []string{"a", "b", "c"}
		}
		got, _ := appendBundleNames([]byte(c.group), names)
		if string(got) != c.want {
			t.Errorf("appendBundleNames(%q): %q, %q expected", c.group, got, c.want)
		}
	}
}
