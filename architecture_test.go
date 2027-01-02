package main

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Parse imports even for source files excluded by the host's build tags.
func TestLayerImports(t *testing.T) {
	allowed := map[string][]string{
		"profile": {"lang"},
		"engine":  {"lang", "profile"},
		"daemon":  {"lang", "profile", "engine"},
		"tui":     {"lang", "hud", "profile", "engine", "daemon"},
		"lang":    nil,
		"hud":     nil,
	}
	const prefix = "github.com/svanichkin/ysync/internal/"
	for layer, deps := range allowed {
		files, err := filepath.Glob(filepath.Join("internal", layer, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range f.Imports {
				path, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				if name, ok := strings.CutPrefix(path, prefix); ok && !slices.Contains(deps, name) {
					t.Errorf("%s imports internal/%s outside its layer", file, name)
				}
				if layer != "tui" && strings.HasPrefix(path, "github.com/gdamore/tcell/") {
					t.Errorf("%s imports the terminal renderer", file)
				}
			}
		}
	}
}
