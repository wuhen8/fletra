package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHostEditorNameKeepsCaretInTheMiddle(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "caret-host", Address: "10.0.0.1", Port: 22})
	d.reloadHosts()
	d.editHost(h)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	frameT(d, tt)
	if err := tt.Click("名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("a")
	frameT(d, tt)
	tt.Type("b")
	frameT(d, tt)
	tt.Type("c")
	frameT(d, tt)
	if d.hostForm.Name != "caret-hostabc" {
		t.Fatalf("host name = %q, want caret-hostabc: a dialog field took only one character", d.hostForm.Name)
	}
	tt.Key(0, ui.KeyLeft)
	frameT(d, tt)
	tt.Type("X")
	frameT(d, tt)
	tt.Type("Y")
	frameT(d, tt)
	if d.hostForm.Name != "caret-hostabXYc" {
		t.Fatalf("host name = %q, want caret-hostabXYc: the caret moved to the end on rebuild", d.hostForm.Name)
	}
	if !tt.Focused("名称") {
		t.Fatal("the dialog field lost the focus")
	}
}

func TestTextTypingDoesNotRebuildView(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "typing-host", Address: "10.0.0.1", Port: 22})
	d.reloadHosts()
	d.editHost(h)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	frameT(d, tt)
	if err := tt.Click("名称"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	base := d.ver.Get()
	tt.Type("xyz")
	if d.hostForm.Name != "typing-hostxyz" {
		t.Fatalf("host name = %q", d.hostForm.Name)
	}
	if d.ver.Get() != base {
		t.Fatalf("typing rebuilt the view: version %d -> %d", base, d.ver.Get())
	}
}

func TestViewKeepsItsRootAcrossUpdates(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "root-host", Address: "10.0.0.9", Port: 22})
	d.reloadHosts()
	d.editHost(h)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	root := d.rootEl
	d.bumpView()
	tt.Frame()
	if d.rootEl != root {
		t.Fatal("an update rebuilt the window root instead of only its regions")
	}
}

func TestOpeningOneDialogKeepsAnotherDialogLayer(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "layer-host", Address: "10.0.0.7", Port: 22})
	d.reloadHosts()
	d.editHost(h)
	d.commandsModal = true
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	frameT(d, tt)
	hostOpen := d.modalOpens[&d.hostModal]
	commandOpen := d.modalOpens[&d.commandsModal]
	pickerOpen := d.modalOpens[&d.blockSecretPicker]
	if hostOpen == nil || !hostOpen.Peek() {
		t.Fatal("host dialog did not open")
	}
	if commandOpen == nil || !commandOpen.Peek() {
		t.Fatal("command dialog did not open")
	}
	if pickerOpen == nil || pickerOpen.Peek() {
		t.Fatal("picker dialog opened early")
	}
	d.blockSecretPicker = true
	d.bumpView()
	tt.Frame()
	tt.Frame()
	if d.modalOpens[&d.hostModal] != hostOpen || !hostOpen.Peek() {
		t.Fatal("opening the picker replaced or closed the host dialog layer")
	}
	if d.modalOpens[&d.commandsModal] != commandOpen || !commandOpen.Peek() {
		t.Fatal("opening the picker replaced or closed the command dialog layer")
	}
	if d.modalOpens[&d.blockSecretPicker] != pickerOpen || !pickerOpen.Peek() {
		t.Fatal("opening the picker did not open its persistent layer")
	}
}
