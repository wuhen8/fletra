package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func hostGroupInStore(t *testing.T, d *desk, id string) string {
	t.Helper()
	h, ok := d.host(id)
	if !ok {
		t.Fatalf("host %s disappeared", id)
	}
	return h.Group
}

func hostDropPoint(t *testing.T, d *desk) (float32, float32) {
	t.Helper()
	var bottom float32
	for _, r := range d.hostRects {
		if r.Y+r.H > bottom {
			bottom = r.Y + r.H
		}
	}
	if bottom == 0 {
		t.Fatal("no host rows were laid out")
	}
	y := bottom + 22
	if y > 720 {
		t.Fatalf("not enough blank list space below hosts: bottom=%.1f y=%.1f", bottom, y)
	}
	return 100, y
}

func TestHostSidebarBlankMenuCreatesGroup(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Group: "web"})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	x, y := hostDropPoint(t, d)
	tt.RightClickAt(ui.Point{X: x, Y: y})
	frameT(d, tt)
	menu := tt.Menu()
	if !slices.Contains(menu, "新建分组") || !slices.Contains(menu, "新建连接") {
		t.Fatalf("blank list menu = %v, want 新建分组 and 新建连接", menu)
	}
	if err := tt.ChooseMenuItem("新建分组"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.prompt.Open || d.prompt.Title != "新建分组" {
		t.Fatalf("new group prompt = %+v", d.prompt)
	}
	tt.Type("新建组")
	clickT(d, tt, "确定")
	frameT(d, tt)
	if !slices.Contains(d.hostGroups(), "新建组") {
		t.Fatalf("group was not created: %v", d.hostGroups())
	}
}

func TestHostDragSingleAndSelectionToGroup(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := saveHost(t, d.app, HostInput{Name: "prod-web-a", Address: "10.0.0.11", Port: 22, Group: "web"})
	b := saveHost(t, d.app, HostInput{Name: "prod-web-b", Address: "10.0.0.12", Port: 22, Group: "web"})
	c := saveHost(t, d.app, HostInput{Name: "prod-db-a", Address: "10.0.0.21", Port: 22, Group: "db"})
	if err := d.app.Store.AddGroup("empty"); err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)

	// One host dragged onto another group's header.
	hostRect, ok := tt.Find("prod-web-a")
	if !ok {
		t.Fatalf("source host missing: %v", tt.Texts())
	}
	groupRect, ok := tt.Find("db")
	if !ok {
		t.Fatalf("target group missing: %v", tt.Texts())
	}
	tt.Press(ui.Point{X: hostRect.X + hostRect.W/2, Y: hostRect.Y + hostRect.H/2}, 0)
	tt.MoveTo(ui.Point{X: groupRect.X + groupRect.W/2, Y: groupRect.Y + groupRect.H/2})
	if !d.hostDrag.active || !d.hostDrag.hasTarget || d.hostDrag.target != "db" {
		t.Fatalf("single drag state = %+v", d.hostDrag)
	}
	tt.Release(ui.Point{X: groupRect.X + groupRect.W/2, Y: groupRect.Y + groupRect.H/2})
	frameT(d, tt)
	if got := hostGroupInStore(t, d, a.ID); got != "db" {
		t.Fatalf("single host group = %q, want db", got)
	}

	// Select a host in each of two groups, then drag one selected row to an
	// empty group: both selected hosts must move in one drop.
	clickT(d, tt, "prod-web-b")
	frameT(d, tt)
	clickWith(d, tt, ui.Cmd, "prod-db-a")
	frameT(d, tt)
	if !d.multiSelecting || d.hostSelection().Len() != 2 || !d.hostSelection().Has(b.ID) || !d.hostSelection().Has(c.ID) {
		t.Fatalf("selection was not built: multi=%v n=%d", d.multiSelecting, d.hostSelection().Len())
	}
	src, ok := tt.Find("prod-web-b")
	if !ok {
		t.Fatalf("selected source missing: %v", tt.Texts())
	}
	empty, ok := tt.Find("empty")
	if !ok {
		t.Fatalf("empty group missing: %v", tt.Texts())
	}
	tt.Press(ui.Point{X: src.X + src.W/2, Y: src.Y + src.H/2}, 0)
	tt.MoveTo(ui.Point{X: empty.X + empty.W/2, Y: empty.Y + empty.H/2})
	if !d.hostDrag.active || len(d.hostDrag.ids) != 2 {
		t.Fatalf("multi drag state = %+v", d.hostDrag)
	}
	tt.Release(ui.Point{X: empty.X + empty.W/2, Y: empty.Y + empty.H/2})
	frameT(d, tt)
	if got := hostGroupInStore(t, d, b.ID); got != "empty" || hostGroupInStore(t, d, c.ID) != "empty" {
		t.Fatalf("multi drop groups = %q, %q", got, hostGroupInStore(t, d, c.ID))
	}
	if !d.multiSelecting || d.hostSelection().Len() != 2 {
		t.Fatalf("drop changed the selection: multi=%v n=%d", d.multiSelecting, d.hostSelection().Len())
	}
}

func TestHostSidebarBlankMenuWithoutHosts(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	panel, ok := tt.Find("底栏面板")
	if !ok {
		t.Fatalf("bottom panel missing: %v", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: panel.X + 60, Y: panel.Y + panel.H - 30})
	frameT(d, tt)
	menu := tt.Menu()
	if !slices.Contains(menu, "新建分组") || !slices.Contains(menu, "新建连接") {
		t.Fatalf("empty list menu = %v", menu)
	}
}
