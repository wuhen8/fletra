package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func deferredClose(t *testing.T, d *desk) {
	t.Helper()
	t.Cleanup(d.app.Close)
}

// doubleClickLabel sends two clicks close enough together for a normal
// double-click, after a gap that prevents a previous click on the same row
// from being counted.
func doubleClickLabel(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	tt.Advance(time.Second)
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

func TestSidebarModifierSelection(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	a, err := (&Hosts{app: d.app}).Save(HostInput{Name: "prod-a", Address: "127.0.0.1", Port: 1, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := (&Hosts{app: d.app}).Save(HostInput{Name: "prod-b", Address: "127.0.0.1", Port: 1, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	tt := ui.NewTester(d.view, 1200, 820)
	tt.Frame()
	if _, ok := tt.Find("选择 prod-a"); ok {
		t.Fatalf("checkbox should stay hidden before multi-select: %q", tt.Texts())
	}

	if err := tt.ClickWith(ui.Cmd, "prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.selection.Has(a.ID) || d.selection.Len() != 1 || d.screen != screenOverview {
		t.Fatalf("cmd-click select: selected=%v screen=%s", d.selectedIDs(), d.screen)
	}
	if _, ok := tt.Find("选择 prod-a"); !ok {
		t.Fatalf("checkbox not shown after starting selection: %q", tt.Texts())
	}
	if err := tt.ClickWith(ui.Cmd, "prod-b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.selection.Has(b.ID) || d.selection.Len() != 2 {
		t.Fatalf("cmd-click add: selected=%v", d.selectedIDs())
	}
	if err := tt.Click("选择 prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.selection.Has(a.ID) || d.selection.Len() != 1 {
		t.Fatalf("checkbox toggle off: selected=%v", d.selectedIDs())
	}
	if err := tt.ClickWith(ui.Cmd, "prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.selection.Has(a.ID) || d.selection.Len() != 2 {
		t.Fatalf("cmd-click re-add: selected=%v", d.selectedIDs())
	}

	// A plain row click only selects and must not open a session.
	tt.Advance(time.Second)
	if err := tt.Click("prod-b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.selection.Len() != 1 || !d.selection.Has(b.ID) || d.multiSelecting {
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
	if d.selection.Len() != 1 || !d.selection.Has(b.ID) || d.multiSelecting {
		t.Fatalf("double click selection: %v multi=%v", d.selectedIDs(), d.multiSelecting)
	}
}

func TestGroupCheckboxSelection(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	a, err := (&Hosts{app: d.app}).Save(HostInput{Name: "prod-a", Address: "127.0.0.1", Port: 22, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := (&Hosts{app: d.app}).Save(HostInput{Name: "prod-b", Address: "127.0.0.1", Port: 22, Group: "生产"})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.app.store.AddGroup("开发"); err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.expandedGroups["生产"] = false
	tt := ui.NewTester(d.view, 1200, 820)
	tt.Frame()
	if _, ok := tt.Find("选择本组 生产"); ok {
		t.Fatalf("group checkbox should stay hidden before multi-select: %q", tt.Texts())
	}

	if err := tt.ClickWith(ui.Cmd, "生产"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.selection.Len() != 2 || !d.selection.Has(a.ID) || !d.selection.Has(b.ID) {
		t.Fatalf("cmd-click group select: %v", d.selectedIDs())
	}
	if !d.groupExpanded("生产") {
		t.Fatalf("group selection did not expand the group")
	}
	if _, ok := tt.Find("选择本组 生产"); !ok {
		t.Fatalf("group checkbox not shown after starting selection: %q", tt.Texts())
	}

	if err := tt.Click("选择 prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.selection.Has(a.ID) || d.selection.Len() != 1 {
		t.Fatalf("host checkbox toggle: %v", d.selectedIDs())
	}
	if !d.groupExpanded("生产") {
		t.Fatalf("host checkbox changed group expansion")
	}

	// Mixed group: clicking the group box selects the rest of the group.
	if err := tt.Click("选择本组 生产"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.selection.Len() != 2 || !d.selection.Has(a.ID) {
		t.Fatalf("mixed group select all: %v", d.selectedIDs())
	}
	if err := tt.Click("选择本组 生产"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.selection.Len() != 0 {
		t.Fatalf("group checkbox clear: %v", d.selectedIDs())
	}
	if _, ok := tt.Find("选择本组 生产"); ok {
		t.Fatalf("group checkbox still shown after clearing selection: %q", tt.Texts())
	}
}

func TestHostContextMenuUsesSelection(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	a, err := (&Hosts{app: d.app}).Save(HostInput{Name: "prod-a", Address: "127.0.0.1", Port: 1})
	if err != nil {
		t.Fatal(err)
	}
	b, err := (&Hosts{app: d.app}).Save(HostInput{Name: "prod-b", Address: "127.0.0.1", Port: 1})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.selection.Add(a.ID)
	d.selection.Add(b.ID)
	tt := ui.NewTester(d.view, 1200, 820)
	tt.Frame()

	if err := tt.RightClick("prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, stale := range []string{"打开主机", "连接终端", "连接选中的 2 台主机", "删除选中的主机", "编辑主机"} {
		if tt.HasText(stale) {
			t.Fatalf("host menu still has long or redundant item %q: %q", stale, tt.Texts())
		}
	}
	if err := tt.Click("删除"); err != nil {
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
	tt := ui.NewTester(d.view, 1200, 820)
	tt.Frame()
	if err := tt.RightClick("single"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, stale := range []string{"打开主机", "连接终端", "连接主机"} {
		if tt.HasText(stale) {
			t.Fatalf("single host menu still has redundant item %q: %q", stale, tt.Texts())
		}
	}
	for _, want := range []string{"连接", "编辑主机", "删除"} {
		if !tt.HasText(want) {
			t.Fatalf("single host menu is missing %q: %q", want, tt.Texts())
		}
	}
	for _, stale := range []string{"删除选中", "删除选中的"} {
		if tt.HasText(stale) {
			t.Fatalf("single host menu kept a second delete variant %q: %q", stale, tt.Texts())
		}
	}
	if err := tt.Click("编辑主机"); err != nil {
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
	if err := tt.Click("删除"); err != nil {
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
	a, err := (&Hosts{app: d.app}).Save(HostInput{Name: "batch-a", Address: "127.0.0.1", Port: 1})
	if err != nil {
		t.Fatal(err)
	}
	b, err := (&Hosts{app: d.app}).Save(HostInput{Name: "batch-b", Address: "127.0.0.1", Port: 1})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.selection.Add(a.ID)
	d.selection.Add(b.ID)
	d.connectHosts(d.selectedIDs())
	if d.tabIndex("host:"+a.ID) < 0 || d.tabIndex("host:"+b.ID) < 0 {
		t.Fatalf("bulk connect did not create both tabs: %+v", d.tabs)
	}
	if d.selection.Len() != 0 {
		t.Fatalf("bulk connect did not clear selection: %v", d.selectedIDs())
	}
}

func TestBatchEntryFromSelection(t *testing.T) {
	d := newTestDesk(t)
	deferredClose(t, d)
	for _, name := range []string{"prod-a", "prod-b"} {
		if _, err := (&Hosts{app: d.app}).Save(HostInput{Name: name, Address: "127.0.0.1", Port: 22, Group: "生产"}); err != nil {
			t.Fatal(err)
		}
	}
	d.reloadHosts()
	tt := ui.NewTester(d.view, 1200, 820)
	tt.Frame()
	if err := tt.ClickWith(ui.Cmd, "prod-a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ClickWith(ui.Cmd, "prod-b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.selection.Len() != 2 {
		t.Fatalf("selected ids: %v", d.selectedIDs())
	}
	if err := tt.Click("批量操作"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.screen != screenBatch || d.batchTab != 0 || len(d.batchOrder) != 2 {
		t.Fatalf("batch entry: screen=%s tab=%d order=%v", d.screen, d.batchTab, d.batchOrder)
	}
}
