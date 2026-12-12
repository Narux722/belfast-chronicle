//go:build !core

package game

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ggmolly/belfast/internal/gamedata"
)

// The file and its patch are built once for all the tests: they read and
// compare every table with rules, and no test changes them.
var (
	fileOfTest  = sync.OnceValues(func() ([]byte, error) { return ClientTablesFile(time.Now(), nil, nil) })
	patchOfTest = sync.OnceValues(func() (clientPatch, error) { return clientTablesPatch(time.Now(), nil, nil) })
)

// linesOfFile splits the tables file into its header and its lines (type,
// table, JSON).
func linesOfFile(t *testing.T, data []byte) (string, [][3]string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	var sortie [][3]string
	for i, line := range lines[1:] {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			t.Fatalf("line %d: %d fields, 3 expected", i+2, len(parts))
		}
		sortie = append(sortie, [3]string{parts[0], parts[1], parts[2]})
	}
	return lines[0], sortie
}

// TestLocal_TablesFile_Format: the file the game reads has its header with
// the format version and a seal, one line per table with valid single-line
// JSON, and comes out the same each time with the same data (the game
// downloads it again when its md5 changes).
func TestLocal_TablesFile_Format(t *testing.T) {
	now := time.Now()
	data, err := fileOfTest()
	if err != nil {
		t.Fatal(err)
	}
	head, lines := linesOfFile(t, data)
	if !regexp.MustCompile(`^belfast-tablas\t2\t[0-9a-f]{12}$`).MatchString(head) {
		t.Fatalf("header %q", head)
	}
	if len(lines) == 0 {
		t.Fatal("the file has no table")
	}
	rows := 0
	views := map[string]bool{}
	for _, l := range lines {
		kind, table, text := l[0], l[1], l[2]
		if views[kind+table] {
			t.Fatalf("%s %s: two lines", kind, table)
		}
		views[kind+table] = true
		switch kind {
		case "T":
			var contents map[string]map[string]json.RawMessage
			if err := json.Unmarshal([]byte(text), &contents); err != nil {
				t.Fatalf("T %s: %v", table, err)
			}
			rows += len(contents)
		case "N":
			var ids []any
			if err := json.Unmarshal([]byte(text), &ids); err != nil || len(ids) == 0 {
				t.Fatalf("N %s: %v (%d ids)", table, err, len(ids))
			}
			if !views["T"+table] {
				t.Fatalf("N %s: new rows of a table without rows", table)
			}
		default:
			t.Fatalf("line type %q", kind)
		}
	}
	if rows == 0 {
		t.Fatal("no row")
	}
	other, err := ClientTablesFile(now, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, other) {
		t.Fatal("twice with the same data gives different files")
	}
}

// TestLocal_TablesFile_WithoutNull: a Lua table does not keep nil, so the
// file cannot have null in any value.
func TestLocal_TablesFile_WithoutNull(t *testing.T) {
	data, err := fileOfTest()
	if err != nil {
		t.Fatal(err)
	}
	var check func(where string, v any)
	check = func(where string, v any) {
		switch x := v.(type) {
		case nil:
			t.Fatalf("%s: null", where)
		case []any:
			for _, item := range x {
				check(where, item)
			}
		case map[string]any:
			for k, item := range x {
				check(where+"."+k, item)
			}
		}
	}
	_, lines := linesOfFile(t, data)
	for _, l := range lines {
		var v any
		if err := json.Unmarshal([]byte(l[2]), &v); err != nil {
			t.Fatal(err)
		}
		check(l[1], v)
	}
}

// TestLocal_TablesFile_NewRows: a row marked as new is one that the client's
// copy of that table does not have, and it goes whole (with its id; those of
// the tables by name, like a gametip text, have no id of their own).
func TestLocal_TablesFile_NewRows(t *testing.T) {
	patch, err := patchOfTest()
	if err != nil {
		t.Fatal(err)
	}
	if len(patch.Added) == 0 {
		t.Skip("with this data the server adds no row")
	}
	for table, ids := range patch.Added {
		client, err := gamedata.ClientRows(table)
		if err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		for _, id := range ids {
			if _, has := client[id]; has {
				t.Fatalf("%s[%s]: marked as new and the client has it", table, id)
			}
			if _, err := strconv.ParseUint(id, 10, 64); err == nil && patch.Rows[table][id]["id"] == nil {
				t.Fatalf("%s[%s]: new row without its id", table, id)
			}
		}
		if len(ids) != len(slices.Compact(slices.Sorted(slices.Values(ids)))) {
			t.Fatalf("%s: repeated ids in the new rows", table)
		}
	}
}

// TestLocal_TablesFile_OnlyThatChanges: no field of the file repeats the
// value the client already reads from its copy of the table.
func TestLocal_TablesFile_OnlyThatChanges(t *testing.T) {
	patch, err := patchOfTest()
	if err != nil {
		t.Fatal(err)
	}
	for table, rows := range patch.Rows {
		client, err := gamedata.ClientRows(table)
		if err != nil {
			continue // a table only the client has
		}
		for id, fields := range rows {
			current, has := client[id]
			if !has {
				continue
			}
			for field, value := range fields {
				if sameClientValue(clientField(current, field), value) {
					t.Fatalf("%s[%s].%s: the file repeats the client's value", table, id, field)
				}
			}
		}
	}
}

// TestLocal_TablesFile_ValuesEqual: the client reads the same from a list as
// from the table {1: ..., 2: ...}, from an empty list as from an empty table,
// and from 1 as from 1.0; a field it does not have is equal to nothing.
func TestLocal_TablesFile_ValuesEqual(t *testing.T) {
	cases := []struct {
		a, b  string
		equal bool
	}{
		{`[]`, `{}`, true},
		{`[1,2]`, `{"1":1,"2":2}`, true},
		{`1`, `1.0`, true},
		{`{"a":[1,{"b":[]}]}`, `{"a":{"1":1,"2":{"b":{}}}}`, true},
		{`"1"`, `1`, false},
		{`[1,2]`, `[2,1]`, false},
		{`{"a":1}`, `{"a":1,"b":2}`, false},
	}
	for _, c := range cases {
		if got := sameClientValue(json.RawMessage(c.a), json.RawMessage(c.b)); got != c.equal {
			t.Fatalf("%s y %s: %v, va %v", c.a, c.b, got, c.equal)
		}
	}
	if sameClientValue(nil, json.RawMessage(`1`)) {
		t.Fatal("a field the client does not have is not equal to a value")
	}
}

// TestLocal_TablesFile_SubfieldInWholeField: if a row has a whole field and
// one of its subfields, the subfield goes into the whole value (the game
// would apply them in any order); alone, it stays a subfield.
func TestLocal_TablesFile_SubfieldInWholeField(t *testing.T) {
	fields := map[string]json.RawMessage{
		"config_client":          json.RawMessage(`{"bg":"x","rate_tip":["old"]}`),
		"config_client.rate_tip": json.RawMessage(`["new"]`),
		"config_data.1":          json.RawMessage(`7`),
		"time":                   json.RawMessage(`"always"`),
	}
	mergeSubfields(fields)
	if _, stays := fields["config_client.rate_tip"]; stays {
		t.Fatal("the subfield was left loose next to the whole field")
	}
	var whole map[string]json.RawMessage
	if err := json.Unmarshal(fields["config_client"], &whole); err != nil {
		t.Fatal(err)
	}
	if string(whole["rate_tip"]) != `["new"]` || string(whole["bg"]) != `"x"` {
		t.Fatalf("config_client was left %s", fields["config_client"])
	}
	if string(fields["config_data.1"]) != `7` || string(fields["time"]) != `"always"` {
		t.Fatalf("the rest changed: %v", fields)
	}
}

// TestLocal_TablesFile_BackgroundOfBanner: each construction banner with a
// background of its own among the bundles the game can download points to
// that bundle: inside config_client if the row already has it whole, as a
// subfield if not. The other bundles touch nothing.
func TestLocal_TablesFile_BackgroundOfBanner(t *testing.T) {
	patch := clientPatch{Rows: map[string]map[string]map[string]json.RawMessage{
		"activity_template": {"5401": {"config_client": json.RawMessage(`{"rate_tip":["a"]}`)}},
	}}
	bannerBackgrounds(patch, []string{"loadingbg/bg_build_rot_5401", "loadingbg/bg_build_rot_5507", "scripts64", "loadingbg/bg_build_4_act"})
	rows := patch.Rows["activity_template"]
	if len(rows) != 2 {
		t.Fatalf("rows touched: %d, 2 expected", len(rows))
	}
	var whole map[string]json.RawMessage
	if err := json.Unmarshal(rows["5401"]["config_client"], &whole); err != nil {
		t.Fatal(err)
	}
	if string(whole["bg"]) != `"loadingbg/bg_build_rot_5401"` || string(whole["rate_tip"]) != `["a"]` {
		t.Fatalf("5401: %s", rows["5401"]["config_client"])
	}
	if string(rows["5507"]["config_client.bg"]) != `"loadingbg/bg_build_rot_5507"` {
		t.Fatalf("5507: %v", rows["5507"])
	}
}

// TestLocal_TablesFile_BannersClosed: an open main-screen banner that leads
// to the core of an event the server has closed is closed; that of an open
// event, an already expired one and one that goes to another screen stay as
// they are.
func TestLocal_TablesFile_BannersClosed(t *testing.T) {
	banners, err := gamedata.ClientRows("activity_banner")
	if err != nil {
		t.Fatal(err)
	}
	activities, err := gamedata.ClientRows("activity_template")
	if err != nil {
		t.Fatal(err)
	}
	// a banner that leads to a core, and that core's activity
	var banner, coreID, activity string
	for id, row := range banners {
		var param []json.RawMessage
		var scene string
		var destination struct {
			CoreName string `json:"coreName"`
		}
		if json.Unmarshal(row["param"], &param) != nil || len(param) < 2 || json.Unmarshal(param[0], &scene) != nil ||
			scene != "scene core activity" || json.Unmarshal(param[1], &destination) != nil || destination.CoreName == "" {
			continue
		}
		var dates gamedata.Window
		if json.Unmarshal(row["time"], &dates) != nil || dates.Start.IsZero() {
			continue // "always" or "stop": without dates there is no before or after
		}
		for aid, a := range activities {
			var core string
			if json.Unmarshal(a["page_core"], &core) == nil && core == destination.CoreName {
				banner, coreID, activity = id, core, aid
			}
		}
		if banner != "" {
			break
		}
	}
	if banner == "" {
		t.Skip("no banner with dates in the client's table leads to an activity's core")
	}
	// all the activities of that core, closed or opened by the server
	withWindow := func(window string) map[string]map[string]json.RawMessage {
		sortie := map[string]map[string]json.RawMessage{}
		for aid, a := range activities {
			var core string
			if json.Unmarshal(a["page_core"], &core) == nil && core == coreID {
				sortie[aid] = map[string]json.RawMessage{"time": json.RawMessage(window)}
			}
		}
		return sortie
	}
	var window gamedata.Window
	if err := json.Unmarshal(banners[banner]["time"], &window); err != nil || window.Start.IsZero() {
		t.Skipf("banner %s has no window with dates", banner)
	}
	inside := window.Start.Add(time.Hour)

	patch := clientPatch{Rows: map[string]map[string]map[string]json.RawMessage{}}
	if err := closedMainBanners(patch, withWindow(`"stop"`), nil, inside); err != nil {
		t.Fatal(err)
	}
	if string(patch.Rows["activity_banner"][banner]["time"]) != `"stop"` {
		t.Fatalf("banner %s leads to %s (activity %s), closed by the server, and was not closed", banner, coreID, activity)
	}

	patch = clientPatch{Rows: map[string]map[string]map[string]json.RawMessage{}}
	if err := closedMainBanners(patch, withWindow(`"always"`), nil, inside); err != nil {
		t.Fatal(err)
	}
	if patch.Rows["activity_banner"][banner] != nil {
		t.Fatalf("banner %s was closed with its event open", banner)
	}

	patch = clientPatch{Rows: map[string]map[string]map[string]json.RawMessage{}}
	if err := closedMainBanners(patch, withWindow(`"stop"`), nil, window.End.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if patch.Rows["activity_banner"][banner] != nil {
		t.Fatalf("banner %s had already expired and was touched anyway", banner)
	}
}

// TestLocal_TablesFile_RowsOfTheRotation: the rows that go with the
// rotation's bundles (the main screen's carousel) enter the file above the
// rules and what the features change: a row the client does not have goes
// whole and marked as new, a field of a client row changes, and one that
// repeats the client's value does not go.
func TestLocal_TablesFile_RowsOfTheRotation(t *testing.T) {
	client, err := gamedata.ClientRows("activity_banner")
	if err != nil {
		t.Skip("the data has no activity_banner")
	}
	base, err := patchOfTest()
	if err != nil {
		t.Fatal(err)
	}
	// a client row the server does not touch, with its pic, to repeat a value,
	// still open in the client (a row already "stop" is left as it is)
	var known string
	for _, id := range slices.Sorted(maps.Keys(client)) {
		if client[id]["pic"] != nil && base.Rows["activity_banner"][id] == nil && string(client[id]["time"]) != `"stop"` {
			known = id
			break
		}
	}
	if known == "" || client["9001"] != nil {
		t.Fatalf("the client's activity_banner: no free row with pic, or it already has 9001")
	}
	// a field the server already changes in another table: the rotation overrides it
	var table, row, field string
find:
	for _, name := range slices.Sorted(maps.Keys(base.Rows)) {
		if name == "activity_banner" || name == "activity_template" {
			continue
		}
		for _, id := range slices.Sorted(maps.Keys(base.Rows[name])) {
			for _, c := range slices.Sorted(maps.Keys(base.Rows[name][id])) {
				if !strings.Contains(c, ".") && c != "id" {
					table, row, field = name, id, c
					break find
				}
			}
		}
	}
	if table == "" {
		t.Fatal("the server changes no simple field in any other table")
	}
	raw := func(text string) json.RawMessage { return json.RawMessage(text) }
	rows := ClientRows{
		"activity_banner": {
			"9001": {"id": raw(`9001`), "type": raw(`2`), "pic": raw(`"temp1"`), "time": raw(`"always"`), "param": raw(`["scene activity", {"id": 5401}]`)},
			known:  {"time": raw(`"stop"`), "pic": client[known]["pic"]},
		},
		table: {row: {field: raw(`"from the rotation"`)}},
	}
	patch, err := clientTablesPatch(time.Now(), nil, rows)
	if err != nil {
		t.Fatal(err)
	}
	banners := patch.Rows["activity_banner"]
	if string(banners["9001"]["pic"]) != `"temp1"` || string(banners["9001"]["id"]) != `9001` || !slices.Contains(patch.Added["activity_banner"], "9001") {
		t.Fatalf("the new row: %v, new %v", banners["9001"], patch.Added["activity_banner"])
	}
	if string(banners[known]["time"]) != `"stop"` {
		t.Fatalf("the client's row %s was not left closed: %v", known, banners[known])
	}
	if banners[known]["pic"] != nil {
		t.Fatalf("row %s repeats the pic the client already has", known)
	}
	if got := string(patch.Rows[table][row][field]); got != `"from the rotation"` {
		t.Fatalf("%s[%s].%s = %s: the rotation's row did not win", table, row, field, got)
	}
	// the rest of the file does not change for carrying those rows
	for name, before := range base.Rows {
		for id, fields := range before {
			if (name == table && id == row) || (name == "activity_banner" && id == known) {
				continue
			}
			if !reflect.DeepEqual(fields, patch.Rows[name][id]) {
				t.Fatalf("%s[%s] changed because of the rotation's rows", name, id)
			}
		}
	}
}
