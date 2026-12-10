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
