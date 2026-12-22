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
	openFlag := true
	layer := ui.NewSignal(true)
	d.modalSignals = map[*bool]modalBinding{
		&openFlag: {open: layer},
	}
	layer.Set(false)
	d.bumpView()
	if openFlag {
		t.Fatal("a layer closed from outside left the caller's flag set")
	}
	if len(d.modalSignals) != 0 {
		t.Fatal("the closed layer was not released")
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
