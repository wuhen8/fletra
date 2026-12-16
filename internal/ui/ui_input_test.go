package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSecondaryReleaseKeepsContextMenu: a right press opens a native menu
// anchored to the element under it. The release must not rebuild the view,
// or that element is replaced and the menu closes before it can be used.
func TestSecondaryReleaseKeepsContextMenu(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.pointerHeld = true
	d.dirty = false
	d.afterInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 1})
	if d.dirty {
		t.Fatal("releasing the secondary button scheduled a view that would drop the context menu")
	}
}

// TestSecondaryPressDoesNotHoldView: a right press (or macOS Ctrl+click) opens
// a native menu and its release is taken by the menu, not the window. If the
// press marked the view as held, choosing a menu item that opens a dialog
// would leave it waiting for another click on the screen.
func TestSecondaryPressDoesNotHoldView(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)

	d.afterInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 1})
	if d.pointerHeld {
		t.Fatal("secondary press held the view; its release goes to the native menu")
	}
	// What choosing 新建分组 in the native menu does, with no pointer release
	// delivered to the window in between.
	d.promptNewGroup(nil)
	d.bumpView()
	frameT(d, tt)
	if d.bumpPending || d.pointerHeld {
		t.Fatalf("menu action stayed deferred: held=%v pending=%v", d.pointerHeld, d.bumpPending)
	}
	if !tt.HasText("确定") {
		t.Fatalf("new group dialog did not show without another click: %v", tt.Texts())
	}
}
