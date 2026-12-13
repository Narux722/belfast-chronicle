//go:build !core

package gateway

// Local asset CDN (local, 2026-11-30): what lets the client load patched bundles.
//
// At every start the client downloads the bundle list of its version
// (<cdn>/android/hash/<version>, lines "name,size,md5") and repairs any bundle
// whose md5 differs, so a patched scripts32/scripts64 is replaced by the
// official one. With data/<region>/server/local_cdn.json enabled, SC_10801's
// cdn_list points the client at this server (public_url, http://10.0.2.2:<port>
// on an emulator), which relays everything to the official CDN except:
//   - the hash lists, where the lines of the "overrides" bundles get their
//     local file's size and md5;
//   - /android/resource/<md5> of an override, served from the local file;
//   - the "added" bundles (2026-12-02: screens rescued from older
//     official lists):
//     overrides the client's list doesn't name, appended as new lines to the
//     main list ($azhash$) so the game downloads them like any other bundle;
//   - "server_tables": a file the server makes itself, listed like an added
//     bundle: what it changes in the client's tables (game.ClientTablesFile),
//     which a client mod reads at start. The game then follows a change of
//     rotation or of a rule without anything rebuilt on the client side;
//   - "mirror" and "client_files": what the official CDN served is kept and
//     served back, and so are the bundles of a client's files directory, so
//     the official CDN is asked only for what is not here (local_cdnmirror.go);
//   - "rotations": a directory with a folder per rotation, the bundles and
//     the table rows the client gets only while that rotation runs
//     (local_cdnrotation.go);
//   - the group file of the client's basic download, with the overrides'
//     names appended, so a fresh client that installs only its basic assets
//     gets the pack before it starts (local_cdnbasic.go).
//
// It listens on 127.0.0.1 only. The config and the override files are
// reloaded when they change: a tool may edit the overrides
// while the server runs. The config is looked at on every request and the
// override files, which are many, at most every cdnRecheck while requests
// keep coming: a request after a quiet while always sees the files as they
// are. cdn_list is only sent while it is up, so a disabled or
// failed local CDN leaves the client on the official one.

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ggmolly/belfast/internal/game"
	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/region"
	"google.golang.org/protobuf/proto"
)

const localCDNFile = "local_cdn.json"

// cdnRecheck is how often the override files are compared with the ones that
// were loaded while requests keep coming.
const cdnRecheck = 2 * time.Second

type localCDNConfig struct {
	Enabled   bool              `json:"enabled"`
	Listen    string            `json:"listen"`
	PublicURL string            `json:"public_url"`
	Upstream  string            `json:"upstream"`
	Overrides map[string]string `json:"overrides"`
	Added     []string          `json:"added"`
	// ServerTables names the file of the server's table changes in the
	// bundle list ("servidor/tablas"); "" leaves it out
	ServerTables string `json:"server_tables"`
	// Mirror is the directory where what the official CDN serves is kept
	// and served back from; "" keeps nothing
	Mirror string `json:"mirror"`
	// ClientFiles is a copy of a client's files directory (AssetBundles and
	// hashes*.csv) whose bundles are served by their md5; "" for none
	ClientFiles string `json:"client_files"`
	// Rotations is a directory with a folder per rotation: the bundles and
	// the table rows the client gets only while that rotation runs; "" for
	// none
	Rotations string `json:"rotations"`
	// BuiltFor is the rotation the client's tables were built for
	// (written along with the patched bundles)
	BuiltFor *struct {
		Rotation    string `json:"rotation"`
		Generation  string `json:"generation"`
		ActivatedAt string `json:"activated_at"`
		ResumedAt   string `json:"resumed_at"`
		Built       string `json:"built,omitempty"` // when, informative
	} `json:"built_for,omitempty"`
}

type cdnOverride struct {
	name, path string
	size       int64
	md5        string
	data       []byte // a file the server makes itself: no path
}

// serverTablesFile makes the file of the server's table changes; bundles are
// the overrides' names and rows the running rotation's own.
var serverTablesFile = func(bundles []string, rows game.ClientRows) ([]byte, error) {
	game.WaitDataLoaded() // this starts before the game server loads its tables
	return game.ClientTablesFile(time.Now(), bundles, rows)
}

type localCDN struct {
	mu        sync.Mutex
	cfg       localCDNConfig
	overrides map[string]*cdnOverride // by bundle name
	byMD5     map[string]*cdnOverride
	added     map[string]bool // overrides appended to the main list
	tables    *cdnOverride    // the server tables file, made once
	tablesKey string          // what it was made for
	listed    bool            // the server tables file is in what load made
	// tablesDay is the server day the server tables file was made on: what
	// the server derives for the game (the open activities, their rate_tip
	// and PT) is that day's, so a new day (or "$ day") makes it again
	tablesDay string
	rotation  cdnRotation // what the running rotation's folder gives
	mirror    *cdnMirror  // what is kept of the official CDN, never nil once loaded
	basic     cdnBasic    // the group file of the basic download, with the pack in it
	sig       string
	cfgStamp  fileStamp        // the config file when the files were last compared
	checked   time.Time        // when they were
	clock     func() time.Time // nil: the system's
	running   atomic.Bool
	client    *http.Client
}

// fileStamp tells a file from another version of itself.
type fileStamp struct {
	size, time int64
	found      bool
}

func stampOf(path string) fileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{size: info.Size(), time: info.ModTime().UnixNano(), found: true}
}

func (c *localCDN) now() time.Time {
	if c.clock != nil {
		return c.clock()
	}
	return time.Now()
}

var cdn = &localCDN{client: &http.Client{Timeout: 15 * time.Minute}}

// localCDNPath is the config file: $BELFAST_LOCAL_CDN when set (a second,
// test server with its own port and overrides next to the main one), else
// the region's server/local_cdn.json, else the client pack's
// (gamedata.LocalCDNConfigPath).
func localCDNPath() string { return gamedata.LocalCDNConfigPath() }

// overrideNames are the names of the bundles served from local files, sorted.
func overrideNames(cfg localCDNConfig) []string {
	names := make([]string, 0, len(cfg.Overrides))
	for name := range cfg.Overrides {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// LocalCDNClient is what local_cdn.json gives the server tables file (nothing
// without the file): the bundles served from local files and the rows of
// the running rotation.
func LocalCDNClient() ([]string, game.ClientRows, error) {
	raw, err := os.ReadFile(localCDNPath())
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var cfg localCDNConfig
	if err := gamedata.DecodeStrict(raw, &cfg); err != nil {
		return nil, nil, err
	}
	rotation, err := readRotation(cfg, filepath.Dir(localCDNPath()))
	if err != nil {
		return nil, nil, err
	}
	names := overrideNames(cfg)
	for name := range rotation.files {
		if _, common := cfg.Overrides[name]; !common {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, rotation.rows, nil
}

// signature describes the config and the override files on disk.
func (c *localCDN) signature() string { return c.signatureOf(stampOf) }

// signatureOf describes the config and the override files as look sees them.
func (c *localCDN) signatureOf(look func(path string) fileStamp) string {
	paths := []string{}
	for _, o := range c.overrides {
		if o.data == nil { // a file the server makes is not on disk
			paths = append(paths, o.path)
		}
	}
	sort.Strings(paths)
	var b strings.Builder
	fixed := []string{localCDNPath()}
	if c.rotation.want != "" {
		// the rotation's folder appearing and its rows changing are changes too
		fixed = append(fixed, c.rotation.want, c.rotation.tablesPath())
	}
	for _, p := range append(fixed, paths...) {
		if st := look(p); st.found {
			fmt.Fprintf(&b, "%s|%d|%d;", p, st.size, st.time)
		} else {
			fmt.Fprintf(&b, "%s|-;", p)
		}
	}
	return b.String()
}

func fileMD5(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := md5.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// load reads the config and hashes the override files that are new or
// changed since they were last hashed (local_cdnsums.go); c.mu is held.
func (c *localCDN) load() error {
	// taken before the files are read: a change made meanwhile is seen at
	// the next request
	stamp, now := stampOf(localCDNPath()), c.now()
	raw, err := os.ReadFile(localCDNPath())
	if os.IsNotExist(err) {
		c.cfg, c.overrides, c.byMD5, c.added, c.rotation = localCDNConfig{}, nil, nil, nil, cdnRotation{}
		c.mirror = newCDNMirror(c.cfg, "", nil)
		c.sig, c.cfgStamp, c.checked, c.listed = c.signature(), stamp, now, false
		return nil
	}
	if err != nil {
		return err
	}
	var cfg localCDNConfig
	if err := gamedata.DecodeStrict(raw, &cfg); err != nil {
		return err
	}
	if cfg.Upstream == "" {
		cfg.Upstream = AssetCDN[region.Current()]
	}
	sums := readCDNSums(cdnSumsPath())
	overrides, byMD5 := map[string]*cdnOverride{}, map[string]*cdnOverride{}
	for name, path := range cfg.Overrides {
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(localCDNPath()), path)
		}
		sum, size, err := sums.of(path)
		if err != nil {
			return fmt.Errorf("override %s: %w", name, err)
		}
		o := &cdnOverride{name: name, path: path, size: size, md5: sum}
		overrides[name], byMD5[sum] = o, o
	}
	added := map[string]bool{}
	for _, name := range cfg.Added {
		if _, ok := overrides[name]; !ok {
			return fmt.Errorf("added bundle %s has no override file", name)
		}
		added[name] = true
	}
	// the running rotation's own bundles, over the common ones
	rotation, err := readRotation(cfg, filepath.Dir(localCDNPath()))
	if err != nil {
		return err
	}
	if err := overRotation(rotation, overrides, byMD5, sums); err != nil {
		return err
	}
	sums.save()
	c.cfg, c.overrides, c.byMD5, c.added, c.rotation = cfg, overrides, byMD5, added, rotation
	c.mirror = newCDNMirror(cfg, filepath.Dir(localCDNPath()), c.mirror)
	// the loaded state is of the files as they were before they were read:
	// one changed since then differs from it at the next check
	sums.seen[localCDNPath()] = stamp
	c.sig = c.signatureOf(func(path string) fileStamp {
		if seen, ok := sums.seen[path]; ok {
			return seen
		}
		return stampOf(path)
	})
	c.cfgStamp, c.checked, c.listed = stamp, now, false
	names := make([]string, 0, len(overrides))
	for name, o := range overrides {
		names = append(names, fmt.Sprintf("%s md5 %s", name, o.md5))
	}
	sort.Strings(names)
	if len(names) == 0 {
		names = []string{"none (lists pass unchanged)"}
	}
	if len(added) > 0 {
		// hundreds of rescued screens: the count, not each md5
		names = []string{fmt.Sprintf("%d bundles (%d added to the main list)", len(overrides), len(added))}
	}
	logger.LogEvent("LocalCDN", "Load", "overrides: "+strings.Join(names, ", "), logger.LOG_LEVEL_INFO)
	switch {
	case rotation.want == "":
	case !rotation.found:
		logger.LogEvent("LocalCDN", "Rotation", fmt.Sprintf("rotation %s has no folder (%s): the client keeps the common bundles and rows", rotation.id, rotation.want), logger.LOG_LEVEL_WARN)
	default:
		logger.LogEvent("LocalCDN", "Rotation", fmt.Sprintf("rotation %s: %d bundle(s) and %d table row(s) of its own", rotation.id, len(rotation.files), rotation.rowCount()), logger.LOG_LEVEL_INFO)
		if rotation.rowCount() > 0 && cfg.ServerTables == "" {
			logger.LogEvent("LocalCDN", "Rotation", "the rotation's table rows travel in the server tables file: without server_tables the client doesn't get them", logger.LOG_LEVEL_WARN)
		}
	}
	return nil
}

// snapshot reloads when the files changed and returns the current state.
// Every call looks at the config file; the override files are compared with
// the loaded ones when the config changed or the last comparison is
// cdnRecheck old.
func (c *localCDN) snapshot() (localCDNConfig, map[string]*cdnOverride, map[string]*cdnOverride, map[string]bool, *cdnMirror) {
	stamp := stampOf(localCDNPath()) // before the lock: the requests don't queue for it
	c.mu.Lock()
	defer c.mu.Unlock()
	if now := c.now(); stamp != c.cfgStamp || now.Sub(c.checked) >= cdnRecheck {
		c.cfgStamp, c.checked = stamp, now
		if c.signature() != c.sig {
			if err := c.load(); err != nil {
				logger.LogEvent("LocalCDN", "Load", err.Error()+" (keeping the previous overrides)", logger.LOG_LEVEL_ERROR)
				c.sig, c.cfgStamp, c.checked = c.signature(), stamp, now
			}
		}
	}
	if day := c.now().In(region.Zone()).Format(time.DateOnly); day != c.tablesDay {
		c.tablesDay, c.listed = day, false
	}
	if !c.listed {
		// once for what a load made and once a server day: the file's key is
		// the overrides' names and the day
		c.withServerTables()
		c.listed = true
	}
	if c.mirror == nil {
		c.mirror = newCDNMirror(c.cfg, filepath.Dir(localCDNPath()), nil)
	}
	return c.cfg, c.overrides, c.byMD5, c.added, c.mirror
}

// withServerTables lists the server tables file with the overrides when the
// config asks for it; c.mu is held. The file is made the first time, when
// the overrides' names change and on a new server day: the rules are read
// when the server starts, so the same bundles, rotation rows and day give
// the same file.
func (c *localCDN) withServerTables() {
	if !c.cfg.Enabled || c.cfg.ServerTables == "" {
		return
	}
	bundles := fileOverrideNames(c.overrides)
	key := c.cfg.ServerTables + "\n" + c.tablesDay + "\n" + c.rotation.rowsKey + "\n" + strings.Join(bundles, "\n")
	if c.tablesKey != key {
		c.tables, c.tablesKey = nil, key
		start := time.Now()
		data, err := serverTablesFile(bundles, c.rotation.rows)
		if err != nil {
			logger.LogEvent("LocalCDN", "Tables", "server tables file: "+err.Error()+": the client keeps its own tables", logger.LOG_LEVEL_ERROR)
			return
		}
		sum := md5.Sum(data)
		c.tables = &cdnOverride{name: c.cfg.ServerTables, size: int64(len(data)), md5: hex.EncodeToString(sum[:]), data: data}
		logger.LogEvent("LocalCDN", "Tables", fmt.Sprintf("server tables %s: %d bytes, md5 %s (made in %s)",
			c.tables.name, c.tables.size, c.tables.md5, time.Since(start).Round(time.Millisecond)), logger.LOG_LEVEL_INFO)
	}
	if c.tables == nil || c.overrides[c.tables.name] == c.tables {
		return
	}
	// the maps are the ones load made: a reader holds the previous ones
	c.overrides[c.tables.name], c.byMD5[c.tables.md5] = c.tables, c.tables
	c.added[c.tables.name] = true
}

// StartLocalCDN starts the local CDN when local_cdn.json enables it.
func StartLocalCDN() {
	cdn.mu.Lock()
	err := cdn.load()
	cfg := cdn.cfg
	cdn.mu.Unlock()
	if err != nil {
		logger.LogEvent("LocalCDN", "Load", localCDNFile+": "+err.Error()+": this feature stays off", logger.LOG_LEVEL_ERROR)
		return
	}
	if !cfg.Enabled {
		logger.LogEvent("LocalCDN", "Load", "off: the client uses the official CDN and gets none of the server's table changes, so what it shows may differ from what the server gives", logger.LOG_LEVEL_WARN)
		return
	}
	if !strings.HasPrefix(cfg.Listen, "127.0.0.1:") || cfg.PublicURL == "" {
		logger.LogEvent("LocalCDN", "Load", "listen must be 127.0.0.1:<port> and public_url set: this feature stays off", logger.LOG_LEVEL_ERROR)
		return
	}
	checkBuiltFor(cfg)
	// the server tables file takes seconds: made now, off the start's path;
	// a client asking for the list meanwhile waits for it
	go func() {
		defer recoverSnapshot()
		cdn.snapshot()
	}()
	go func() {
		cdn.running.Store(true)
		logger.LogEvent("LocalCDN", "Run", fmt.Sprintf("on: http://%s (client: %s) -> %s", cfg.Listen, cfg.PublicURL, cfg.Upstream), logger.LOG_LEVEL_INFO)
		err := http.ListenAndServe(cfg.Listen, http.HandlerFunc(cdn.serve))
		cdn.running.Store(false)
		logger.LogEvent("LocalCDN", "Run", err.Error()+": the client goes back to the official CDN", logger.LOG_LEVEL_ERROR)
	}()
}

// recoverSnapshot keeps a panic while making the first snapshot at startup
// (the server tables file) from taking the server down: it is logged, and
// the next request for a list makes the snapshot again, inside an HTTP
// handler, which recovers its own panics.
func recoverSnapshot() {
	if recovered := recover(); recovered != nil {
		logger.LogEvent("LocalCDN", "Panic", fmt.Sprintf("making the first snapshot: %v\n%s", recovered, debug.Stack()), logger.LOG_LEVEL_ERROR)
	}
}

// checkBuiltFor tells, at startup, when the patched client was built for
// another rotation than the one the server runs: the game would read other
// dates than the server's (events and shops it hides or shows by its own
// tables). Rebuilding the client's tables when the
// rotation changes keeps both in step.
func checkBuiltFor(cfg localCDNConfig) {
	if cfg.Rotations != "" && cfg.ServerTables != "" {
		// the tables come in a file and each rotation has its folder: nothing
		// in the client is built for one rotation
		return
	}
	rotation, _, ok, err := gamedata.ReadRotation()
	if err != nil || !ok || cfg.BuiltFor == nil {
		return
	}
	built := cfg.BuiltFor
	if built.Rotation == rotation.Active && built.Generation == rotation.Generation && built.ActivatedAt == rotation.ActivatedAt && built.ResumedAt == rotation.ResumedAt {
		logger.LogEvent("LocalCDN", "Rotation", fmt.Sprintf("the client was built for the running rotation (%s since %s)", built.Rotation, built.ActivatedAt), logger.LOG_LEVEL_INFO)
		return
	}
	logger.LogEvent("LocalCDN", "Rotation", fmt.Sprintf("THE CLIENT WAS BUILT FOR ANOTHER ROTATION: client %q (since %s, resumed %s), server %q (since %s, resumed %s). The game shows other events and dates than the server's: rebuild the client's tables for rotation %s",
		built.Rotation, built.ActivatedAt, built.ResumedAt, rotation.Active, rotation.ActivatedAt, rotation.ResumedAt, rotation.Active), logger.LOG_LEVEL_ERROR)
}

// withLocalCDN returns msg with cdn_list pointing at the local CDN while it
// runs (a copy: msg may be the cached or pinned reply).
func withLocalCDN(msg *protobuf.SC_10801) *protobuf.SC_10801 {
	if msg == nil || !cdn.running.Load() {
		return msg
	}
	cfg, _, _, _, _ := cdn.snapshot()
	if !cfg.Enabled || cfg.PublicURL == "" {
		return msg
	}
	out := proto.Clone(msg).(*protobuf.SC_10801)
	out.CdnList = []string{cfg.PublicURL}
	return out
}

func (c *localCDN) serve(w http.ResponseWriter, r *http.Request) {
	cfg, overrides, byMD5, added, mirror := c.snapshot()
	path := r.URL.Path

	sum := ""
	if i := strings.Index(path, "/resource/"); i >= 0 {
		sum = path[i+len("/resource/"):]
		o, ok := byMD5[sum]
		if !ok {
			o = c.basicFile(sum)
			ok = o != nil
		}
		if ok {
			logger.LogEvent("LocalCDN", "Serve", fmt.Sprintf("%s: patched %s (range %q)", path, o.name, r.Header.Get("Range")), logger.LOG_LEVEL_INFO)
			if o.data != nil {
				http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(o.data))
				return
			}
			http.ServeFile(w, r, o.path)
			return
		}
		if file := mirror.resource(path, sum); file != "" {
			http.ServeFile(w, r, file)
			return
		}
	}
	picture := cdnPicture(r.URL.EscapedPath())
	if file := mirror.picture(picture); file != "" {
		http.ServeFile(w, r, file)
		return
	}
	isList := strings.Contains(path, "/hash/")
	if isList {
		if body, ok := mirror.list(path); ok {
			c.writeList(w, nil, path, body, c.withBasicGroup(path, body, cfg, overrides, added, mirror), added)
			return
		}
	}

	req, err := http.NewRequest(r.Method, cfg.Upstream+r.URL.RequestURI(), nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	for _, h := range []string{"Range", "User-Agent", "Accept", "Accept-Encoding", "If-None-Match", "If-Modified-Since"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	resp, err := c.client.Do(req)
	if err != nil {
		logger.LogEvent("LocalCDN", "Relay", path+": "+err.Error(), logger.LOG_LEVEL_WARN)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if isList && resp.StatusCode == http.StatusOK && resp.Header.Get("Content-Encoding") == "" && (len(overrides) > 0 || mirror.on()) {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		mirror.storeList(path, body)
		c.writeList(w, resp, path, body, c.withBasicGroup(path, body, cfg, overrides, added, mirror), added)
		return
	}

	copyCDNHeaders(w, resp)
	if resp.ContentLength >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}
	w.WriteHeader(resp.StatusCode)
	if picture != "" {
		mirror.relayPicture(w, resp, picture)
		return
	}
	if sum != "" {
		mirror.relayResource(w, r, resp, path, sum)
		return
	}
	_, _ = io.Copy(w, resp.Body)
}

// writeList sends a hash list with the overrides' lines in it. resp is the
// official answer the list came in, nil for the mirror's copy.
func (c *localCDN) writeList(w http.ResponseWriter, resp *http.Response, path string, body []byte, overrides map[string]*cdnOverride, added map[string]bool) {
	if !strings.Contains(path, "$azhash$") {
		added = nil // the rescued bundles belong to the main list only
	}
	changed, appended := 0, 0
	if len(overrides) > 0 {
		body, changed, appended = patchHashList(body, overrides, added)
	}
	from := ""
	status := http.StatusOK
	if resp != nil {
		copyCDNHeaders(w, resp)
		status = resp.StatusCode
	} else {
		from = " (the list from the mirror)"
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	if changed > 0 || appended > 0 || resp == nil {
		logger.LogEvent("LocalCDN", "Serve", fmt.Sprintf("%s: %d bundle line(s) patched, %d added%s", path, changed, appended, from), logger.LOG_LEVEL_INFO)
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func copyCDNHeaders(w http.ResponseWriter, resp *http.Response) {
	for _, h := range []string{"Content-Type", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified", "Cache-Control", "Content-Encoding"} {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
}

// patchHashList sets "name,size,md5" for each override, keeping line endings,
// and appends a line for each added bundle the list doesn't name yet (in name
// order, with the list's own line ending).
func patchHashList(body []byte, overrides map[string]*cdnOverride, added map[string]bool) ([]byte, int, int) {
	lines := bytes.SplitAfter(body, []byte("\n"))
	changed := 0
	seen := map[string]bool{}
	newline := "\n"
	for i, line := range lines {
		end := ""
		if bytes.HasSuffix(line, []byte("\r\n")) {
			end, newline = "\r\n", "\r\n"
		} else if bytes.HasSuffix(line, []byte("\n")) {
			end = "\n"
		}
		comma := bytes.IndexByte(line, ',')
		if comma <= 0 {
			continue
		}
		o, ok := overrides[string(line[:comma])]
		if !ok {
			continue
		}
		seen[o.name] = true
		lines[i] = []byte(fmt.Sprintf("%s,%d,%s%s", o.name, o.size, o.md5, end))
		changed++
	}
	names := []string{}
	for name := range added {
		if !seen[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := bytes.Join(lines, nil)
	if len(names) > 0 && len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, newline...)
	}
	for _, name := range names {
		o := overrides[name]
		out = append(out, fmt.Sprintf("%s,%d,%s%s", o.name, o.size, o.md5, newline)...)
	}
	return out, changed, len(names)
}

func init() { versionReplyExt = withLocalCDN }
