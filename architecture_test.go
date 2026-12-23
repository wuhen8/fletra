package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const internalPrefix = "github.com/wuhen8/fletra/internal/"

// packageLayers encodes the one-way dependency order between internal
// packages. A package may only import packages on a lower layer, plus any
// same-layer leaf dependency already covered by the explicit exceptions.
var packageLayers = map[string]int{
	"i18n": 0, "model": 0, "term": 0, "agentproto": 0, "secretname": 0, "secretmask": 0, "termlink": 0, "termosc": 0, "pastetext": 0, "ansitext": 0, "termproto": 0, "termsearch": 0,
	"theme": 1, "textenc": 1, "hostproto": 1, "hostimport": 1,
	"hoststats": 1, "atomicfile": 1, "localshell": 1, "localssh": 1,
	"sshconfig": 1, "sshexec": 1, "serialport": 1, "commandblock": 1,
	"inputqueue": 1, "transferfmt": 1,
	"store": 2, "migrate": 2,
	"auth": 3, "agent": 3,
	"core": 4, "service": 5, "flowpkg": 5, "hostdisplay": 2, "ui": 6,
}

func TestInternalPackageLayering(t *testing.T) {
	dirs, err := filepath.Glob("internal/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		pkg := filepath.Base(dir)
		level, ok := packageLayers[pkg]
		if !ok {
			continue
		}
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range f.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil || !strings.HasPrefix(imp, internalPrefix) {
					continue
				}
				dep := strings.TrimPrefix(imp, internalPrefix)
				if strings.Contains(dep, "/") {
					dep = strings.SplitN(dep, "/", 2)[0]
				}
				if pkg == "ui" && dep == "agent" {
					t.Errorf("%s imports internal/agent: the standalone agent must stay independent of the UI", path)
					continue
				}
				depLevel, ok := packageLayers[dep]
				if ok && depLevel >= level {
					t.Errorf("%s imports internal/%s (layer %d), which is not below %s (layer %d)", path, dep, depLevel, pkg, level)
				}
			}
		}
	}
}

func TestInternalPackagesHaveDoc(t *testing.T) {
	dirs, err := filepath.Glob("internal/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		path := filepath.Join(dir, "doc.go")
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			t.Errorf("%s: missing package doc: %v", dir, err)
			continue
		}
		if f.Doc == nil || strings.TrimSpace(f.Doc.Text()) == "" {
			t.Errorf("%s: doc.go has no package comment", dir)
		}
	}
}
