package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNewLocalTerminalTakesFocus(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	defer d.closeAllLocalTerminals()

	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	d.focusLocalSession(ls.ID)

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if !d.localSessionRunning(ls) {
		t.Fatalf("local shell did not start: %q", tt.Texts())
	}
	if !tt.Focused("本地终端 sh") {
		t.Fatalf("new local terminal not focused: %q", tt.Texts())
	}
}

func TestLocalTerminalDoesNotStealSearchFocus(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	defer d.closeAllLocalTerminals()

	ls := seedLocalSession(t, d)
	w := &fakeTermWriter{}
	ls.Term.shell = w
	d.focusLocalSession(ls.ID)

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if !tt.Focused("本地终端 sh") {
		t.Fatalf("local terminal did not take the initial focus: %q", tt.Texts())
	}

	if err := tt.Click("搜索主机"); err != nil {
		t.Fatalf("click search: %v", err)
	}
	frameT(d, tt)
	tt.Type("abc")
	frameT(d, tt)
	if d.search != "abc" {
		t.Fatalf("search box did not keep the focus, search=%q terminal=%q", d.search, w.String())
	}
	if got := w.String(); got != "" {
		t.Fatalf("typing in the search box leaked to the terminal: %q", got)
	}
}

func TestTabReachesFocusedLocalTerminal(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	defer d.closeAllLocalTerminals()

	ls := seedLocalSession(t, d)
	w := &fakeTermWriter{}
	ls.Term.shell = w
	d.focusLocalSession(ls.ID)

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if !tt.Focused("本地终端 sh") {
		t.Fatalf("local terminal did not take the initial focus: %q", tt.Texts())
	}
	tt.Type("cd /u")
	tt.Key(0, ui.KeyTab)
	frameT(d, tt)
	if got := w.String(); !strings.HasSuffix(got, "\t") {
		t.Fatalf("Tab did not reach the shell, wrote %q", got)
	}
}

func TestTabStaysInTerminalFromToolbarFocus(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	defer d.closeAllLocalTerminals()

	ls := seedLocalSession(t, d)
	w := &fakeTermWriter{}
	ls.Term.shell = w
	d.focusLocalSession(ls.ID)

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if !tt.Focused("本地终端 sh") {
		t.Fatalf("local terminal did not take the initial focus: %q", tt.Texts())
	}
	if err := tt.Click("展开代码块"); err != nil {
		t.Fatalf("click toolbar: %v", err)
	}
	frameT(d, tt)
	tt.Key(0, ui.KeyTab)
	frameT(d, tt)
	if got := w.String(); !strings.HasSuffix(got, "\t") {
		t.Fatalf("Tab left the terminal instead of completing, wrote %q (screen=%s termFocus=%s)", got, d.screen, d.termFocus)
	}
}
