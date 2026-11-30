package app

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestLayerImports keeps the UI layers one-way. A lower layer never reaches
// up into the layer above it, and the pure data packages never import a UI
// package. The allowlists mirror docs/steering/layering.md.
func TestLayerImports(t *testing.T) {
	const mygo = "github.com/egoist/mygo/"

	layers := []struct {
		dir     string
		allowed []string
	}{
		{"../m3", []string{
			"github.com/ekumel/lintel/src/icons",
		}},
		{"../components", []string{
			"github.com/ekumel/lintel/src/components",
			"github.com/ekumel/lintel/src/icons",
			"github.com/ekumel/lintel/src/m3",
		}},
		{"../settings", nil},
		{"../shell", nil},
	}

	fset := token.NewFileSet()
	for _, layer := range layers {
		entries, err := os.ReadDir(layer.dir)
		if err != nil {
			t.Fatalf("read %s: %v", layer.dir, err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(fset, filepath.Join(layer.dir, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", name, err)
			}
			for _, spec := range file.Imports {
				path, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatalf("unquote %s in %s: %v", spec.Path.Value, name, err)
				}
				if isStdlibImport(path) {
					continue
				}
				if layer.dir != "../settings" && layer.dir != "../shell" && strings.HasPrefix(path, mygo) {
					continue
				}
				allowed := false
				for _, prefix := range layer.allowed {
					if path == prefix {
						allowed = true
						break
					}
				}
				if !allowed {
					t.Errorf("%s imports %q, which is outside its layer", filepath.Join(layer.dir, name), path)
				}
			}
		}
	}
}

// isStdlibImport reports whether the first element of an import path has no
// dot, which is how the standard library and the module paths differ.
func isStdlibImport(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}
