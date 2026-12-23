//go:build !core

package game

// The rows the client must read differently from its own tables, as one
// file: the changes of the table rules (gamedata.ClientDiff) and what the
// local features change in code (ClientDerived), put together row by row.
// The local CDN lists it with the client's bundles, so the client downloads
// it when it starts, and a client mod reads it before any table. A change of
// rotation or of a rule then reaches the game without rebuilding anything on
// the client side.
//
// The format is text, a line per item and its fields split by a tab:
//
//	belfast-tablas <tab> 2 <tab> <stamp>
//	T <tab> <table> <tab> {"<row id>": {"<field>": value, "<a.b>": value}}
//	N <tab> <table> <tab> [ids of the rows the client lacks]
//
// A field "a.b" sets field b of the table field a and keeps the rest of it.
// Values are JSON: the client's Lua doesn't compile text, so its reader is
// a JSON one.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// dataLoaded closes once the game server has loaded its data: the file is
// made of the loaded tables, and who serves it starts before they are.
var (
	dataLoaded     = make(chan struct{})
	dataLoadedOnce sync.Once
)

// WaitDataLoaded returns once the game server has loaded its data.
func WaitDataLoaded() { <-dataLoaded }

// clientTablesVersion is the format's version, which the client's reader checks.
const clientTablesVersion = "2"

// clientPatch is what the file says: per table and row, the fields to read
// another value from, and the rows the client's table lacks.
type clientPatch struct {
	Rows  map[string]map[string]map[string]json.RawMessage
	Added map[string][]string
}

// buildBannerBundle is the bundle a construction banner's own background is
// served as; its number is the banner's activity.
var buildBannerBundle = regexp.MustCompile(`^loadingbg/bg_build_rot_(\d+)$`)

// ClientRows are rows of the client's tables: table, row id and field.
type ClientRows = map[string]map[string]map[string]json.RawMessage

// ClientTablesFile is the file at now. bundles are the names of the bundles
// the client can download besides its own (the backgrounds made for the
// construction banners are among them), and extra the rows that go with
// the bundles of the running rotation (the main screen's carousel): they
// are read over the rules' changes and the local features' rows.
// LoadGameData first.
func ClientTablesFile(now time.Time, bundles []string, extra ClientRows) ([]byte, error) {
	patch, err := clientTablesPatch(now, bundles, extra)
	if err != nil {
		return nil, err
	}
	var body bytes.Buffer
	for _, table := range slices.Sorted(maps.Keys(patch.Rows)) {
		line, err := marshalPlain(patch.Rows[table])
		if err != nil {
			return nil, fmt.Errorf("client tables file, %s: %w", table, err)
		}
		fmt.Fprintf(&body, "T\t%s\t%s\n", table, line)
	}
	for _, table := range slices.Sorted(maps.Keys(patch.Added)) {
		ids := make([]any, 0, len(patch.Added[table]))
		for _, id := range patch.Added[table] {
			if n, err := strconv.ParseUint(id, 10, 64); err == nil && strconv.FormatUint(n, 10) == id {
				ids = append(ids, n)
			} else {
				ids = append(ids, id)
			}
		}
		line, err := marshalPlain(ids)
		if err != nil {
			return nil, fmt.Errorf("client tables file, %s: %w", table, err)
		}
		fmt.Fprintf(&body, "N\t%s\t%s\n", table, line)
	}
	// the stamp tells one content from another in the client's log
	sum := sha256.Sum256(body.Bytes())
	head := fmt.Sprintf("belfast-tablas\t%s\t%s\n", clientTablesVersion, hex.EncodeToString(sum[:6]))
	return append([]byte(head), body.Bytes()...), nil
}

// clientTablesPatch puts the rules' changes and the local features' rows
// together, against the client's own copy of each table.
func clientTablesPatch(now time.Time, bundles []string, extra ClientRows) (clientPatch, error) {
	diff, clientRows, err := gamedata.ClientDiffRows()
	if err != nil {
		return clientPatch{}, err
	}
	changed := map[string]map[string]map[string]json.RawMessage{}
	added := map[string]map[string]json.RawMessage{}
	for table, d := range diff {
		changed[table] = map[string]map[string]json.RawMessage{}
		for id, fields := range d.Changed {
			changed[table][id] = maps.Clone(fields)
		}
		added[table] = d.Added
	}
	// what the local features change in code, over the rules' changes
	for table, rows := range ClientDerived(now) {
		if changed[table] == nil {
			changed[table] = map[string]map[string]json.RawMessage{}
		}
		for id, fields := range rows {
			if changed[table][id] == nil {
				changed[table][id] = map[string]json.RawMessage{}
			}
			for field, value := range fields {
				raw, err := marshalPlain(value)
				if err != nil {
					return clientPatch{}, fmt.Errorf("client tables file, %s[%s].%s: %w", table, id, field, err)
				}
				changed[table][id][field] = raw
			}
		}
	}

	// the rows that go with the rotation's bundles, over both
	for table, rows := range extra {
		if changed[table] == nil {
			changed[table] = map[string]map[string]json.RawMessage{}
		}
		for id, fields := range rows {
			if changed[table][id] == nil {
				changed[table][id] = map[string]json.RawMessage{}
			}
			maps.Copy(changed[table][id], fields)
		}
	}

	patch := clientPatch{Rows: map[string]map[string]map[string]json.RawMessage{}, Added: map[string][]string{}}
	for _, table := range slices.Sorted(maps.Keys(changed)) {
		// a table the data directory lacks is one only the client has: its
		// changes go whole, and none of its rows counts as new
		client, known := clientRows[table]
		if !known {
			client, err = gamedata.ClientRows(table)
			known = err == nil
			clientRows[table] = client
		}
		rows := map[string]map[string]json.RawMessage{}
		for id, fields := range changed[table] {
			current, has := client[id]
			for field, value := range fields {
				if has && sameClientValue(clientField(current, field), value) {
					continue // the client reads that value already
				}
				if rows[id] == nil {
					rows[id] = map[string]json.RawMessage{}
				}
				rows[id][field] = value
			}
		}
		var lacking []string
		// a row a local feature gives whole (with its id) and the client lacks
		for _, id := range slices.Sorted(maps.Keys(rows)) {
			// (the real-money packs' table is the client's too, kept in the server folder)
			if _, has := client[id]; (known || table == payDataTable) && !has && rows[id]["id"] != nil {
				lacking = append(lacking, id)
			}
		}
		for _, id := range slices.Sorted(maps.Keys(added[table])) {
			if _, has := client[id]; known && has {
				continue
			}
			var row map[string]json.RawMessage
			if json.Unmarshal(added[table][id], &row) != nil || row == nil {
				continue
			}
			maps.Copy(row, rows[id]) // the new row with what the features change in it
			rows[id] = row
			if !slices.Contains(lacking, id) {
				lacking = append(lacking, id)
			}
		}
		for _, fields := range rows {
			mergeSubfields(fields)
		}
		if len(rows) > 0 {
			patch.Rows[table] = rows
		}
		if len(lacking) > 0 {
			patch.Added[table] = lacking
		}
	}
	bannerBackgrounds(patch, bundles)
	if err := closedMainBanners(patch, changed["activity_template"], clientRows["activity_template"], now); err != nil {
		return clientPatch{}, err
	}
	return patch, nil
}

// mergeSubfields puts a subfield ("config_client.rate_tip") into the whole
// value of its field when the row carries both: the client would apply them
// in any order.
func mergeSubfields(fields map[string]json.RawMessage) {
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		outer, inner, ok := strings.Cut(key, ".")
		if !ok {
			continue
		}
		var whole map[string]json.RawMessage
		if json.Unmarshal(fields[outer], &whole) != nil || whole == nil {
			continue
		}
		whole[inner] = fields[key]
		if raw, err := marshalPlain(whole); err == nil {
			fields[outer] = raw
			delete(fields, key)
		}
	}
}

// bannerBackgrounds points each construction banner at the background
// bundle made for it, when the client can download one.
func bannerBackgrounds(patch clientPatch, bundles []string) {
	for _, bundle := range bundles {
		match := buildBannerBundle.FindStringSubmatch(bundle)
		if match == nil {
			continue
		}
		rows := patch.Rows["activity_template"]
		if rows == nil {
			rows = map[string]map[string]json.RawMessage{}
			patch.Rows["activity_template"] = rows
		}
		fields := rows[match[1]]
		if fields == nil {
			fields = map[string]json.RawMessage{}
			rows[match[1]] = fields
		}
		background, _ := marshalPlain(bundle)
		var whole map[string]json.RawMessage
		if json.Unmarshal(fields["config_client"], &whole) == nil && whole != nil {
			whole["bg"] = background
			if raw, err := marshalPlain(whole); err == nil {
				fields["config_client"] = raw
			}
			continue
		}
		fields["config_client.bg"] = background
	}
}

// closedMainBanners closes the main screen banners (activity_banner, a table
// only the client reads) that open the core page of an event the server
// keeps closed: the client shows them by their own dates, so they would lead
// to a closed event. activities are the activity_template changes and client
// the client's own rows of that table (read here when nil).
func closedMainBanners(patch clientPatch, activities, client map[string]map[string]json.RawMessage, now time.Time) error {
	banners, err := gamedata.ClientRows("activity_banner")
	if err != nil {
		return nil // the data directory has no such table: nothing to close
	}
	if client == nil {
		if client, err = gamedata.ClientRows("activity_template"); err != nil {
			return err
		}
	}
	open := func(raw json.RawMessage) bool {
		var window gamedata.Window
		return json.Unmarshal(raw, &window) == nil && window.Open(now)
	}
	openCores := map[string]bool{}
	for id, row := range client {
		var core string
		if json.Unmarshal(row["page_core"], &core) != nil || core == "" {
			continue
		}
		window := row["time"]
		if server := activities[id]["time"]; server != nil {
			window = server
		}
		if open(window) {
			openCores[core] = true
		}
	}
	for id, row := range banners {
		var param []json.RawMessage
		var scene string
		var target struct {
			CoreName string `json:"coreName"`
		}
		if json.Unmarshal(row["param"], &param) != nil || len(param) < 2 ||
			json.Unmarshal(param[0], &scene) != nil || scene != "scene core activity" ||
			json.Unmarshal(param[1], &target) != nil || target.CoreName == "" {
			continue
		}
		if open(row["time"]) && !openCores[target.CoreName] {
			if patch.Rows["activity_banner"] == nil {
				patch.Rows["activity_banner"] = map[string]map[string]json.RawMessage{}
			}
			if patch.Rows["activity_banner"][id] == nil {
				patch.Rows["activity_banner"][id] = map[string]json.RawMessage{}
			}
			patch.Rows["activity_banner"][id]["time"] = json.RawMessage(`"stop"`)
		}
	}
	return nil
}

// clientField is a row's field, "a.b" being field b of its table field a.
func clientField(row map[string]json.RawMessage, field string) json.RawMessage {
	outer, inner, nested := strings.Cut(field, ".")
	if !nested {
		return row[field]
	}
	var whole map[string]json.RawMessage
	if json.Unmarshal(row[outer], &whole) != nil {
		return nil
	}
	return whole[inner]
}

// sameClientValue tells whether the client reads the same value from both:
// a list is the table {1: ..., 2: ...}, an empty list and an empty table are
// one thing, and numbers compare by value.
func sameClientValue(current, value json.RawMessage) bool {
	if current == nil {
		return false
	}
	var a, b any
	if json.Unmarshal(current, &a) != nil || json.Unmarshal(value, &b) != nil {
		return false
	}
	return reflect.DeepEqual(luaShape(a), luaShape(b))
}

// luaShape is a JSON value as the Lua table the client makes of it.
func luaShape(value any) any {
	switch v := value.(type) {
	case []any:
		out := make(map[string]any, len(v))
		for i, item := range v {
			if item != nil {
				out[strconv.Itoa(i+1)] = luaShape(item)
			}
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			if item != nil {
				out[key] = luaShape(item)
			}
		}
		return out
	}
	return value
}

// marshalPlain is json.Marshal without the HTML escapes: the texts go to the
// client as they are ("<color=...>").
func marshalPlain(value any) (json.RawMessage, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}
