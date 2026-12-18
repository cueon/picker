// Package architecture keeps the folder layout honest: each layer may import
// only the layers listed below, so a shortcut across layers fails the build.
package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const module = "picklist/"

// allowed lists, per top-level folder, the folders it may import from the same
// module. A folder may always import itself.
//
//	domain          pure rules, imports nothing else of ours
//	application     the weekly flow, depends on domain only
//	infrastructure  GenRank client, PostgreSQL, data files; implements the
//	                interfaces that application and domain declare
//	api             HTTP, sits on top of application and domain
//	cmd             wires everything together
var allowed = map[string][]string{
	"domain":         {},
	"application":    {"domain"},
	"infrastructure": {"domain", "application"},
	"api":            {"domain", "application"},
	"cmd":            {"domain", "application", "infrastructure", "api", "web"},
}

func TestLayersOnlyImportInward(t *testing.T) {
	root := filepath.Join("..", "..")
	for layer, deps := range allowed {
		ok := map[string]bool{layer: true}
		for _, d := range deps {
			ok[d] = true
		}
		err := filepath.WalkDir(filepath.Join(root, layer), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range file.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				if !strings.HasPrefix(p, module) {
					continue
				}
				top := strings.Split(strings.TrimPrefix(p, module), "/")[0]
				if !ok[top] {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s imports %s: %s must not depend on %s", rel, p, layer, top)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
