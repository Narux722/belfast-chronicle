//go:build !core

package gateway

// The local CDN's own copy of what the official CDN serves, so that a client
// needs the official one only for what was never downloaded here.
//
//   - "mirror": a directory where the hash lists and the bundles relayed from
//     the official CDN are kept (<mirror>/<platform>/hash/<version> and
//     .../resource/<md5>) and served back from. A list is named after its
//     content's version and a bundle after its md5, so a copy never goes
//     stale.
//     The pictures of Juustagram and of the notices (/pic/<name>) are kept
//     too, in <mirror>/pic.
//   - "client_files": a copy of a client's files directory (its AssetBundles
//     and hashes*.csv). Its bundles are served by their md5 like the mirror's:
//     what a client of that version downloaded once, another installation
//     downloads from here. The assets folder of the game's OBB works the same
//     (its bundles end in ".ys"): what comes in it, the official CDN doesn't have.
//
// The order is the overrides, then these, then the official CDN.

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/ggmolly/belfast/internal/logger"
)

// cdnPath is a request the mirror keeps: /<platform>/hash/<version> or
// /<platform>/resource/<md5>.
var cdnPath = regexp.MustCompile(`^/([a-z0-9]+)/(hash|resource)/([A-Za-z0-9$._-]+)$`)

// cdnRequest is a request's platform, kind and name when the mirror keeps
// it, nil for another one. A name of dots only or with ".." in it is
// refused: a name never leads out of its directory.
func cdnRequest(path string) []string {
	match := cdnPath.FindStringSubmatch(path)
	if match == nil || strings.Contains(match[3], "..") || strings.Trim(match[3], ".") == "" {
		return nil
	}
	return match
}

// cdnPicturePath is a picture's request, its name as the address writes it.
var cdnPicturePath = regexp.MustCompile(`^/pic/([A-Za-z0-9._%~$@!()+-]+\.(?:png|jpg|jpeg))$`)

// cdnPicture is the name of the picture an escaped path asks for, "" for
// another path. A name never leads out of its directory.
func cdnPicture(path string) string {
	match := cdnPicturePath.FindStringSubmatch(path)
	if match == nil || strings.Contains(match[1], "..") || strings.Contains(strings.ToLower(match[1]), "%2f") || strings.Contains(strings.ToLower(match[1]), "%5c") {
		return ""
	}
	return match[1]
}

// clientFile is a bundle of a client's files directory, by its md5.
type clientFile struct {
	path string
	size int64
}

// cdnMirror is the mirror directory and the client files' index.
type cdnMirror struct {
	dir string // "" without a mirror

	filesDir string                // the client files the index was made of
	files    map[string]clientFile // by md5
	checked  *sync.Map             // md5 -> string: the file with that md5, "" without one
}

// obbExt is what the game's OBB adds to the names of the bundles it carries.
const obbExt = ".ys"

// newCDNMirror is the mirror of a config (paths relative to base). The
// client files' lists are read again only when their directory changed:
// previous is the mirror in use, which readers may still hold.
func newCDNMirror(cfg localCDNConfig, base string, previous *cdnMirror) *cdnMirror {
	abs := func(path string) string {
		if path == "" || filepath.IsAbs(path) {
			return path
		}
		return filepath.Join(base, path)
	}
	m := &cdnMirror{dir: abs(cfg.Mirror), filesDir: abs(cfg.ClientFiles), checked: &sync.Map{}}
	if m.filesDir == "" {
		return m
	}
	if previous != nil && previous.filesDir == m.filesDir {
		m.files, m.checked = previous.files, previous.checked
		return m
	}
	filesDir := m.filesDir
	lists, _ := filepath.Glob(filepath.Join(filesDir, "hashes*.csv"))
	files := map[string]clientFile{}
	for _, list := range lists {
		file, err := os.Open(list)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			// name,size,md5
			parts := strings.Split(strings.TrimSpace(scanner.Text()), ",")
			if len(parts) != 3 || len(parts[2]) != 32 {
				continue
			}
			size, err := strconv.ParseInt(parts[1], 10, 64)
			if err != nil {
				continue
			}
			files[parts[2]] = clientFile{path: filepath.Join(filesDir, "AssetBundles", filepath.FromSlash(parts[0])), size: size}
		}
		file.Close()
	}
	m.files = files
	logger.LogEvent("LocalCDN", "Mirror", "client files "+filesDir+": "+strconv.Itoa(len(files))+" bundles in "+strconv.Itoa(len(lists))+" lists", logger.LOG_LEVEL_INFO)
	return m
}

// on tells whether anything is mirrored.
func (m *cdnMirror) on() bool { return m.dir != "" || len(m.files) > 0 }

// file is where the mirror keeps the copy of a request's answer, "" for a
// request it doesn't keep.
func (m *cdnMirror) file(path string) string {
	if m.dir == "" || cdnRequest(path) == nil {
		return ""
	}
	// cleaned from the root, the name can't leave the mirror's folder whatever
	// the request's format lets through
	return filepath.Join(m.dir, filepath.Clean("/"+strings.TrimPrefix(path, "/")))
}

// list is the mirror's copy of a hash list.
func (m *cdnMirror) list(path string) ([]byte, bool) {
	file := m.file(path)
	if file == "" {
		return nil, false
	}
	body, err := os.ReadFile(file)
	return body, err == nil
}

// storeList keeps a hash list as the official CDN served it.
func (m *cdnMirror) storeList(path string, body []byte) {
	if file := m.file(path); file != "" {
		writeNew(file, func(w io.Writer) (bool, error) {
			_, err := w.Write(body)
			return err == nil, err
		})
	}
}

// resource is the local file with the bundle of that md5, "" without one:
// the mirror's copy, or a client file whose content has that md5 (checked
// the first time it is asked for).
func (m *cdnMirror) resource(path, sum string) string {
	if file := m.file(path); file != "" {
		if _, err := os.Stat(file); err == nil {
			return file
		}
	}
	entry, ok := m.files[sum]
	if !ok {
		return ""
	}
	if path, seen := m.checked.Load(sum); seen {
		return path.(string)
	}
	path = ""
	for _, name := range []string{entry.path, entry.path + obbExt} {
		if info, err := os.Stat(name); err == nil && info.Size() == entry.size {
			if got, _, err := fileMD5(name); err == nil && got == sum {
				path = name
				break
			}
		}
	}
	m.checked.Store(sum, path)
	return path
}

// LocalAsset is a file of the game's resource server the local CDN has
// without asking the official one: a bundle ("resource/<md5>") or a hash list
// ("hash/<version>"), from the mirror or the client files.
func LocalAsset(file string) ([]byte, bool) { return cdn.localAsset(file) }

func (c *localCDN) localAsset(file string) ([]byte, bool) {
	cfg, _, _, _, mirror := c.snapshot()
	if !cfg.Enabled || mirror == nil {
		return nil, false
	}
	path := "/android/" + file
	sum, bundle := strings.CutPrefix(file, "resource/")
	if !bundle {
		return mirror.list(path)
	}
	local := mirror.resource(path, sum)
	if local == "" {
		return nil, false
	}
	data, err := os.ReadFile(local)
	return data, err == nil
}

// relayResource sends a bundle the official CDN answered with to the client
// and, when it is the whole bundle and its content has the md5 it was asked
// by, keeps a copy.
func (m *cdnMirror) relayResource(w http.ResponseWriter, r *http.Request, resp *http.Response, path, sum string) {
	file := m.file(path)
	whole := resp.StatusCode == http.StatusOK ||
		(resp.StatusCode == http.StatusPartialContent && strings.HasPrefix(resp.Header.Get("Content-Range"), "bytes 0-") && r.Header.Get("Range") == "bytes=0-")
	if file == "" || !whole || resp.Header.Get("Content-Encoding") != "" {
		_, _ = io.Copy(w, resp.Body)
		return
	}
	writeNew(file, func(copy io.Writer) (bool, error) {
		hash := md5.New()
		_, err := io.Copy(io.MultiWriter(w, copy, hash), resp.Body)
		return err == nil && hex.EncodeToString(hash.Sum(nil)) == sum, nil
	})
}

// writeNew writes a file through a temporary one beside it, kept only when
// fill says its content is good. An existing file stays: its name tells its
// content.
func writeNew(file string, fill func(io.Writer) (bool, error)) {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		fill(io.Discard)
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".*.part")
	if err != nil {
		fill(io.Discard)
		return
	}
	good, err := fill(tmp)
	if cerr := tmp.Close(); cerr != nil {
		good = false
	}
	if err != nil || !good {
		os.Remove(tmp.Name())
		return
	}
	if _, err := os.Stat(file); err == nil {
		os.Remove(tmp.Name())
		return
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		os.Remove(tmp.Name())
	}
}

// pictureFile is where a picture is kept. cdnPicture already refuses a name
// that leads elsewhere; cleaned from the root, it can't whatever it is.
func (m *cdnMirror) pictureFile(name string) string {
	return filepath.Join(m.dir, "pic", filepath.Clean("/"+name))
}

// picture is a kept picture's file, "" when there is none.
func (m *cdnMirror) picture(name string) string {
	if name == "" || m.dir == "" {
		return ""
	}
	file := m.pictureFile(name)
	if info, err := os.Stat(file); err != nil || info.IsDir() || info.Size() == 0 {
		return ""
	}
	return file
}

// relayPicture sends a picture of the official CDN and keeps it when it came
// whole.
func (m *cdnMirror) relayPicture(w http.ResponseWriter, resp *http.Response, name string) {
	if m.dir == "" || resp.StatusCode != http.StatusOK || resp.ContentLength <= 0 || resp.Header.Get("Content-Encoding") != "" {
		_, _ = io.Copy(w, resp.Body)
		return
	}
	writeNew(m.pictureFile(name), func(file io.Writer) (bool, error) {
		n, err := io.Copy(io.MultiWriter(w, file), resp.Body)
		return n == resp.ContentLength, err
	})
}
