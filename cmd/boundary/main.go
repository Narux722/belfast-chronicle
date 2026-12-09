// Command boundary checks that the engine and the layer built on top of it
// stay apart in the source tree (see boundary.go for the rules):
//
//	go run ./cmd/boundary                 the working tree
//	go run ./cmd/boundary --core <ref>    also: <ref> (a git branch meant to
//	                                      hold the engine alone) has no layer file
//
// It exits with 1 when a rule is broken. Compiling and testing with
// -tags core is the other half of the check.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	core := flag.String("core", "", "a git ref that must hold the engine alone")
	root := flag.String("root", ".", "the repository's root")
	flag.Parse()
	files, err := goFiles(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	violations := append(engineNamesLayer(files), extensionPoints(files)...)
	if *core != "" {
		tree, err := gitTree(*root, *core)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		violations = append(violations, coreTreeHasLayer(tree)...)
	}
	for _, v := range violations {
		fmt.Println(v)
	}
	if len(violations) > 0 {
		fmt.Printf("%d broken rule(s) in %d files\n", len(violations), len(files))
		os.Exit(1)
	}
	fmt.Printf("the engine and the layer stay apart (%d files)\n", len(files))
}

// goFiles reads the Go files under internal/ and cmd/, by slash path.
func goFiles(root string) (map[string]string, error) {
	files := map[string]string{}
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, ".pb.go") {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			files[filepath.ToSlash(rel)] = strings.ReplaceAll(string(data), "\r\n", "\n")
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// gitTree lists the files of ref, with the contents of its Go files (read
// in one git process).
func gitTree(root, ref string) (map[string]*string, error) {
	list, err := exec.Command("git", "-C", root, "ls-tree", "-r", ref).Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s: %w", ref, err)
	}
	tree := map[string]*string{}
	var blobs, paths []string
	for _, line := range strings.Split(strings.TrimSpace(string(list)), "\n") {
		meta, p, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		tree[p] = nil
		if fields := strings.Fields(meta); len(fields) == 3 && fields[1] == "blob" && strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, ".pb.go") {
			blobs, paths = append(blobs, fields[2]), append(paths, p)
		}
	}
	cmd := exec.Command("git", "-C", root, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(strings.Join(blobs, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git cat-file: %w", err)
	}
	r := bufio.NewReader(bytes.NewReader(out))
	for _, p := range paths {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("git cat-file %s: %w", p, err)
		}
		var sha, kind string
		var size int
		if _, err := fmt.Sscanf(header, "%s %s %d", &sha, &kind, &size); err != nil {
			return nil, fmt.Errorf("git cat-file %s: %q", p, header)
		}
		data := make([]byte, size+1) // the contents and their closing line break
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, fmt.Errorf("git cat-file %s: %w", p, err)
		}
		text := strings.ReplaceAll(string(data[:size]), "\r\n", "\n")
		tree[p] = &text
	}
	return tree, nil
}
