package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// hostDragState is one drag of one or more sidebar hosts. The source row owns
// the pointer for the whole gesture; target groups are resolved from the rects
// painted in the previous frame.
type hostDragState struct {
	sourceID  string
	ids       []string
	startX    float32
	startY    float32
	pointerX  float32
	pointerY  float32
	active    bool
	target    string
	hasTarget bool
}

func hostDragIDs(d *desk, h HostSummary) []string {
	if d.multiSelecting && d.selection.Has(h.ID) && d.selection.Len() > 1 {
		return d.selectedIDs()
	}
	return []string{h.ID}
}

func rectHasPoint(r ui.Rect, x, y float32) bool {
	return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

// hostDropGroupAt resolves a drop over a group header or any host row in that
// group. Dropping onto a child row therefore targets its group instead of
// requiring pixel-perfect aim at the header.
func (d *desk) hostDropGroupAt(x, y float32) (string, bool) {
	for id, r := range d.hostRects {
		if !rectHasPoint(r, x, y) {
			continue
		}
		if h, ok := d.host(id); ok {
			return normalizeGroupName(h.Group), true
		}
	}
	for group, r := range d.groupRects {
		if rectHasPoint(r, x, y) {
			return group, true
		}
	}
	return "", false
}

func (d *desk) moveHostsToGroup(ids []string, group string) {
	group = normalizeGroupName(group)
	moved, err := d.app.store.MoveHostsToGroup(ids, group)
	if err != nil {
		d.toastErr(err.Error())
		return
	}
	if moved == 0 {
		return
	}
	d.groupExpandedSet(group, true)
	d.reloadHosts()
	d.toast(fmt.Sprintf(L("已将 %d 台主机移到「%s」"), moved, groupDisplayName(group)))
}

// hostDragGhost is deliberately quiet: one compact pill that tells how many
// hosts are moving and, once over a group, where they will land.
func (d *desk) hostDragGhost(c *ui.Context) {
	if !d.hostDrag.active || len(d.hostDrag.ids) == 0 {
		return
	}
	t := c.Theme()
	label := fmt.Sprintf(L("移动 %d 台主机"), len(d.hostDrag.ids))
	if d.hostDrag.hasTarget {
		label = fmt.Sprintf(L("移到「%s」"), groupDisplayName(d.hostDrag.target))
	}
	ui.Overlay(c, func() {
		ui.Row(c).Absolute().Left(d.hostDrag.pointerX+13).Top(d.hostDrag.pointerY+10).
			Padding(4, 9).Gap(5).Radius(8).Background(t.Surface).
			Border(1, t.Accent.Alpha(0.40)).Shadow(0, 7, 20, 0, ui.RGBA(20, 17, 26, 0.16)).
			IgnoreInput(true).MaxWidth(250).Children(func() {
			ui.Icon(c, iconServer).Size(12, 12).TextColor(t.Accent)
			ui.Text(c, label).FontSize(10).TextColor(t.Text).SingleLine()
		})
	})
}
