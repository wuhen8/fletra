package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/wuhen8/fletra/internal/hostdisplay"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

type sideRow struct {
	key   string
	label string
	group string
	host  *HostSummary
}

func (d *desk) sideRows() []sideRow {
	q := strings.ToLower(strings.TrimSpace(d.search))
	matched := map[string]bool{}
	for _, h := range d.filteredHosts() {
		matched[h.ID] = true
	}
	var out []sideRow
	addGroup := func(group, name string) {
		hosts := d.hostsInGroup(group)
		visible := make([]HostSummary, 0, len(hosts))
		for _, h := range hosts {
			if q == "" || matched[h.ID] {
				visible = append(visible, h)
			}
		}
		if q != "" && len(visible) == 0 {
			return
		}
		out = append(out, sideRow{
			key:   "g:" + group,
			label: name,
			group: group,
		})
		if !d.groupExpanded(group) {
			return
		}
		for i := range visible {
			hh := visible[i]
			out = append(out, sideRow{
				key:   "h:" + hh.ID,
				label: hh.Name,
				group: group,
				host:  &hh,
			})
		}
	}
	addGroup("", L("未分组"))
	for _, g := range d.hostGroups() {
		addGroup(g, g)
	}
	return out
}

func (d *desk) groupExpanded(group string) bool {
	if strings.TrimSpace(d.search) != "" {
		return true
	}
	if v, ok := d.expandedGroups[group]; ok {
		return v
	}
	return true
}

func (d *desk) toggleGroup(group string) {
	d.expandedGroups[group] = !d.groupExpanded(group)
}

func multiSelectModifier(mods ui.Modifiers) bool {
	return mods&ui.Cmd != 0 || mods&ui.Super != 0
}

func (d *desk) setGroupSelection(group string, on bool) {
	for _, h := range d.hostsInGroup(group) {
		if on {
			d.hostSelection().Add(h.ID)
		} else {
			d.hostSelection().Delete(h.ID)
		}
	}
}

func (d *desk) groupSelectedCount(group string) int {
	n := 0
	for _, h := range d.hostsInGroup(group) {
		if d.hostSelection().Has(h.ID) {
			n++
		}
	}
	return n
}

func (d *desk) sideRowView(sr sideRow) {
	if sr.host != nil {
		d.hostRowAt(*sr.host, 20)
		return
	}
	d.groupRow(sr.group, sr.label)
}

func (d *desk) groupRow(group, name string) {
	total := len(d.hostsInGroup(group))
	chosen := d.groupSelectedCount(group)
	expanded := d.groupExpanded(group)
	nameColor := s.Palette.Text
	countColor := s.Palette.TextMuted
	rowStyle := []s.Attr{s.Padding(6, 7, 6, 7), s.Gap(5), s.Align(s.Center), s.Radius(9),
		s.Hover(s.Background(s.Palette.SurfaceHover))}
	degree := float32(0)
	if expanded {
		degree = 90
	}
	row := ui.Row().Style(rowStyle...).Children(func() {
		ui.Icon(iconChevron).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted), s.Rotate(degree))
		ui.Icon(iconFolder).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
		ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(nameColor), s.SingleLine(true), s.Grow(1))
		if d.multiSelecting && chosen > 0 {
			ui.Badge(fmt.Sprintf("%d/%d", chosen, total)).Style(s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.Accent))
		} else {
			ui.Textf("%d", total).Style(s.FontSize(10), s.TextColor(countColor))
		}
		if d.multiSelecting {
			state := ui.CheckOff
			if total > 0 {
				switch {
				case chosen == total:
					state = ui.CheckOn
				case chosen > 0:
					state = ui.CheckMixed
				}
			}
			sig := ui.NewSignal(state)
			ui.CheckboxState(sig, "").Label(L("选择本组") + " " + name).Disabled(total == 0).OnChange(func() {
				on := sig.Get() == ui.CheckOn
				d.update(func() {
					if on {
						d.expandedGroups[group] = true
					}
					d.setGroupSelection(group, on)
					d.normalizeSelectionMode()
				})
			})
		}
	})
	row = row.OnClick(func() {
		if multiSelectModifier(ui.Current().Modifiers()) {
			d.update(func() {
				d.multiSelecting = true
				if d.hostSelection().Len() == 0 {
					d.expandedGroups[group] = true
				}
				d.setGroupSelection(group, !(total > 0 && chosen == total))
				d.normalizeSelectionMode()
			})
			return
		}
		d.update(func() { d.toggleGroup(group) })
	})
	row = row.Draw(func(_ *ui.Painter, r ui.Rect) {
		d.groupRects[group] = r
	})
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(L("新建连接")).Icon(groupMenuNewHost).OnClick(func() {
			d.openNewHostInGroup(group)
		})
		m.Item(L("新建分组")).Icon(groupMenuNew).OnClick(func() {
			d.promptNewGroup(nil)
		})
		m.Item(L("重命名分组")).Icon(groupMenuRename).Disabled(group == "").OnClick(func() {
			d.promptRenameGroup(group)
		})
		m.Item(L("删除分组")).Icon(groupMenuDelete).Danger().Disabled(group == "").OnClick(func() {
			d.removeGroupNow(group)
		})
		m.Separator()
		m.Item(L("导入主机到「") + name + "」").OnClick(func() {
			d.openCSVImportForGroup(group)
		})
		m.Item(L("新建任务并选中整组")).OnClick(func() {
			if len(d.hostsInGroup(group)) == 0 {
				d.toastErr(L("该分组没有主机"))
			} else {
				d.newTaskForGroup(group)
			}
		})
	})
}

func (d *desk) hostRowAt(h HostSummary, indent int) {
	chosen := d.hostSelection().Has(h.ID)
	st := d.status[h.ID]
	cursor := s.CursorGrab
	if d.hostDrag.active && d.hostDrag.sourceID == h.ID {
		cursor = s.CursorGrabbing
	}

	rowStyle := []s.Attr{s.Padding(5, 7, 5, float32(8+indent)), s.Gap(7), s.Align(s.Center), s.Radius(9), s.Cursor(cursor)}
	if chosen {
		rowStyle = append(rowStyle, s.Background(s.Palette.Accent.Alpha(0.16)))
	} else {
		rowStyle = append(rowStyle, s.Hover(s.Background(s.Palette.SurfaceHover)))
	}

	row := ui.Row().Style(rowStyle...).Children(func() {
		hostProtocolTile(hostproto.ProtocolOf(h), st, true)
		ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				ui.Text(h.Name).Style(s.FontSize(12), s.SingleLine(true), s.Grow(1)).Tooltip(L("拖动更换分组"))
				if h.HasKey {
					ui.Icon(iconKey).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted)).Tooltip(h.AuthLabel)
				}
				if h.HasPassword {
					ui.Icon(iconLock).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted)).Tooltip(h.AuthLabel)
				}
			})
			ui.Text(hostTileDetail(h)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).
				Tooltip(hostdisplay.ProtocolLine(h))
		})
		if d.multiSelecting {
			on := ui.NewSignal(chosen)
			ui.Checkbox(on, "").Label(L("选择 ") + h.Name).OnChange(func() {
				d.update(func() {
					if on.Get() {
						d.hostSelection().Add(h.ID)
					} else {
						d.hostSelection().Delete(h.ID)
					}
					d.normalizeSelectionMode()
				})
			})
		}
	})
	targets := []string{h.ID}
	multi := chosen && d.hostSelection().Len() > 1
	if multi {
		targets = d.selectedIDs()
	}
	row = row.OnClick(func() {
		if d.skipHostClick == h.ID {
			d.skipHostClick = ""
			return
		}
		d.rememberSelectionBeforeClick(h.ID, ui.Current().Now())
		if multiSelectModifier(ui.Current().Modifiers()) {
			d.multiSelecting = true
			if d.hostSelection().Has(h.ID) {
				d.hostSelection().Delete(h.ID)
			} else {
				d.hostSelection().Add(h.ID)
			}
			d.normalizeSelectionMode()
			return
		}
		d.selectSingleHost(h.ID)
	})
	row = row.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			now := ui.Current().Now()
			second := false
			if multiSelectModifier(ev.Mods) {
				d.lastPressID = ""
				d.lastPressAt = time.Time{}
			} else {
				second = d.doublePressed(h.ID, now)
				if ev.Clicks >= 2 {
					second = true
				}
			}
			if second {
				d.lastPressID = ""
				d.lastPressAt = time.Time{}
				if d.hostDrag.active {
					d.hostDrag = hostDragState{}
					d.notifyHostDrag()
				}
				d.skipHostClick = h.ID
				d.restoreSelectionBeforeDoubleClick(h.ID, now)
				d.update(func() { d.openHostDoubleClick(h) })
				return
			}
			d.skipHostClick = ""
			b := d.hostRects[h.ID]
			if b.W <= 0 {
				return
			}
			if d.multiSelecting && ev.X > b.W-28 {
				return
			}
			x, y := b.X+ev.X, b.Y+ev.Y
			d.hostDrag = hostDragState{
				sourceID: h.ID,
				ids:      hostDragIDs(d, h),
				startX:   x,
				startY:   y,
				pointerX: x,
				pointerY: y,
			}
		case ui.PointerMove:
			if d.hostDrag.sourceID != h.ID || ev.Button != 0 {
				return
			}
			b, ok := d.hostRects[h.ID]
			if !ok {
				return
			}
			x, y := b.X+ev.X, b.Y+ev.Y
			d.hostDrag.pointerX, d.hostDrag.pointerY = x, y
			if !d.hostDrag.active {
				dx, dy := x-d.hostDrag.startX, y-d.hostDrag.startY
				if dx*dx+dy*dy < 36 {
					return
				}
				d.hostDrag.active = true
			}
			d.hostDrag.target, d.hostDrag.hasTarget = d.hostDropGroupAt(x, y)
			d.notifyHostDrag()
		case ui.PointerRelease, ui.PointerCancel:
			if d.hostDrag.sourceID != h.ID {
				return
			}
			active := d.hostDrag.active
			ids := append([]string(nil), d.hostDrag.ids...)
			x, y := d.hostDrag.pointerX, d.hostDrag.pointerY
			if b, ok := d.hostRects[h.ID]; ok {
				x, y = b.X+ev.X, b.Y+ev.Y
			}
			group, hasTarget := d.hostDropGroupAt(x, y)
			d.hostDrag = hostDragState{}
			if !active {
				return
			}
			d.notifyHostDrag()
			if ev.Kind == ui.PointerRelease && hasTarget {
				d.update(func() { d.moveHostsToGroup(ids, group) })
			}
			d.scheduleView()
		}
	})
	row = row.Draw(func(_ *ui.Painter, r ui.Rect) {
		d.hostRects[h.ID] = r
	})
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(L("连接")).OnClick(func() {
			d.connectHosts(targets)
		})
		// Editing applies to one host only, so a multi-selection leaves it out
		// instead of guessing which row the user meant.
		if len(targets) == 1 {
			m.Item(L("编辑主机")).OnClick(func() {
				d.editHost(h)
			})
		}
		deleteLabel := L("删除")
		if hostproto.IsAgent(h.Protocol) && len(targets) == 1 {
			deleteLabel = L("隐藏")
		} else if multi {
			allAgents := true
			for _, id := range targets {
				hh, ok := d.host(id)
				if !ok || !hostproto.IsAgent(hh.Protocol) {
					allAgents = false
					break
				}
			}
			if allAgents {
				deleteLabel = L("隐藏")
			}
		}
		m.Item(deleteLabel).OnClick(func() {
			d.confirmDeleteHosts(targets)
		})
	})
}
