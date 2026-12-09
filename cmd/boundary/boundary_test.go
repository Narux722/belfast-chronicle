package main

import (
	"strings"
	"testing"
)

// layerFile is a layer file's name, put together so this file doesn't name
// one itself.
var layerFile = "internal/game/local" + "_rates.go"

// rules runs the working-tree rules and keys what they found by place.
func rules(files map[string]string) map[string]string {
	out := map[string]string{}
	for _, v := range append(engineNamesLayer(files), extensionPoints(files)...) {
		out[v.Where] = v.What
	}
	return out
}

// TestEngine_Boundary_Clean: an engine with its extension point and a layer
// that registers on it break no rule.
func TestEngine_Boundary_Clean(t *testing.T) {
	files := map[string]string{
		"internal/game/motor_ext.go": "package game\n\n// dropRateExt is the drop rate; the official one by default.\nvar dropRateExt = func() float64 { return 1 }\n",
		"internal/game/drops.go":     "package game\n\n// drops multiply by the rate (an extension point, motor_ext.go)\nfunc drops() float64 { return dropRateExt() }\n",
		layerFile: "//go:build !core\n\npackage game\n\n// doubledDropRate doubles the drops.\nfunc doubledDropRate() float64 { return 2 }\n\n" +
			"func init() {\n\tdropRateExt = doubledDropRate\n}\n",
	}
	if got := rules(files); len(got) != 0 {
		t.Errorf("a clean tree: %v", got)
	}
}

// TestEngine_Boundary_Broken: each rule finds its seeded break, and only
// that.
func TestEngine_Boundary_Broken(t *testing.T) {
	files := map[string]string{
		"internal/game/motor_ext.go": "package game\n\nvar noCommentExt = func() {}\n\n// noDefaultExt has no default.\nvar noDefaultExt func()\n",
		"internal/game/drops.go": "package game\n\n// the layer doubles them in " + layerFile[len("internal/game/"):] + "\nfunc drops() {}\n\n" +
			"// see doubledDropRate for the layer's\nfunc more() {}\n\n" +
			"var strayExt = func() {}\n\n" +
			"func reset() {\n\tnoCommentExt = func() {}\n}\n",
		"internal/game/drops_test.go": "package game\n\n// a test of the engine naming doubledDropRate\n",
		layerFile: "//go:build !core\n\npackage game\n\n// doubledDropRate doubles the drops.\nfunc doubledDropRate() float64 { return 2 }\n" +
			"// short is too short a name to be told from a word\nfunc short() {}\n",
		"internal/game/words.go": "package game\n\n// a short comment\nfunc words() {}\n",
	}
	want := map[string]string{
		"internal/game/motor_ext.go:3":  "noCommentExt has no comment",
		"internal/game/motor_ext.go:6":  "noDefaultExt has no default value",
		"internal/game/drops.go:3":      "names " + layerFile[len("internal/game/"):],
		"internal/game/drops.go:6":      "names doubledDropRate (declared only by the layer)",
		"internal/game/drops.go:9":      "strayExt declared outside motor_ext.go",
		"internal/game/drops.go:12":     "noCommentExt assigned by the engine",
		"internal/game/drops_test.go:3": "names doubledDropRate (declared only by the layer)",
	}
	got := rules(files)
	for where, what := range want {
		if got[where] != what {
			t.Errorf("%s: %q, wanted %q", where, got[where], what)
		}
	}
	for where, what := range got {
		if _, ok := want[where]; !ok {
			t.Errorf("unexpected %s: %s", where, what)
		}
	}
}

// TestEngine_Boundary_CoreTree: a tree meant for the engine alone holds no
// layer file, by name or by build constraint.
func TestEngine_Boundary_CoreTree(t *testing.T) {
	layer, engine := "//go:build !core\n\npackage game\n", "package game\n"
	tree := map[string]*string{
		"internal/game/drops.go":        &engine,
		layerFile:                       &engine,
		"internal/game/odd.go":          &layer,
		"data/EN/server/rates.json":     nil,
		"internal/game/drops_test.go":   &engine,
		"internal/game/ext_example.txt": nil,
	}
	var found []string
	for _, v := range coreTreeHasLayer(tree) {
		found = append(found, v.Where)
	}
	if strings.Join(found, " ") != layerFile+" internal/game/odd.go" {
		t.Errorf("layer files in the core tree: %v", found)
	}
}

// TestEngine_Boundary_Comment: only the comment part of a line counts, not a
// // inside a string.
func TestEngine_Boundary_Comment(t *testing.T) {
	for line, want := range map[string]string{
		`x := "http://example" // a note`: " a note",
		"y := `a // b`":                   "",
		`z := '/' // c`:                   " c",
		`// whole`:                        " whole",
	} {
		if got := comment(line); got != want {
			t.Errorf("%s: %q, wanted %q", line, got, want)
		}
	}
}
