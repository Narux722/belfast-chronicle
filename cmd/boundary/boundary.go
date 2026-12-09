package main

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// The engine and the layer on top of it share the source tree: a layer file
// starts with the build constraint below, so `go build -tags core` builds
// the engine alone, and the engine reaches the layer only through extension
// points, function variables declared in a package's motor_ext.go with the
// official behavior as default, that the layer replaces from an init().
// The compiler already refuses engine code that calls the layer when built
// with -tags core; these rules check what it can't see.

const layerTag = "//go:build !core"

// violation is one broken rule: where, and what.
type violation struct {
	Rule, Where, What string
}

func (v violation) String() string { return fmt.Sprintf("%s  %s  %s", v.Rule, v.Where, v.What) }

// isLayer says whether a Go file belongs to the layer.
func isLayer(text string) bool {
	return strings.HasPrefix(strings.TrimPrefix(text, "\ufeff"), layerTag)
}

var (
	declRe      = regexp.MustCompile(`(?m)^(?:func\s+(?:\([^)]*\)\s*)?([A-Za-z_]\w*)\s*[\[(]|(?:var|const|type)\s+([A-Za-z_]\w*)\b)`)
	blockRe     = regexp.MustCompile(`(?ms)^(?:var|const)\s*\(\n(.*?)^\)`)
	inBlockRe   = regexp.MustCompile(`(?m)^\t([A-Za-z_]\w*)\b`)
	wordRe      = regexp.MustCompile(`[A-Za-z0-9_]+`)
	layerFileRe = regexp.MustCompile(`\blocal_[a-z0-9_]+\.go\b`)
	varRe       = regexp.MustCompile(`(?m)^var\s+(\w+)\b(.*)$`)
	varExtRe    = regexp.MustCompile(`(?m)^var\s+(\w+Ext)\b(.*)$`)
	assignExtRe = regexp.MustCompile(`(?m)^\s+(\w+Ext)\s*=[^=]`)
)

// declared are a Go file's top-level names.
func declared(text string) map[string]bool {
	names := map[string]bool{}
	for _, m := range declRe.FindAllStringSubmatch(text, -1) {
		names[m[1]+m[2]] = true
	}
	for _, block := range blockRe.FindAllStringSubmatch(text, -1) {
		for _, m := range inBlockRe.FindAllStringSubmatch(block[1], -1) {
			names[m[1]] = true
		}
	}
	return names
}

// comment is the comment part of a Go line, "" when it has none.
func comment(line string) string {
	inString, quote := false, byte(0)
	for i := 0; i < len(line)-1; i++ {
		c := line[i]
		switch {
		case inString && c == '\\' && quote == '"':
			i++
		case inString && c == quote:
			inString = false
		case inString:
		case c == '"' || c == '`' || c == '\'':
			inString, quote = true, c
		case c == '/' && line[i+1] == '/':
			return line[i+2:]
		}
	}
	return ""
}

// distinctive says whether a name can't be mistaken for a word of a comment.
func distinctive(name string) bool {
	if len(name) < 6 {
		return false
	}
	for _, r := range name[1:] {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// engineNamesLayer: an engine file names a layer file, or a name only the
// layer declares in a comment (in code, the core build refuses it).
func engineNamesLayer(files map[string]string) []violation {
	layer, engine := map[string]bool{}, map[string]bool{}
	for p, text := range files {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		into := engine
		if isLayer(text) {
			into = layer
		}
		for n := range declared(text) {
			into[n] = true
		}
	}
	only := map[string]bool{}
	for n := range layer {
		if !engine[n] && distinctive(n) {
			only[n] = true
		}
	}
	var out []violation
	for _, p := range sortedKeys(files) {
		text := files[p]
		if isLayer(text) {
			continue
		}
		for i, line := range strings.Split(text, "\n") {
			where := fmt.Sprintf("%s:%d", p, i+1)
			if m := layerFileRe.FindString(line); m != "" {
				out = append(out, violation{"engine-names-layer", where, "names " + m})
				continue
			}
			for _, w := range wordRe.FindAllString(comment(line), -1) {
				if only[w] {
					out = append(out, violation{"engine-names-layer", where, "names " + w + " (declared only by the layer)"})
					break
				}
			}
		}
	}
	return out
}

// extensionPoints: an extension point is declared only in motor_ext.go,
// with its comment and its default value, and the engine never assigns it.
func extensionPoints(files map[string]string) []violation {
	var out []violation
	for _, p := range sortedKeys(files) {
		text := files[p]
		if isLayer(text) || strings.HasSuffix(p, "_test.go") {
			continue
		}
		lines := strings.Split(text, "\n")
		lineOf := func(offset int) int { return strings.Count(text[:offset], "\n") }
		if path.Base(p) == "motor_ext.go" {
			for _, m := range varRe.FindAllStringSubmatchIndex(text, -1) {
				n := lineOf(m[0])
				name, rest := text[m[2]:m[3]], text[m[4]:m[5]]
				where := fmt.Sprintf("%s:%d", p, n+1)
				if n == 0 || !strings.HasPrefix(strings.TrimSpace(lines[n-1]), "//") {
					out = append(out, violation{"extension-point", where, name + " has no comment"})
				}
				if strings.HasSuffix(name, "Ext") && !strings.Contains(rest, "=") && !strings.Contains(rest, "[]") {
					out = append(out, violation{"extension-point", where, name + " has no default value"})
				}
			}
			continue
		}
		for _, m := range varExtRe.FindAllStringSubmatchIndex(text, -1) {
			out = append(out, violation{"extension-point", fmt.Sprintf("%s:%d", p, lineOf(m[0])+1), text[m[2]:m[3]] + " declared outside motor_ext.go"})
		}
		for _, m := range assignExtRe.FindAllStringSubmatchIndex(text, -1) {
			out = append(out, violation{"extension-point", fmt.Sprintf("%s:%d", p, lineOf(m[0])+1), text[m[2]:m[3]] + " assigned by the engine"})
		}
	}
	return out
}

// coreTreeHasLayer: a tree meant to be the engine alone holds a layer file.
// text is nil for a file whose contents weren't read.
func coreTreeHasLayer(tree map[string]*string) []violation {
	var out []violation
	paths := make([]string, 0, len(tree))
	for p := range tree {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		name := path.Base(p)
		switch text := tree[p]; {
		case strings.HasPrefix(name, "local_") && strings.HasSuffix(name, ".go"):
			out = append(out, violation{"core-tree", p, "a layer file in the core tree"})
		case text != nil && strings.HasSuffix(p, ".go") && isLayer(*text):
			out = append(out, violation{"core-tree", p, "a file built without the core tag in the core tree"})
		}
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
