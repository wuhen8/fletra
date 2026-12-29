package ui

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (d *desk) hostGroups() []string {
	seen := map[string]bool{}
	var out []string
	for _, g := range d.app.Store.Groups() {
		g = strings.TrimSpace(g)
		if g == "" || g == "未分组" || seen[g] {
			continue
		}
		seen[g] = true
		out = append(out, g)
	}
	for _, h := range d.hosts {
		g := strings.TrimSpace(h.Group)
		if g == "" || g == "未分组" || seen[g] {
			continue
		}
		seen[g] = true
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}

func (d *desk) hostsInGroup(group string) []HostSummary {
	var out []HostSummary
	for _, h := range d.hosts {
		if h.Group == group {
			out = append(out, h)
		}
	}
	return out
}

func (d *desk) selectGroup(group string) int {
	d.hostSelection().Clear()
	for _, h := range d.hostsInGroup(group) {
		d.hostSelection().Add(h.ID)
	}
	d.multiSelecting = d.hostSelection().Len() > 0
	return d.hostSelection().Len()
}

// tabChipPointer reorders the strip under a dragged chip and tears the tab
// out into its own window when the pointer is released outside the view.
func (d *desk) tabChipPointer(tab workTab, ev ui.PointerEvent, viewW, viewH float32) {
	origin := d.tabChipRect(tab.ID).X
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		b := d.tabChipRect(tab.ID)
		// The close button is a child of the chip and the chip itself takes
		// pointer presses for dragging. Depending on where the press lands,
		// the child may never see it, so the chip keeps a close zone of its
		// own: a press there that does not turn into a drag closes the tab.
		inClose := ev.X >= b.W-30 && ev.X <= b.W-4
		d.tabDrag = tabDragState{
			id: tab.ID, startX: b.X + ev.X, startY: b.Y + ev.Y,
			grabX: ev.X, grabY: ev.Y, pointerX: b.X + ev.X, pointerY: b.Y + ev.Y,
			rect: b, closeArm: inClose,
		}
	case ui.PointerMove:
		if d.tabDrag.id != tab.ID {
			return
		}
		x := origin + ev.X
		y := d.tabDrag.rect.Y + ev.Y
		d.tabDrag.pointerX = x
		d.tabDrag.pointerY = y
		if x-d.tabDrag.startX > -6 && x-d.tabDrag.startX < 6 && y-d.tabDrag.startY > -6 && y-d.tabDrag.startY < 6 {
			return
		}
		d.tabDrag.active = true
		// Captured pointer events keep coming after the cursor leaves the
		// window. Releasing there detaches the terminal into its own
		// native window instead of reordering a tab the user cannot see.
		d.tabDrag.outside = x < 0 || x > viewW || y < 0 || y > viewH
		if !d.tabDrag.outside {
			d.dragTabToPointer(tab.ID, x)
		}
		d.notifyTabDrag()
	case ui.PointerRelease, ui.PointerCancel:
		if d.tabDrag.id != tab.ID {
			return
		}
		active := d.tabDrag.active
		outside := d.tabDrag.outside
		closeArm := d.tabDrag.closeArm
		px, py := d.tabDrag.pointerX, d.tabDrag.pointerY
		d.tabDrag = tabDragState{}
		if !active {
			if closeArm && ev.Kind == ui.PointerRelease {
				d.requestCloseTabs([]workTab{tab})
				d.scheduleView()
			}
			return
		}
		d.notifyTabDrag()
		if ev.Kind == ui.PointerCancel {
			d.invalidate()
			return
		}
		if outside {
			// Paint the real chip once before removing it, so the tab's
			// exit transition starts from the tab the user was dragging,
			// not from the invisible slot used while the ghost follows
			// the pointer.
			d.invalidate()
			time.AfterFunc(16*time.Millisecond, func() {
				mygo.RunOnMain(func() {
					d.detachTabAt(tab.ID, px, py)
				})
			})
			return
		}
		d.dragTabToPointer(tab.ID, origin+ev.X)
		// Rebuild now that the pointer is up: only marking the view dirty
		// waited for another frame, so the dropped tab stayed at its old
		// place until the next click.
		d.invalidate()
	}
}
