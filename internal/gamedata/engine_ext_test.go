package gamedata

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"testing"
)

// extCheck runs check on the value an extension point was born with: it is
// taken while the package's variables are initialized, before any init can
// register something on top, so it is the one motor_ext.go declares.
func extCheck[T any](value T, check func(*testing.T, T)) func(*testing.T) {
	return func(t *testing.T) { check(t, value) }
}

// extDefaults has each extension point of the package with the check that
// its default value keeps the official behavior.
var extDefaults = map[string]func(*testing.T){
	"tableRulesExt": extCheck(tableRulesExt, func(t *testing.T, ext func(string) []Rule) {
		for _, name := range []string{"ship_data_statistics", "activity_template", "gameset"} {
			if rules := ext(name); rules != nil {
				t.Errorf("%s: %d rules, want none (the client's rows as they are)", name, len(rules))
			}
		}
	}),
	"serverFilePathExt": extCheck(serverFilePathExt, func(t *testing.T, ext func(string) string) {
		for _, name := range []string{"build_times.json", "version_pin.json"} {
			if got, want := ext(name), filepath.Join(RegionDir(), "server", name); got != want {
				t.Errorf("%s is read from %s, want %s", name, got, want)
			}
		}
	}),
}

// TestEngine_Ext_AllWithItsDefault: each extension point motor_ext.go
// declares is in extDefaults, there is none extra, and its default value
// keeps the official behavior.
func TestEngine_Ext_AllWithItsDefault(t *testing.T) {
	declared := declaredExtensionPoints(t)
	var missing, extra []string
	for name := range declared {
		if _, ok := extDefaults[name]; !ok {
			missing = append(missing, name)
		}
	}
	for name := range extDefaults {
		if !declared[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("extDefaults: missing %v, extra %v", missing, extra)
	}
	names := make([]string, 0, len(extDefaults))
	for name := range extDefaults {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name, extDefaults[name])
	}
}

// declaredExtensionPoints are the variables motor_ext.go declares.
func declaredExtensionPoints(t *testing.T) map[string]bool {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "motor_ext.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			for _, name := range spec.(*ast.ValueSpec).Names {
				declared[name.Name] = true
			}
		}
	}
	if len(declared) == 0 {
		t.Fatal("motor_ext.go declares no extension point")
	}
	return declared
}
