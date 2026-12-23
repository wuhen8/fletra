package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func deferredClose(t *testing.T, d *desk) {
	t.Helper()
	t.Cleanup(d.app.Close)
}

// doubleClickLabel double-clicks the element labeled s: one click counted
// twice by the platform, as a fast second press is.
func doubleClickLabel(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	tt.Advance(time.Second)
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no element labeled %q", label)
	}
	// The first click makes the row the element last clicked, so the
	// platform's count of 2 is a double click on it, not on a new one.
	tt.ClickCount(r.Center(), 1)
	r, ok = tt.Find(label)
	if !ok {
		t.Fatalf("no element labeled %q", label)
	}
	tt.ClickCount(r.Center(), 2)
	tt.Frame()
}

func TestSidebarModifierSelection(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	a, err := NewHosts(d.app).Save(HostInput{Name: "prod-a", Address: "127.0.0.1", Port: 1, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewHosts(d.app).Save(HostInput{Name: "prod-b", Address: "127.0.0.1", Port: 1, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1200, 820)
	tt.Frame()
	if _, ok := tt.Find("选择 prod-a"); ok {
		t.Fatalf("checkbox should stay hidden before multi-select: %q", tt.Texts())
	}

	if err := clickWith(d, tt, ui.Cmd, "prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.hostSelection().Has(a.ID) || d.hostSelection().Len() != 1 || d.screen != screenOverview {
		t.Fatalf("cmd-click select: selected=%v screen=%s", d.selectedIDs(), d.screen)
	}
	if _, ok := tt.Find("选择 prod-a"); !ok {
		t.Fatalf("checkbox not shown after starting selection: %q", tt.Texts())
	}
	if err := clickWith(d, tt, ui.Cmd, "prod-b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.hostSelection().Has(b.ID) || d.hostSelection().Len() != 2 {
		t.Fatalf("cmd-click add: selected=%v", d.selectedIDs())
	}
	if err := clickT(d, tt, "选择 prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.hostSelection().Has(a.ID) || d.hostSelection().Len() != 1 {
		t.Fatalf("checkbox toggle off: selected=%v", d.selectedIDs())
	}
	if err := clickWith(d, tt, ui.Cmd, "prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.hostSelection().Has(a.ID) || d.hostSelection().Len() != 2 {
		t.Fatalf("cmd-click re-add: selected=%v", d.selectedIDs())
	}

	// A plain row click only selects and must not open a session.
	tt.Advance(time.Second)
	if err := clickT(d, tt, "prod-b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.hostSelection().Len() != 1 || !d.hostSelection().Has(b.ID) || d.multiSelecting {
		t.Fatalf("plain click selection: selected=%v multi=%v", d.selectedIDs(), d.multiSelecting)
	}
	if d.screen != screenOverview || d.tabIndex("host:"+b.ID) >= 0 {
		t.Fatalf("plain click opened a session: screen=%s current=%s tabs=%+v", d.screen, d.current, d.tabs)
	}
	if _, ok := tt.Find("连接所选"); ok {
		t.Fatalf("batch bar should stay hidden for a single selection: %q", tt.Texts())
	}
	if _, ok := tt.Find("选择 prod-b"); ok {
		t.Fatalf("checkbox should stay hidden for a single selection: %q", tt.Texts())
	}

	// Give the host a live session before double-clicking: the double click then
	// adds another tab with a fake shell instead of starting a real connection,
	// so this selection test stays free of background dialing.
	d.ensureHostTab(b.ID)
	d.terms[b.ID] = newTermState()
	d.terms[b.ID].shell = &sessionTestShell{}
	d.terms["host:"+b.ID+"#2"] = newTermState()
	d.terms["host:"+b.ID+"#2"].shell = &sessionTestShell{}
	d.status[b.ID] = "connected"

	// Double click opens another session; the first click was harmless.
	doubleClickLabel(t, tt, "prod-b")
	if d.screen != screenHost || d.current != b.ID {
		t.Fatalf("double click: screen=%s current=%s", d.screen, d.current)
	}
	if d.tabIndex("host:"+b.ID) < 0 {
		t.Fatalf("double click did not create a tab: %+v", d.tabs)
	}
	if d.hostSelection().Len() != 1 || !d.hostSelection().Has(b.ID) || d.multiSelecting {
		t.Fatalf("double click selection: %v multi=%v", d.selectedIDs(), d.multiSelecting)
	}
}

func TestModifierClickDoesNotOpenHost(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	a, err := NewHosts(d.app).Save(HostInput{Name: "prod-a", Address: "127.0.0.1", Port: 1, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)

	if err := clickWith(d, tt, ui.Cmd, "prod-a"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.multiSelecting || !d.hostSelection().Has(a.ID) {
		t.Fatalf("first modifier click selection: multi=%v selected=%v", d.multiSelecting, d.selectedIDs())
	}
	if err := clickWith(d, tt, ui.Cmd, "prod-a"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.screen != screenOverview || d.tabIndex("host:"+a.ID) >= 0 {
		t.Fatalf("modifier click opened host: screen=%s tabs=%+v", d.screen, d.tabs)
	}
	if d.hostSelection().Len() != 0 || d.multiSelecting {
		t.Fatalf("second modifier click did not toggle off: multi=%v selected=%v", d.multiSelecting, d.selectedIDs())
	}
}

func TestOpeningHostKeepsSidebarSelection(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	a, err := NewHosts(d.app).Save(HostInput{Name: "prod-a", Address: "127.0.0.1", Port: 1, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewHosts(d.app).Save(HostInput{Name: "prod-b", Address: "127.0.0.1", Port: 1, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)

	if err := clickWith(d, tt, ui.Cmd, "prod-a"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if err := clickWith(d, tt, ui.Cmd, "prod-b"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.multiSelecting || d.hostSelection().Len() != 2 || !d.hostSelection().Has(a.ID) || !d.hostSelection().Has(b.ID) {
		t.Fatalf("multi selection setup: multi=%v selected=%v", d.multiSelecting, d.selectedIDs())
	}

	d.ensureHostTab(b.ID)
	d.terms[b.ID] = newTermState()
	d.terms[b.ID].shell = &sessionTestShell{}
	d.terms["host:"+b.ID+"#2"] = newTermState()
	d.terms["host:"+b.ID+"#2"].shell = &sessionTestShell{}
	d.status[b.ID] = "connected"
	doubleClickLabel(t, tt, "prod-b")
	if d.screen != screenHost || d.current != b.ID {
		t.Fatalf("double click did not open host: screen=%s current=%s", d.screen, d.current)
	}
	if !d.multiSelecting || d.hostSelection().Len() != 2 || !d.hostSelection().Has(a.ID) || !d.hostSelection().Has(b.ID) {
		t.Fatalf("double click changed multi selection: multi=%v selected=%v", d.multiSelecting, d.selectedIDs())
	}

	d.ensureHostTab(a.ID)
	d.terms[a.ID] = newTermState()
	d.terms[a.ID].shell = &sessionTestShell{}
	d.status[a.ID] = "connected"
	d.openHostPrimary(hostSummaryOr(d, a.ID))
	if d.current != a.ID {
		t.Fatalf("second host did not become current: %s", d.current)
	}
	if !d.multiSelecting || d.hostSelection().Len() != 2 || !d.hostSelection().Has(a.ID) || !d.hostSelection().Has(b.ID) {
		t.Fatalf("opening another host changed selection: multi=%v selected=%v", d.multiSelecting, d.selectedIDs())
	}
}

func TestGroupCheckboxSelection(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	a, err := NewHosts(d.app).Save(HostInput{Name: "prod-a", Address: "127.0.0.1", Port: 22, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewHosts(d.app).Save(HostInput{Name: "prod-b", Address: "127.0.0.1", Port: 22, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.app.Store.AddGroup("开发"); err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.expandedGroups["生产"] = false
	tt := ui.NewTester(d.rootView, 1200, 820)
	tt.Frame()
	if _, ok := tt.Find("选择本组 生产"); ok {
		t.Fatalf("group checkbox should stay hidden before multi-select: %q", tt.Texts())
	}

	if err := clickWith(d, tt, ui.Cmd, "生产"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.hostSelection().Len() != 2 || !d.hostSelection().Has(a.ID) || !d.hostSelection().Has(b.ID) {
		t.Fatalf("cmd-click group select: %v", d.selectedIDs())
	}
	if !d.groupExpanded("生产") {
		t.Fatalf("group selection did not expand the group")
	}
	if _, ok := tt.Find("选择本组 生产"); !ok {
		t.Fatalf("group checkbox not shown after starting selection: %q", tt.Texts())
	}

	if err := clickT(d, tt, "选择 prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.hostSelection().Has(a.ID) || d.hostSelection().Len() != 1 {
		t.Fatalf("host checkbox toggle: %v", d.selectedIDs())
	}
	if !d.groupExpanded("生产") {
		t.Fatalf("host checkbox changed group expansion")
	}

	// Mixed group: clicking the group box selects the rest of the group.
	if err := clickT(d, tt, "选择本组 生产"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.hostSelection().Len() != 2 || !d.hostSelection().Has(a.ID) {
		t.Fatalf("mixed group select all: %v", d.selectedIDs())
	}
	if err := clickT(d, tt, "选择本组 生产"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.hostSelection().Len() != 0 {
		t.Fatalf("group checkbox clear: %v", d.selectedIDs())
	}
	if _, ok := tt.Find("选择本组 生产"); ok {
		t.Fatalf("group checkbox still shown after clearing selection: %q", tt.Texts())
	}
}

func TestHostContextMenuUsesSelection(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	a, err := NewHosts(d.app).Save(HostInput{Name: "prod-a", Address: "127.0.0.1", Port: 1})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewHosts(d.app).Save(HostInput{Name: "prod-b", Address: "127.0.0.1", Port: 1})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.hostSelection().Add(a.ID)
	d.hostSelection().Add(b.ID)
	tt := ui.NewTester(d.rootView, 1200, 820)
	tt.Frame()

	if err := tt.RightClick("prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	menu := tt.Menu()
	for _, stale := range []string{"打开主机", "连接终端", "连接选中的 2 台主机", "删除选中的主机", "编辑主机"} {
		if menuHas(menu, stale) {
			t.Fatalf("host menu still has long or redundant item %q: %v", stale, menu)
		}
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatalf("short delete item missing: %v", err)
	}
	if !d.confirm.Open || d.confirm.Title != "删除选中的 2 台主机？" {
		t.Fatalf("confirm = %+v", d.confirm)
	}
	d.confirm.Open = false
	d.confirm.Action = nil
}

func TestSingleHostContextMenuIsShort(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	saveHost(t, d.app, HostInput{Name: "single", Address: "127.0.0.1", Port: 1})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1200, 820)
	tt.Frame()
	if err := tt.RightClick("single"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	menu := tt.Menu()
	for _, stale := range []string{"打开主机", "连接终端", "连接主机"} {
		if menuHas(menu, stale) {
			t.Fatalf("single host menu still has redundant item %q: %v", stale, menu)
		}
	}
	for _, want := range []string{"连接", "编辑主机", "删除"} {
		if !menuHas(menu, want) {
			t.Fatalf("single host menu is missing %q: %v", want, menu)
		}
	}
	for _, stale := range []string{"删除选中", "删除选中的"} {
		if menuHas(menu, stale) {
			t.Fatalf("single host menu kept a second delete variant %q: %v", stale, menu)
		}
	}
	if err := tt.ChooseMenuItem("编辑主机"); err != nil {
		t.Fatalf("edit item missing: %v", err)
	}
	if !d.hostModal {
		t.Fatal("edit item did not open the host editor")
	}
	d.hostModal = false
	tt.Frame()
	if err := tt.RightClick("single"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatalf("short delete item missing: %v", err)
	}
	if !d.confirm.Open || d.confirm.Title != "删除 “single”？" {
		t.Fatalf("confirm = %+v", d.confirm)
	}
	d.confirm.Open = false
	d.confirm.Action = nil
}

func TestConnectHostsOpensAllTabs(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	a, err := NewHosts(d.app).Save(HostInput{Name: "batch-a", Address: "127.0.0.1", Port: 1})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewHosts(d.app).Save(HostInput{Name: "batch-b", Address: "127.0.0.1", Port: 1})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.hostSelection().Add(a.ID)
	d.hostSelection().Add(b.ID)
	d.connectHosts(d.selectedIDs())
	if d.tabIndex("host:"+a.ID) < 0 || d.tabIndex("host:"+b.ID) < 0 {
		t.Fatalf("bulk connect did not create both tabs: %+v", d.tabs)
	}
	if d.hostSelection().Len() != 0 {
		t.Fatalf("bulk connect did not clear selection: %v", d.selectedIDs())
	}
}

func TestBatchEntryFromSelection(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	for _, name := range []string{"prod-a", "prod-b"} {
		if _, err := NewHosts(d.app).Save(HostInput{Name: name, Address: "127.0.0.1", Port: 22, Group: "生产"}); err != nil {
			t.Fatal(err)
		}
	}
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1200, 820)
	tt.Frame()
	if err := clickWith(d, tt, ui.Cmd, "prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := clickWith(d, tt, ui.Cmd, "prod-b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.hostSelection().Len() != 2 {
		t.Fatalf("selected ids: %v", d.selectedIDs())
	}
	if err := clickT(d, tt, "批量操作"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.screen != screenBatch || d.batchTab != 0 || len(d.batchOrder) != 2 {
		t.Fatalf("batch entry: screen=%s tab=%d order=%v", d.screen, d.batchTab, d.batchOrder)
	}
}
