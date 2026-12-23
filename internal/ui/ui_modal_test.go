package ui

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestModalLayerDismissalMirrorsCallerFlag: DialogBase can clear its own
// visibility signal without touching the app's open flag, as a press on the
// backdrop does. The frame loop must mirror that back before rebuilding the
// view, or the same dialog is opened again.
func TestModalLayerDismissalMirrorsCallerFlag(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	tt := ui.NewTester(d.rootView, 1000, 700)
	frameT(d, tt)
	frameT(d, tt)
	d.openNewHost()
	frameT(d, tt)
	frameT(d, tt)
	layer := d.modalOpens[&d.hostModal]
	if layer == nil || !layer.Peek() {
		t.Fatal("the host dialog did not open")
	}
	// What Escape or a backdrop press does to the native DialogBase.
	layer.Set(false)
	tt.Frame()
	if d.hostModal {
		t.Fatal("a layer closed from outside left the caller's flag set")
	}
	if d.modalSlots[&d.hostModal] != nil {
		t.Fatal("the closed dialog kept its registered content")
	}
}

func TestModalFooterStaysVisibleInShortWindows(t *testing.T) {
	cases := []struct {
		name  string
		open  func(d *desk)
		label string
	}{
		{"host", func(d *desk) { d.openNewHost() }, "添加主机"},
		{"csv", func(d *desk) { d.csvModal = true }, "导入 0 台"},
		{"credential", func(d *desk) { d.openCredential(nil) }, "添加凭据"},
		{"commands", func(d *desk) { d.openCommands() }, "添加"},
	}
	for _, tc := range cases {
		for _, height := range []float32{300, 440, 600} {
			t.Run(tc.name, func(t *testing.T) {
				d := newTestDesk(t)
				defer d.app.Close()
				tt := ui.NewTester(d.rootView, 608, height)
				frameT(d, tt)
				tc.open(d)
				frameT(d, tt)
				for _, label := range []string{"取消", tc.label} {
					r, ok := tt.Find(label)
					if !ok {
						t.Fatalf("h=%.0f: %q not found", height, label)
					}
					if r.Y < 0 || r.Y+r.H > height+0.5 || r.X+r.W > 608+0.5 {
						t.Fatalf("h=%.0f: %q outside window: %+v", height, label, r)
					}
				}
			})
		}
	}
}

func TestPickerResultDoesNotLeakIntoReopenedHostForm(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	opened := make(chan struct{})
	release := make(chan struct{})
	oldOpen := mygoDialogOpenFile
	mygoDialogOpenFile = func(mygo.OpenDialogOptions) ([]string, error) {
		close(opened)
		<-release
		return []string{"/old/key"}, nil
	}
	defer func() { mygoDialogOpenFile = oldOpen }()

	d.openNewHost()
	seq := d.hostFormSeq
	checked := make(chan struct{})
	d.pickKey(&d.hostForm.KeyPath, func() bool {
		defer close(checked)
		return d.hostModal && d.hostFormSeq == seq
	})
	<-opened
	d.openNewHost()
	close(release)
	<-checked
	d.uiMu.Lock()
	keyPath := d.hostForm.KeyPath
	d.uiMu.Unlock()
	if keyPath != "" {
		t.Fatalf("stale picker wrote %q into the reopened form", keyPath)
	}
}

func TestHostDialogEscapeClosesCallerFlag(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	frameT(d, tt)
	d.openNewHost()
	frameT(d, tt)
	frameT(d, tt)
	if !tt.HasText("新建主机") {
		t.Fatalf("host dialog did not render: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if d.hostModal {
		t.Fatal("Escape left the host dialog flag set")
	}
	if sig := d.modalOpens[&d.hostModal]; sig != nil && sig.Peek() {
		t.Fatal("Escape left the persistent DialogBase signal open")
	}
}
