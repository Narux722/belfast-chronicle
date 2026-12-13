//go:build !core

package gateway

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// cdnOfTest builds a local CDN with that configuration (the JSON without the
// closing brace or "enabled") in front of a fake official CDN and returns
// how to ask it and how many requests reached the official one.
func cdnOfTest(t *testing.T, official http.HandlerFunc, config string) (request func(path string, rank string) (int, string), officialOn *atomic.Int64, cut func()) {
	t.Helper()
	officialOn = &atomic.Int64{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		officialOn.Add(1)
		official(w, r)
	}))
	t.Cleanup(upstream.Close)
	cfg := filepath.Join(t.TempDir(), "local_cdn.json")
	body := fmt.Sprintf(`{"enabled": true, "upstream": %q%s}`, upstream.URL, config)
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BELFAST_LOCAL_CDN", cfg)
	c := &localCDN{client: http.DefaultClient}
	c.mu.Lock()
	err := c.load()
	c.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(c.serve))
	t.Cleanup(srv.Close)
	request = func(path, rank string) (int, string) {
		req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if rank != "" {
			req.Header.Set("Range", rank)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	return request, officialOn, upstream.Close
}

func md5Of(text string) string {
	sum := md5.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}

// TestLocal_CDN_Mirror: with "mirror", the list and the bundle the official
// CDN served once stay saved and are served again without asking for them
// again, also with the official one cut off; what was never downloaded
// still needs the official one.
func TestLocal_CDN_Mirror(t *testing.T) {
	const bundle = "the official bundle"
	const list = "ui/something,19,xx\n"
	adds := md5Of(bundle)
	mirror := filepath.Join(t.TempDir(), "mirror")
	request, officialOn, cut := cdnOfTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/hash/$azhash$9$3$397$x"):
			fmt.Fprint(w, list)
		case strings.HasSuffix(r.URL.Path, "/resource/"+adds):
			// the game asks with Range: bytes=0- and the CDN answers 206 with everything
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(bundle)-1, len(bundle)))
			w.WriteHeader(http.StatusPartialContent)
			fmt.Fprint(w, bundle)
		case strings.HasSuffix(r.URL.Path, "/resource/"+md5Of("other content")):
			fmt.Fprint(w, "not what its name says")
		default:
			http.NotFound(w, r)
		}
	}, fmt.Sprintf(`, "mirror": %q`, mirror))

	if state, body := request("/android/hash/$azhash$9$3$397$x", ""); state != 200 || body != list {
		t.Fatalf("the list, the first time: %d %q", state, body)
	}
	if state, body := request("/android/resource/"+adds, "bytes=0-"); state != 206 || body != bundle {
		t.Fatalf("the bundle, the first time: %d %q", state, body)
	}
	if n := officialOn.Load(); n != 2 {
		t.Fatalf("requests to the official one the first time: %d, 2 expected", n)
	}
	saved, err := os.ReadFile(filepath.Join(mirror, "android", "resource", adds))
	if err != nil || string(saved) != bundle {
		t.Fatalf("the bundle was not left in the mirror: %v %q", err, saved)
	}

	// a bundle whose contents are not those of its name is not saved
	other := md5Of("other content")
	request("/android/resource/"+other, "bytes=0-")
	if _, err := os.Stat(filepath.Join(mirror, "android", "resource", other)); err == nil {
		t.Fatal("a bundle with contents other than its md5's was saved")
	}
	before := officialOn.Load()

	// the second time it comes from the mirror, without asking the official one anything
	if state, body := request("/android/hash/$azhash$9$3$397$x", ""); state != 200 || body != list {
		t.Fatalf("the list, from the mirror: %d %q", state, body)
	}
	if state, body := request("/android/resource/"+adds, "bytes=0-"); (state != 200 && state != 206) || body != bundle {
		t.Fatalf("the bundle, from the mirror: %d %q", state, body)
	}
	if n := officialOn.Load(); n != before {
		t.Fatalf("with the list and the bundle in the mirror the official one was asked anyway (%d more requests)", n-before)
	}

	// and with the official one cut off
	cut()
	if state, body := request("/android/hash/$azhash$9$3$397$x", ""); state != 200 || body != list {
		t.Fatalf("the list, with the official one cut off: %d %q", state, body)
	}
	if state, body := request("/android/resource/"+adds, ""); state != 200 || body != bundle {
		t.Fatalf("the bundle, with the official one cut off: %d %q", state, body)
	}
	if state, _ := request("/android/resource/"+md5Of("never downloaded"), ""); state != http.StatusBadGateway {
		t.Fatalf("a bundle not in the mirror, with the official one cut off: %d, 502 expected", state)
	}
}

// TestLocal_CDN_MirrorWithPatches: on the list saved in the mirror the lines
// of the patched bundles still go.
func TestLocal_CDN_MirrorWithPatches(t *testing.T) {
	dir := t.TempDir()
	patch := filepath.Join(dir, "scripts64")
	if err := os.WriteFile(patch, []byte("patched scripts"), 0o644); err != nil {
		t.Fatal(err)
	}
	mirror := filepath.Join(dir, "mirror")
	list := filepath.Join(mirror, "android", "hash", "$azhash$9$3$397$x")
	if err := os.MkdirAll(filepath.Dir(list), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(list, []byte("scripts64,10,aaaa\nui/something,19,xx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	request, officialOn, _ := cdnOfTest(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		fmt.Sprintf(`, "mirror": %q, "overrides": {"scripts64": %q}`, mirror, patch))
	want := fmt.Sprintf("scripts64,15,%s\nui/something,19,xx\n", md5Of("patched scripts"))
	if state, body := request("/android/hash/$azhash$9$3$397$x", ""); state != 200 || body != want {
		t.Fatalf("the mirror's list with the patch: %d %q, %q expected", state, body, want)
	}
	if n := officialOn.Load(); n != 0 {
		t.Fatalf("the official one was asked for a list that is in the mirror (%d requests)", n)
	}
}

// TestLocal_CDN_FilesOfTheClient: with "client_files", a bundle of a client's
// files folder is served by its md5 without asking the official one; one
// whose contents are not what its list says is not served.
func TestLocal_CDN_FilesOfTheClient(t *testing.T) {
	files := filepath.Join(t.TempDir(), "files")
	put := func(name, contents string) {
		path := filepath.Join(files, "AssetBundles", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const good, changed = "a bundle the client downloaded", "changed after it was listed!!"
	put("ui/good", good)
	put("painting/changed", changed)
	lists := map[string]string{
		"hashes.csv":          fmt.Sprintf("ui/good,%d,%s\r\nui/missing,5,%s\r\n", len(good), md5Of(good), md5Of("missing")),
		"hashes-painting.csv": fmt.Sprintf("painting/changed,%d,%s\n", len(changed), md5Of("what the list said............")),
	}
	for name, text := range lists {
		if err := os.WriteFile(filepath.Join(files, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	request, officialOn, _ := cdnOfTest(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		fmt.Sprintf(`, "client_files": %q`, files))

	if state, body := request("/android/resource/"+md5Of(good), "bytes=0-"); (state != 200 && state != 206) || body != good {
		t.Fatalf("a bundle of the client's files: %d %q", state, body)
	}
	if n := officialOn.Load(); n != 0 {
		t.Fatalf("the official one was asked for a bundle that is in the client's files (%d requests)", n)
	}
	for _, adds := range []string{md5Of("what the list said............"), md5Of("missing")} {
		if state, body := request("/android/resource/"+adds, ""); state == 200 && body != "" {
			t.Fatalf("a bundle that does not have that md5 or is not there was served: %q", body)
		}
	}
	if n := officialOn.Load(); n != 2 {
		t.Fatalf("what the client's files do not have right goes to the official one: %d requests, 2 expected", n)
	}
}

// TestLocal_CDN_MirrorKeepsToItsDirectories: a name of dots only or with
// ".." in it is not a request the mirror keeps, so it never reads or
// writes out of its platform's directories; the other names still are.
func TestLocal_CDN_MirrorKeepsToItsDirectories(t *testing.T) {
	m := &cdnMirror{dir: t.TempDir()}
	for _, path := range []string{
		"/android/hash/..", "/android/hash/.", "/android/hash/...",
		"/android/resource/..", "/android/hash/a..b", "/android/resource/..x",
	} {
		if file := m.file(path); file != "" {
			t.Errorf("%s is kept in the mirror, as %s", path, file)
		}
	}
	for _, path := range []string{"/android/hash/$azhash$9$3$397$x", "/android/resource/" + md5Of("x"), "/android/hash/v.1"} {
		if m.file(path) == "" {
			t.Errorf("%s is not kept in the mirror", path)
		}
	}

	// a list asked by "..": relayed, and nothing written in the mirror
	mirror := filepath.Join(t.TempDir(), "mirror")
	request, _, _ := cdnOfTest(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ui/something,19,xx\n")
	}, fmt.Sprintf(`, "mirror": %q`, mirror))
	if state, _ := request("/android/hash/..", ""); state != 200 {
		t.Fatalf("the list asked by \"..\": %d, relayed (200) expected", state)
	}
	if _, err := os.Stat(filepath.Join(mirror, "android")); err == nil {
		t.Fatal("a list asked by \"..\" was written in the mirror")
	}
}

// TestLocal_CDN_LocalAsset: the back-office gets a bundle of the client's
// files, also under the name the game's OBB gives it, and a list of the mirror without the official CDN, and is told when
// neither is there or the local CDN is off.
func TestLocal_CDN_LocalAsset(t *testing.T) {
	dir := t.TempDir()
	put := func(path, contents string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const icon, packed, list = "an icon of the game's package", "an icon as the OBB names it", "props/1,29,x\n"
	put(filepath.Join(dir, "files", "AssetBundles", "props", "1"), icon)
	put(filepath.Join(dir, "files", "AssetBundles", "props", "2.ys"), packed)
	put(filepath.Join(dir, "files", "AssetBundles", "props", "3.ys"), "not what the list says")
	put(filepath.Join(dir, "files", "hashes.csv"), fmt.Sprintf("props/1,%d,%s\r\nprops/2,%d,%s\r\nprops/3,%d,%s\r\n",
		len(icon), md5Of(icon), len(packed), md5Of(packed), len("not what the list says"), md5Of("another")))
	put(filepath.Join(dir, "mirror", "android", "hash", "$azhash$9$4$82$x"), list)
	for _, enabled := range []bool{true, false} {
		cfg := filepath.Join(dir, fmt.Sprintf("local_cdn_%t.json", enabled))
		put(cfg, fmt.Sprintf(`{"enabled": %t, "upstream": "http://127.0.0.1:1", "client_files": %q, "mirror": %q}`,
			enabled, filepath.Join(dir, "files"), filepath.Join(dir, "mirror")))
		t.Setenv("BELFAST_LOCAL_CDN", cfg)
		c := &localCDN{client: http.DefaultClient}
		for file, want := range map[string]string{
			"resource/" + md5Of(icon):      icon,
			"resource/" + md5Of(packed):    packed,
			"resource/" + md5Of("another"): "",
			"hash/$azhash$9$4$82$x":        list,
			"resource/" + md5Of("missing"): "",
			"hash/..":                      "",
		} {
			if !enabled {
				want = ""
			}
			if data, ok := c.localAsset(file); ok != (want != "") || string(data) != want {
				t.Errorf("enabled %t, %s: %q %t, want %q", enabled, file, data, ok, want)
			}
		}
	}
}

// TestLocal_CDN_Pictures: a picture (Juustagram's, the notices') is kept the
// first time and served from the mirror after it, whatever its name has; one
// the official CDN doesn't have isn't kept, and a name can't leave the
// folder.
func TestLocal_CDN_Pictures(t *testing.T) {
	const picture = "a picture"
	const name = "chicheng_1%24Ikb5FUtHpU%5EtPE5bY%5Emz%40xnNrO%40hzuA.png"
	mirror := filepath.Join(t.TempDir(), "mirror")
	request, officialOn, cut := cdnOfTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/pic/"+name {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, picture)
	}, fmt.Sprintf(`, "mirror": %q`, mirror))
	if state, body := request("/pic/"+name, ""); state != 200 || body != picture {
		t.Fatalf("the first time: %d %q", state, body)
	}
	if state, _ := request("/pic/other.png", ""); state != 404 {
		t.Fatalf("a picture nobody has: %d", state)
	}
	if _, err := os.Stat(filepath.Join(mirror, "pic", "other.png")); err == nil {
		t.Fatal("kept a picture that doesn't exist")
	}
	before := officialOn.Load()
	cut()
	if state, body := request("/pic/"+name, ""); state != 200 || body != picture || officialOn.Load() != before {
		t.Fatalf("from the mirror: %d %q", state, body)
	}
	// and were a name to get past cdnPicture, the folder is as far as it goes
	kept := &cdnMirror{dir: mirror}
	for _, name := range []string{"../secret.png", "../../secret.png", "/secret.png", "a/../../../secret.png"} {
		if rel, err := filepath.Rel(filepath.Join(mirror, "pic"), kept.pictureFile(name)); err != nil || strings.HasPrefix(rel, "..") {
			t.Errorf("%s is kept at %s", name, kept.pictureFile(name))
		}
	}
	for _, path := range []string{"/pic/..%2Fsecret.png", "/pic/a%5Cb.png", "/pic/...png", "/pic/a/b.png", "/pic/x.exe"} {
		if got := cdnPicture(path); got != "" {
			t.Errorf("%s names %q", path, got)
		}
	}
}
