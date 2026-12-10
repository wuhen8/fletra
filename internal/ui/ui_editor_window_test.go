package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The editor paints in its own native window, which MyGo 1.0 builds once.
// auxView must tie that tree to the window's own version signal: otherwise
// the window keeps the loading placeholder after the remote read finishes.
func TestAuxiliaryViewRebuildsWithItsVersion(t *testing.T) {
	ver := ui.NewSignal(0)
	label := "正在读取远端文件…"
	tt := ui.NewTester(func() {
		auxView(ver, func() { ui.Text(label) })
	}, 320, 200)
	tt.Frame()
	if !tt.HasText("正在读取远端文件…") {
		t.Fatalf("auxiliary view did not show its first state: %v", tt.Texts())
	}

	label = "文件内容"
	ver.Set(ver.Get() + 1)
	tt.Frame()
	if !tt.HasText("文件内容") || tt.HasText("正在读取远端文件…") {
		t.Fatalf("auxiliary view kept the old state: %v", tt.Texts())
	}
}
