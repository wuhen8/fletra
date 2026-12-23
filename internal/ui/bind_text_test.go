package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The desk keeps one signal per text field so MyGo can carry caret,
// selection and undo history across the rebuild that remakes the field.
func TestTextFieldCarriesUndoAcrossRebuild(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "alpha-host", Address: "10.0.0.1", Port: 22})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.Click("搜索主机"); err != nil {
		t.Fatal(err)
	}
	tt.Type("a")
	frameT(d, tt)
	tt.Advance(2 * time.Second)
	tt.Type("b")
	frameT(d, tt)
	if d.search != "ab" {
		t.Fatalf("search = %q, want ab", d.search)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	frameT(d, tt)
	if d.search != "a" {
		t.Fatalf("after undo search = %q, want a", d.search)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	frameT(d, tt)
	if d.search != "ab" {
		t.Fatalf("after redo search = %q, want ab", d.search)
	}
	if !tt.Focused("搜索主机") {
		t.Fatal("search field lost focus across undo/redo rebuilds")
	}
}

// An app write to the bound string reaches the field on the next rebuild,
// and typing continues from that programmatic value.
func TestTextFieldTakesProgrammaticValueOnRebuild(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "alpha-host", Address: "10.0.0.1", Port: 22})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.Click("搜索主机"); err != nil {
		t.Fatal(err)
	}
	tt.Type("ab")
	frameT(d, tt)
	d.search = "reset"
	frameT(d, tt)
	tt.Type("X")
	frameT(d, tt)
	if d.search != "resetX" {
		t.Fatalf("search = %q, want resetX", d.search)
	}
	if !tt.Focused("搜索主机") {
		t.Fatal("search field lost focus after programmatic value")
	}
}

// The sidebar, task, flow and secret picker search boxes use MyGo's native
// SearchField: Escape clears a non-empty query and keeps the focus.
func TestSearchFieldEscapeClears(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "alpha-host", Address: "10.0.0.1", Port: 22})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.Click("搜索主机"); err != nil {
		t.Fatal(err)
	}
	tt.Type("alpha")
	frameT(d, tt)
	if d.search != "alpha" {
		t.Fatalf("search = %q, want alpha", d.search)
	}
	tt.Key(0, ui.KeyEscape)
	frameT(d, tt)
	if d.search != "" {
		t.Fatalf("Escape left search = %q, want empty", d.search)
	}
	if !tt.Focused("搜索主机") {
		t.Fatal("search field lost focus after Escape clear")
	}
}
