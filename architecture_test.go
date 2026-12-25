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

const (
	internalPrefix = "github.com/wuhen8/fletra/internal/"
	uiFramework    = "github.com/egoist/mygo"
)

// packageLayers encodes the one-way dependency order between internal
// packages. A package may only import packages on a strictly lower layer.
var packageLayers = map[string]int{
	// 0: pure domain types, protocols and text helpers.
	"i18n": 0, "model": 0, "term": 0, "agentproto": 0,
	"secretname": 0, "secretmask": 0, "termlink": 0, "termosc": 0,
	"pastetext": 0, "ansitext": 0, "termproto": 0, "termsearch": 0,
	// 1: stateless infrastructure and protocol adapters.
	"theme": 1, "textenc": 1, "hostproto": 1, "hostimport": 1,
	"hoststats": 1, "atomicfile": 1, "localshell": 1, "localssh": 1,
	"sshconfig": 1, "sshexec": 1, "serialport": 1, "commandblock": 1,
	"inputqueue": 1, "transferfmt": 1, "updatecheck": 1,
	// 2: persistence and presentation-value helpers.
	"store": 2, "migrate": 2, "hostdisplay": 2,
	// 3: authentication and the standalone agent.
	"auth": 3, "agent": 3,
	// 4: SSH/session domain core.
	"core": 4,
	// 5: application services and import/export workflows.
	"service": 5, "flowpkg": 5,
	// 6: MyGo UI.
	"ui": 6,
}

// uiFrameworkAllowed lists the only internal packages that may depend on the
// MyGo UI framework. Everything else must stay framework-agnostic.
var uiFrameworkAllowed = map[string]bool{
	"ui":    true,
	"theme": true,
}

func parseImports(t *testing.T, dir string, includeTests bool) map[string][]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, path := range files {
		if !includeTests && strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			out[imp] = append(out[imp], path)
		}
	}
	return out
}

func TestInternalPackageLayering(t *testing.T) {
	dirs, err := filepath.Glob("internal/*")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		pkg := filepath.Base(dir)
		seen[pkg] = true
		level, ok := packageLayers[pkg]
		if !ok {
			t.Errorf("internal/%s is not registered in packageLayers", pkg)
			continue
		}
		for imp, paths := range parseImports(t, dir, false) {
			if !strings.HasPrefix(imp, internalPrefix) {
				continue
			}
			dep := strings.TrimPrefix(imp, internalPrefix)
			if strings.Contains(dep, "/") {
				dep = strings.SplitN(dep, "/", 2)[0]
			}
			if pkg == "ui" && dep == "agent" {
				for _, path := range paths {
					t.Errorf("%s imports internal/agent: the standalone agent must stay independent of the UI", path)
				}
				continue
			}
			depLevel, ok := packageLayers[dep]
			if !ok {
				for _, path := range paths {
					t.Errorf("%s imports internal/%s, which is not registered in packageLayers", path, dep)
				}
				continue
			}
			if depLevel >= level {
				for _, path := range paths {
					t.Errorf("%s imports internal/%s (layer %d), which is not below %s (layer %d)", path, dep, depLevel, pkg, level)
				}
			}
		}
	}
	for pkg := range packageLayers {
		if !seen[pkg] {
			t.Errorf("packageLayers registers internal/%s, which no longer exists", pkg)
		}
	}
}

func TestUIFrameworkBoundary(t *testing.T) {
	dirs, err := filepath.Glob("internal/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		pkg := filepath.Base(dir)
		if uiFrameworkAllowed[pkg] {
			continue
		}
		for imp, paths := range parseImports(t, dir, false) {
			if imp != uiFramework && !strings.HasPrefix(imp, uiFramework+"/") {
				continue
			}
			for _, path := range paths {
				t.Errorf("%s imports the UI framework: only internal/ui and internal/theme may depend on MyGo", path)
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
