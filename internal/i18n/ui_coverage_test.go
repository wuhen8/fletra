package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var formatVerbPattern = regexp.MustCompile(`%[#0\- +']*[0-9*]*(\.[0-9*]+)?[a-zA-Z%]`)

func formatVerbs(s string) []string {
	all := formatVerbPattern.FindAllString(s, -1)
	out := make([]string, 0, len(all))
	for _, v := range all {
		if v != "%%" {
			out = append(out, v)
		}
	}
	return out
}

func TestEnglishDictionaryCoversAllUIStrings(t *testing.T) {
	files, _ := filepath.Glob("../ui/*.go")
	commandFiles, _ := filepath.Glob("../commandblock/*.go")
	files = append(files, commandFiles...)
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 1 {
				return true
			}
			id, ok := call.Fun.(*ast.Ident)
			if !ok || id.Name != "L" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			source, err := strconv.Unquote(lit.Value)
			if err != nil || !hasHan(source) {
				return true
			}
			translated, ok := localeMessages[LanguageEnglish][source]
			if !ok || strings.TrimSpace(translated) == "" {
				t.Errorf("%s: missing English translation for %q", path, source)
				return true
			}
			if a, b := formatVerbs(source), formatVerbs(translated); len(a) != len(b) {
				t.Errorf("%s: format verbs differ for %q -> %q (%v vs %v)", path, source, translated, a, b)
			} else {
				for i := range a {
					if a[i] != b[i] {
						t.Errorf("%s: format verb %d differs for %q -> %q (%v vs %v)", path, i, source, translated, a, b)
						break
					}
				}
			}
			return true
		})
	}
}
