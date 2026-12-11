package entrypoint

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"testing"

	"github.com/spf13/cobra"

	"github.com/ggmolly/belfast/internal/db"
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
	"startupExt": extCheck(startupExt, func(t *testing.T, ext func(*cobra.Command, error) error) {
		cmd := &cobra.Command{Use: "belfast"}
		if err := ext(cmd, nil); err != nil {
			t.Errorf("a command starts with %v, want no error", err)
		}
		failed := errors.New("unknown region")
		if err := ext(cmd, failed); err != failed {
			t.Errorf("a command starts with %v, want the region's error %v", err, failed)
		}
	}),
	"commandsExt": extCheck(commandsExt, func(t *testing.T, ext []func(*string) *cobra.Command) {
		if len(ext) != 0 {
			t.Errorf("%d subcommands added, want none", len(ext))
		}
	}),
	"databaseOpenedExt": extCheck(databaseOpenedExt, func(t *testing.T, ext func(*db.Queries) error) {
		if err := ext(nil); err != nil {
			t.Errorf("the opened database is refused: %v", err)
		}
	}),
	"serveExt": extCheck(serveExt, func(t *testing.T, ext func()) { ext() }),
	"exitExt":  extCheck(exitExt, func(t *testing.T, ext func()) { ext() }),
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
