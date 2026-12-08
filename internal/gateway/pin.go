package gateway

// The version pin (part of the engine in every build, so no installation
// updates the game by itself): a server can freeze the client at the asset
// version it has, instead of relaying CS_10800 to the official gateway (whose
// SC_10801 makes the client download every new hotfix). The pinned replies
// live in <data dir>/<region>/server/version_pin.json:
//
//	{"pin": true, "replies": {"72/0": {...SC_10801...}}, "captured_at": {...}}
//
// While pin is true, a request whose (state, platform) key has a stored reply
// gets it; another key of the same platform gets that platform's reply (the
// client's state may differ from the one captured); a platform with none is
// relayed upstream and its reply stored, so the first login pins it.
// `belfast version pin` stores the upstream reply of now, `belfast version
// unpin` goes back to relaying.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/gamedata"
	"github.com/ggmolly/belfast/internal/logger"
	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/region"
)

// PinFileName is the pin file, in the region's server dir.
const PinFileName = "version_pin.json"

// PinPath is the pin file's path for the current region.
func PinPath() string {
	return filepath.Join(gamedata.RegionDir(), "server", PinFileName)
}

// PinFile is the pin file's layout.
type PinFile struct {
	Comment    string                     `json:"_comment,omitempty"`
	Pin        bool                       `json:"pin"`
	Replies    map[string]json.RawMessage `json:"replies"`
	CapturedAt map[string]int64           `json:"captured_at,omitempty"`
}

var pinMu sync.Mutex

// ReadPin reads the pin file, ok false when there is none.
func ReadPin() (file PinFile, ok bool, err error) {
	data, err := os.ReadFile(PinPath())
	if errors.Is(err, fs.ErrNotExist) {
		return file, false, nil
	}
	if err != nil {
		return file, false, err
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return file, false, fmt.Errorf("%s: %w", PinPath(), err)
	}
	return file, true, nil
}

// WritePin writes the pin file.
func WritePin(file PinFile) error {
	if file.Comment == "" {
		file.Comment = "Version congelada del cliente (internal/gateway/pin.go). pin=false vuelve a pedirle la version al gateway oficial. Se maneja con: belfast version | belfast version pin | belfast version unpin"
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(PinPath(), append(data, '\n'), 0o644)
}

// StoreReply adds key's reply to the pin file (created pinned when missing).
func StoreReply(key string, msg *protobuf.SC_10801, pin bool) error {
	pinMu.Lock()
	defer pinMu.Unlock()
	file, ok, err := ReadPin()
	if err != nil {
		return err
	}
	if !ok {
		file.Pin = pin
	}
	raw, err := protojson.Marshal(msg)
	if err != nil {
		return err
	}
	if file.Replies == nil {
		file.Replies = map[string]json.RawMessage{}
	}
	if file.CapturedAt == nil {
		file.CapturedAt = map[string]int64{}
	}
	file.Replies[key] = raw
	file.CapturedAt[key] = time.Now().Unix()
	if pin {
		file.Pin = true
	}
	return WritePin(file)
}

// pinnedReply is what version (version.go) answers while pinned: the pinned reply for
// key ("state/platform"), false when the request goes upstream.
func pinnedReply(key string) (*protobuf.SC_10801, bool) {
	msg, _, found, err := pinnedVersion(key)
	if err != nil {
		logger.LogEvent("Gateway", "Pin", fmt.Sprintf("%v (ignored, relaying)", err), logger.LOG_LEVEL_ERROR)
	}
	return msg, found
}

// storePinned is what version defers when it relays: pinned without a
// reply for key's platform, the upstream reply it got (the cache's) is
// stored, so the first login pins it; otherwise nothing.
func (gateway *Gateway) storePinned(key string) func() {
	if _, pinned, found, err := pinnedVersion(key); err != nil || !pinned || found {
		return func() {}
	}
	return func() {
		gateway.mu.Lock()
		fresh, ok := gateway.versions[key]
		gateway.mu.Unlock()
		if !ok {
			return
		}
		if err := StoreReply(key, fresh.msg, true); err != nil {
			logger.LogEvent("Gateway", "Pin", err.Error(), logger.LOG_LEVEL_ERROR)
		} else {
			logger.LogEvent("Gateway", "Pin", fmt.Sprintf("pinned %s at %s", key, VersionSummary(fresh.msg)), logger.LOG_LEVEL_INFO)
		}
	}
}

// pinnedVersion is the pinned reply for key ("state/platform"), when pinned.
// found is false when pinned without a reply for the key's platform (the
// caller relays and stores it). A pin file that can't be read is an error
// (the caller logs it and relays).
func pinnedVersion(key string) (msg *protobuf.SC_10801, pinned, found bool, err error) {
	pinMu.Lock()
	file, ok, err := ReadPin()
	pinMu.Unlock()
	if err != nil {
		return nil, false, false, err
	}
	if !ok || !file.Pin {
		return nil, false, false, nil
	}
	pick := key
	if _, has := file.Replies[pick]; !has {
		platform := key[strings.Index(key, "/")+1:]
		keys := make([]string, 0, len(file.Replies))
		for other := range file.Replies {
			if strings.HasSuffix(other, "/"+platform) {
				keys = append(keys, other)
			}
		}
		if len(keys) == 0 {
			return nil, true, false, nil
		}
		sort.Strings(keys)
		pick = keys[0]
	}
	msg = &protobuf.SC_10801{}
	if err := protojson.Unmarshal(file.Replies[pick], msg); err != nil {
		return nil, false, false, fmt.Errorf("reply %s: %w", pick, err)
	}
	// a timestamp close to the capture is the server clock: keep it current
	if captured := file.CapturedAt[pick]; msg.Timestamp != nil && captured != 0 {
		if diff := int64(msg.GetTimestamp()) - captured; diff > -86400 && diff < 86400 {
			msg.Timestamp = proto.Uint32(uint32(time.Now().Unix()))
		}
	}
	return msg, true, true, nil
}

// PinState tells whether the client version is pinned and which versions the
// pin holds: the main assets' version of each stored reply ("9.3.397"),
// sorted and without repeats.
func PinState() (pinned bool, versions []string, err error) {
	pinMu.Lock()
	file, ok, err := ReadPin()
	pinMu.Unlock()
	if err != nil || !ok {
		return false, nil, err
	}
	seen := map[string]bool{}
	for _, raw := range file.Replies {
		var msg protobuf.SC_10801
		if protojson.Unmarshal(raw, &msg) != nil {
			continue
		}
		version, _, _ := strings.Cut(VersionSummary(&msg), " ")
		if version != "" && !seen[version] {
			seen[version] = true
			versions = append(versions, version)
		}
	}
	sort.Strings(versions)
	return file.Pin, versions, nil
}

// FetchOfficial asks the region's official gateway for the Android client's
// version now (the state the EN Android client sends, capturedState).
func FetchOfficial(state uint32) (*protobuf.SC_10801, string, error) {
	upstream := Official[region.Current()]
	req := &protobuf.CS_10800{State: proto.Uint32(state), Platform: proto.String(androidPlatform)}
	msg, err := fetchVersion(upstream, req)
	if err != nil {
		return nil, "", fmt.Errorf("upstream %s: %w", upstream, err)
	}
	return msg, fmt.Sprintf("%d/%s", state, androidPlatform), nil
}

// CapturedState is the CS_10800.state the EN Android client sends.
const CapturedState = capturedState

// VersionSummary is a reply's client version and main asset hash, for
// display ("9.3.397 e0e51846fb770a61").
func VersionSummary(msg *protobuf.SC_10801) string {
	for _, v := range msg.GetVersion() {
		if fields := strings.Split(v, "$"); len(fields) == 6 && fields[1] == AssetsMain {
			return strings.Join(fields[2:5], ".") + " " + fields[5]
		}
	}
	return strings.Join(msg.GetVersion(), " ")
}
