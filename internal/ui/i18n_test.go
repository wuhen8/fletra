package ui

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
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
	SetLanguage(LanguageChinese)
	t.Cleanup(func() { SetLanguage(LanguageChinese) })
	files, _ := filepath.Glob("*.go")
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") || strings.HasPrefix(path, ".") {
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
			if !ok || (id.Name != "L") {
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
			translated, ok := englishTranslation(source)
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

func TestLocalizedWErrorKeepsChain(t *testing.T) {
	SetLanguage(LanguageEnglish)
	t.Cleanup(func() { SetLanguage(LanguageChinese) })
	base := errors.New("disk full")
	err := fmt.Errorf(L("读取文件失败：%w"), base)
	if !errors.Is(err, base) {
		t.Fatalf("error chain lost: %v", err)
	}
	if got := err.Error(); got != "Failed to read file: disk full" {
		t.Fatalf("localized error = %q", got)
	}
}

func TestEnglishUIHasNoChineseText(t *testing.T) {
	dir := t.TempDir()
	base, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings := base.Store.Settings()
	settings.Language = LanguageEnglish
	if err := base.Store.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	base.Close()

	d, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	t.Cleanup(func() { SetLanguage(LanguageChinese) })
	if currentLocale() != LanguageEnglish {
		t.Fatalf("language = %q, want English", currentLocale())
	}

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	assertNoHan(t, "overview", tt.Texts())
	if tt.HasText("Overview") || !tt.HasText("Packages define content; tasks choose hosts") || !tt.HasText("No hosts yet") {
		t.Fatalf("English overview missing its content or still has a header: %q", tt.Texts())
	}
	if err := clickT(d, tt, "New host"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	assertNoHan(t, "host dialog", tt.Texts())
	if !tt.HasText("New host") || !tt.HasText("Login credential") {
		t.Fatalf("English host dialog missing: %q", tt.Texts())
	}
	d.hostModal = false

	d.openFlows()
	frameT(d, tt)
	assertNoHan(t, "orchestration", tt.Texts())
	d.openTasks()
	frameT(d, tt)
	assertNoHan(t, "tasks", tt.Texts())

	for _, tab := range []string{"language", "terminal", "ssh", "credentials", "secrets", "logs", "shortcuts"} {
		d.settingsTab = tab
		d.openSettings()
		frameT(d, tt)
		assertNoHan(t, "settings "+tab, tt.Texts())
	}
}

func assertNoHan(t *testing.T, page string, texts []string) {
	t.Helper()
	for _, text := range texts {
		if hasHan(text) {
			t.Errorf("%s still contains Chinese text: %q", page, text)
		}
	}
}

func TestLanguageSettingPersistsAfterSave(t *testing.T) {
	SetLanguage(LanguageChinese)
	t.Cleanup(func() { SetLanguage(LanguageChinese) })

	dir := t.TempDir()
	d, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d.settings.Language != LanguageChinese {
		t.Fatalf("default language = %q, want %q", d.settings.Language, LanguageChinese)
	}
	d.settings.Language = LanguageEnglish
	if !d.saveSettings(true) {
		t.Fatalf("saveSettings failed: %s", d.settingsErr)
	}
	if currentLocale() != LanguageEnglish {
		t.Fatalf("language after save = %q, want English", currentLocale())
	}
	d.app.Close()

	d2, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.app.Close()
	if d2.settings.Language != LanguageEnglish || currentLocale() != LanguageEnglish {
		t.Fatalf("language after restart = %q, want English", d2.settings.Language)
	}
}
