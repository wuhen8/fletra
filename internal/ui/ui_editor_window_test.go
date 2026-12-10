package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The editor paints in its own native window, which MyGo 1.0 builds once.
// watchView must tie that tree to the app's version signal: otherwise the
// window keeps the loading placeholder after the remote read finishes.
func TestAuxiliaryViewRebuildsWithAppVersion(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()

	label := "正在读取远端文件…"
	tt := ui.NewTester(func() {
		d.watchView(func() { ui.Text(label) })
	}, 320, 200)
	frameT(d, tt)
	if !tt.HasText("正在读取远端文件…") {
		t.Fatalf("auxiliary view did not show its first state: %v", tt.Texts())
	}

	label = "文件内容"
	frameT(d, tt)
	if !tt.HasText("文件内容") || tt.HasText("正在读取远端文件…") {
		t.Fatalf("auxiliary view kept the old state: %v", tt.Texts())
	}
}
