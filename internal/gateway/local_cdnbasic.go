//go:build !core

package gateway

// The pack's bundles in the client's basic download.
//
// A fresh client may install with only its "basic assets": the bundles named
// by splitpack/group_default_res that its OBB lacks or holds an older version
// of. Everything else comes later, a little at a time and in list order,
// while the game runs. The added bundles are at the end of the main list and
// the server tables file is read when the client's Lua starts, so a client
// installed that way starts without them. The local CDN appends the
// overrides' names to that group file and lists it with its new size and
// md5: the basic download then takes the pack's bundles too.

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ggmolly/belfast/internal/logger"
)

// basicGroup is the group file of the bundles a client downloads before it
// starts.
const basicGroup = "splitpack/group_default_res"

// cdnBasic is the group file made for the overrides being served.
type cdnBasic struct {
	mu   sync.Mutex // one maker at a time: it may ask the official CDN
	key  string     // the official file's md5 and the names it was made for
	file atomic.Pointer[cdnOverride]
}

// withBasicGroup returns the overrides with the group file that names the
// main list's own (the ones it has and the added ones), when path is the main
// list and the list names that file. An override of another list (a bundle of
// the Private Quarters, of a map) stays out: the client looks for the group's
// names in the main list, and that bundle comes with its own list. Without the
// official file (not kept here and the official CDN doesn't give it) the
// overrides stay as they are: the client then gets the pack's bundles after
// its basic download, as before.
func (c *localCDN) withBasicGroup(path string, list []byte, cfg localCDNConfig, overrides map[string]*cdnOverride, added map[string]bool, mirror *cdnMirror) map[string]*cdnOverride {
	if len(overrides) == 0 || !strings.Contains(path, "$azhash$") {
		return overrides
	}
	match := cdnRequest(path)
	official := listedMD5(list, basicGroup)
	if match == nil || official == "" {
		return overrides
	}
	listed := listedNames(list)
	names := make([]string, 0, len(overrides))
	for name := range overrides {
		if name != basicGroup && (added[name] || listed[name]) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	key := official + "\n" + strings.Join(names, "\n")

	c.basic.mu.Lock()
	if c.basic.key != key {
		body, err := c.officialResource(match[1], official, cfg, mirror)
		if err != nil {
			c.basic.mu.Unlock()
			logger.LogEvent("LocalCDN", "Basic", basicGroup+": "+err.Error()+": the pack's bundles come after the client's basic download", logger.LOG_LEVEL_WARN)
			return overrides
		}
		data, appended := appendBundleNames(body, names)
		sum := md5.Sum(data)
		file := &cdnOverride{name: basicGroup, size: int64(len(data)), md5: hex.EncodeToString(sum[:]), data: data}
		c.basic.key = key
		c.basic.file.Store(file)
		logger.LogEvent("LocalCDN", "Basic", fmt.Sprintf("%s: %d bundle(s) of the pack added to the client's basic download (md5 %s)", basicGroup, appended, file.md5), logger.LOG_LEVEL_INFO)
	}
	file := c.basic.file.Load()
	c.basic.mu.Unlock()

	out := make(map[string]*cdnOverride, len(overrides)+1)
	for name, o := range overrides {
		out[name] = o
	}
	out[basicGroup] = file
	return out
}

// basicFile is the group file served for that md5, nil for another one.
func (c *localCDN) basicFile(sum string) *cdnOverride {
	if file := c.basic.file.Load(); file != nil && file.md5 == sum {
		return file
	}
	return nil
}

// officialResource is the official bundle of that md5: the mirror's or the
// client files' copy, else the official CDN's, kept in the mirror.
func (c *localCDN) officialResource(platform, sum string, cfg localCDNConfig, mirror *cdnMirror) ([]byte, error) {
	path := "/" + platform + "/resource/" + sum
	if file := mirror.resource(path, sum); file != "" {
		if data, err := os.ReadFile(file); err == nil && md5Hex(data) == sum {
			return data, nil
		}
	}
	resp, err := c.client.Get(cfg.Upstream + path)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the official CDN answered %s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if md5Hex(data) != sum {
		return nil, fmt.Errorf("the official CDN's file has another md5 than the listed one")
	}
	if file := mirror.file(path); file != "" {
		writeNew(file, func(w io.Writer) (bool, error) {
			_, err := w.Write(data)
			return err == nil, err
		})
	}
	return data, nil
}

// listedNames are the bundles a hash list names.
func listedNames(list []byte) map[string]bool {
	names := map[string]bool{}
	for _, line := range bytes.Split(list, []byte("\n")) {
		if name, _, ok := bytes.Cut(line, []byte(",")); ok {
			names[string(name)] = true
		}
	}
	return names
}

// listedMD5 is the md5 a hash list gives a bundle, "" when it doesn't name it.
func listedMD5(list []byte, name string) string {
	prefix := []byte(name + ",")
	for _, line := range bytes.Split(list, []byte("\n")) {
		if !bytes.HasPrefix(line, prefix) {
			continue
		}
		parts := strings.Split(strings.TrimSpace(string(line)), ",")
		if len(parts) == 3 {
			return parts[2]
		}
	}
	return ""
}

// appendBundleNames appends to a group file, one per line and with its own
// line ending, the names it doesn't have yet; it returns how many.
func appendBundleNames(group []byte, names []string) ([]byte, int) {
	newline := "\n"
	if bytes.Contains(group, []byte("\r\n")) {
		newline = "\r\n"
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(group), "\n") {
		have[strings.TrimSpace(line)] = true
	}
	out := append([]byte(nil), group...)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, newline...)
	}
	appended := 0
	for _, name := range names {
		if !have[name] {
			out = append(out, name+newline...)
			appended++
		}
	}
	return out, appended
}

func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}
