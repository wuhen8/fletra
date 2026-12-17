package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTaskTargetCheckboxesToggle(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	web1 := saveHost(t, d.app, HostInput{Name: "web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	web2 := saveHost(t, d.app, HostInput{Name: "web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	db1 := saveHost(t, d.app, HostInput{Name: "db-1", Address: "10.0.0.21", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "db"})
	d.reloadHosts()
	flow := OrchestrationConfig{ID: "flow-demo", Name: "巡检", ScriptType: FlowShell, Script: "uname -a", RunAs: ExecAsUser}
	if err := d.app.Store.UpsertOrchestration(flow); err != nil {
		t.Fatal(err)
	}
	d.reloadFlows()
	task := TaskConfig{ID: "task-demo", Name: "巡检任务", FlowID: flow.ID, Concurrency: 16}
	if err := d.app.Store.UpsertTask(task); err != nil {
		t.Fatal(err)
	}
	d.reloadTasks()
	d.openTask(task.ID)
	tt := ui.NewTester(d.rootView, 1358, 950)
	frameT(d, tt)

	if err := clickT(d, tt, "选择分组 web"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !containsString(d.taskDraft.Groups, "web") {
		t.Fatalf("group checkbox did not select web: %v", d.taskDraft.Groups)
	}
	if got := d.taskTargetCount(d.taskDraft); got != 2 {
		t.Fatalf("targets after group select = %d, want 2", got)
	}
	if !tt.HasText("当前 2 台") {
		t.Fatalf("target summary did not refresh: %v", tt.Texts())
	}

	// A host covered by a selected group must still be individually removable.
	if err := clickT(d, tt, "单独选择 web-1"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !containsString(d.taskDraft.Groups, "web") || len(d.taskDraft.Groups) != 1 {
		t.Fatalf("excluding a host changed groups: %v", d.taskDraft.Groups)
	}
	if !containsString(d.taskDraft.ExcludeHostIDs, web1.ID) {
		t.Fatalf("host exclusion missing: %+v", d.taskDraft)
	}
	if got := d.taskTargetCount(d.taskDraft); got != 1 {
		t.Fatalf("targets after excluding web-1 = %d, want 1", got)
	}
	if !tt.HasText("当前 1 台") || !tt.HasText("已排除") {
		t.Fatalf("exclusion UI did not refresh: %v", tt.Texts())
	}
	if len(d.taskDraft.HostIDs) != 0 {
		t.Fatalf("covered host should not be appended to HostIDs: %v", d.taskDraft.HostIDs)
	}

	if err := clickT(d, tt, "单独选择 web-1"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if containsString(d.taskDraft.ExcludeHostIDs, web1.ID) {
		t.Fatalf("host exclusion did not clear: %v", d.taskDraft.ExcludeHostIDs)
	}
	if got := d.taskTargetCount(d.taskDraft); got != 2 {
		t.Fatalf("targets after re-including web-1 = %d, want 2", got)
	}

	if err := clickT(d, tt, "单独选择 web-1"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.saveTaskDraft(true) {
		t.Fatal("saving task with host exclusion failed")
	}
	saved, ok := d.taskByID(d.taskDraft.ID)
	if !ok || len(saved.ExcludeHostIDs) != 1 || saved.ExcludeHostIDs[0] != web1.ID {
		t.Fatalf("saved exclusions = %+v", saved.ExcludeHostIDs)
	}
	if got := len(d.taskTargets(saved)); got != 1 {
		t.Fatalf("saved task targets = %d, want 1", got)
	}

	if err := clickT(d, tt, "选择分组 web"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if containsString(d.taskDraft.Groups, "web") {
		t.Fatalf("group checkbox did not clear web: %v", d.taskDraft.Groups)
	}
	if len(d.taskDraft.ExcludeHostIDs) != 0 {
		t.Fatalf("unchecking group did not clear its exclusions: %v", d.taskDraft.ExcludeHostIDs)
	}

	if err := clickT(d, tt, "单独选择 db-1"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !containsString(d.taskDraft.HostIDs, db1.ID) {
		t.Fatalf("host checkbox did not select db-1: %v", d.taskDraft.HostIDs)
	}
	if got := d.taskTargetCount(d.taskDraft); got != 1 {
		t.Fatalf("targets after host select = %d, want 1", got)
	}

	if err := clickT(d, tt, "单独选择 db-1"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if containsString(d.taskDraft.HostIDs, db1.ID) {
		t.Fatalf("host checkbox did not clear db-1: %v", d.taskDraft.HostIDs)
	}

	if err := clickT(d, tt, "选择分组 web"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	targets := d.taskTargets(d.taskDraft)
	if len(targets) != 2 {
		t.Fatalf("targets = %+v", targets)
	}
	got := map[string]bool{}
	for _, h := range targets {
		got[h.ID] = true
	}
	if !got[web1.ID] || !got[web2.ID] || got[db1.ID] {
		t.Fatalf("targets = %v", got)
	}
}

func TestCSVImportRowCheckboxToggle(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	path := filepath.Join(t.TempDir(), "hosts.csv")
	if err := os.WriteFile(path, []byte("名称,IP地址\nweb-1,10.0.0.30\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.csvPath = path
	d.csvGroup = "导入"
	d.openCSVImport()
	if !d.csvSel[0] {
		t.Fatal("valid CSV row was not selected initially")
	}
	tt := ui.NewTester(d.rootView, 1200, 850)
	frameT(d, tt)

	if err := clickT(d, tt, "导入 web-1"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.csvSel[0] {
		t.Fatal("clicking a selected CSV row did not deselect it")
	}

	if err := clickT(d, tt, "导入 web-1"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.csvSel[0] {
		t.Fatal("clicking an unselected CSV row did not select it")
	}
}

func TestTerminalSearchOnChangeUsesLatestQuery(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, _ := newScrollTestTerm(t)
	ts.feed([]byte("hello world\r\n"))
	ts.search.active = true
	d.ensureViewSignals()
	tt := ui.NewTester(func() { d.termSearchBar(ts) }, 600, 100)
	tt.Frame()
	if err := tt.Click("终端搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("world")
	if ts.search.query != "world" {
		t.Fatalf("query = %q, want world", ts.search.query)
	}
	if len(ts.search.matches) != 1 {
		t.Fatalf("matches right after typing = %d, want 1 (search used a stale query)", len(ts.search.matches))
	}
}
