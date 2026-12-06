package core

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var banned = []string{
	"net", "os", "io/ioutil", "io/fs", "syscall", "plugin", "database/sql",
	"log", "log/slog", "unsafe",
}

const modulePrefix = "github.com/uoft-tmi/ai-gateway/"

// TestCoreStaysPure fails if core/ imports anything that touches the outside world.
func TestCoreStaysPure(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || filepath.Dir(path) == "." {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if isBanned(imp) {
				t.Errorf("%s imports %q, which core/ must not use", path, imp)
			}
			if strings.HasPrefix(imp, modulePrefix) && !strings.HasPrefix(imp, modulePrefix+"internal/core/") {
				t.Errorf("%s imports %q, which is outside core/", path, imp)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func isBanned(imp string) bool {
	for _, b := range banned {
		if imp == b || strings.HasPrefix(imp, b+"/") {
			return true
		}
	}
	return false
}
