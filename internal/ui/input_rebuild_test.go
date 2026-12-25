package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Typing into a sidebar search must refresh only the filtered list. The
// search field itself lives in the sidebar; rebuilding the whole sidebar on
// every character replaced the focused input and dropped fast keystrokes.
func TestSidebarSearchTypingOnlyBumpsList(t *testing.T) {
	cases := []struct {
		name  string
		field string
		query string
		setup func(t *testing.T, d *desk)
		get   func(d *desk) string
	}{
		{
			name:  "hosts",
			field: "搜索主机",
			query: "LocalHost",
			setup: func(t *testing.T, d *desk) {
				saveHost(t, d.app, HostInput{Name: "LocalHost", Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
				d.bottomPanel = bottomPanelHosts
				d.invalidate()
			},
			get: func(d *desk) string { return d.search },
		},
		{
			name:  "flows",
			field: "搜索编排",
			query: "SmokeFlow",
			setup: func(t *testing.T, d *desk) {
				if err := d.app.Store.UpsertOrchestration(OrchestrationConfig{ID: "flow-smoke", Name: "SmokeFlow", ScriptType: FlowShell, RunAs: ExecAsUser}); err != nil {
					t.Fatal(err)
				}
				d.reloadFlows()
				d.screen = screenLocal
				d.bottomPanel = bottomPanelFlows
				d.invalidate()
			},
			get: func(d *desk) string { return d.flowSearch },
		},
		{
			name:  "tasks",
			field: "搜索任务",
			query: "SmokeTask",
			setup: func(t *testing.T, d *desk) {
				flow := OrchestrationConfig{ID: "flow-smoke", Name: "SmokeFlow", ScriptType: FlowShell, RunAs: ExecAsUser}
				if err := d.app.Store.UpsertOrchestration(flow); err != nil {
					t.Fatal(err)
				}
				if err := d.app.Store.UpsertTask(TaskConfig{ID: "task-smoke", Name: "SmokeTask", FlowID: flow.ID, Concurrency: 32}); err != nil {
					t.Fatal(err)
				}
				d.reloadFlows()
				d.reloadTasks()
				d.screen = screenLocal
				d.bottomPanel = bottomPanelTasks
				d.invalidate()
			},
			get: func(d *desk) string { return d.taskSearch },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDesk(t)
			tc.setup(t, d)
			tt := ui.NewTester(d.rootView, 1358, 855)
			frameT(d, tt)
			if err := tt.Click(tc.field); err != nil {
				t.Fatal(err)
			}
			frameT(d, tt)
			ver, nav, page, list := d.ver.Get(), d.navVer.Get(), d.pageVer.Get(), d.navListVer.Get()
			for _, ch := range tc.query {
				tt.Type(string(ch))
				tt.Frame()
			}
			if got := tc.get(d); got != tc.query {
				t.Fatalf("query = %q, want %q", got, tc.query)
			}
			if d.ver.Get() != ver || d.navVer.Get() != nav || d.pageVer.Get() != page {
				t.Fatalf("typing rebuilt focused regions: ver=%d nav=%d page=%d", d.ver.Get(), d.navVer.Get(), d.pageVer.Get())
			}
			if d.navListVer.Get() == list {
				t.Fatal("typing did not refresh the filtered list")
			}
		})
	}
}

// The draft name appears in the page header. Typing it must refresh only the
// header, not rebuild the page containing the focused input.
func TestDraftNameTypingOnlyBumpsHeader(t *testing.T) {
	t.Run("flow", func(t *testing.T) {
		d := newTestDesk(t)
		d.newFlow()
		tt := ui.NewTester(d.rootView, 1358, 855)
		frameT(d, tt)
		if err := tt.Click("编排名称"); err != nil {
			t.Fatal(err)
		}
		frameT(d, tt)
		ver, page, header := d.ver.Get(), d.pageVer.Get(), d.headerVer.Get()
		for _, ch := range "SmokeFlow" {
			tt.Type(string(ch))
			tt.Frame()
		}
		if d.flowDraft.Name != "SmokeFlow" {
			t.Fatalf("flow name = %q", d.flowDraft.Name)
		}
		if d.ver.Get() != ver || d.pageVer.Get() != page {
			t.Fatalf("flow name typing rebuilt page: ver=%d page=%d", d.ver.Get(), d.pageVer.Get())
		}
		if d.headerVer.Get() == header {
			t.Fatal("flow name typing did not refresh the header")
		}
		if !tt.HasText("SmokeFlow") {
			t.Fatalf("header did not show typed name: %v", tt.Texts())
		}
	})
	t.Run("task", func(t *testing.T) {
		d := newTestDesk(t)
		flow := OrchestrationConfig{ID: "flow-smoke", Name: "SmokeFlow", ScriptType: FlowShell, RunAs: ExecAsUser}
		if err := d.app.Store.UpsertOrchestration(flow); err != nil {
			t.Fatal(err)
		}
		d.reloadFlows()
		d.newTaskForFlow(flow.ID)
		d.taskDraft.Name = ""
		tt := ui.NewTester(d.rootView, 1358, 855)
		frameT(d, tt)
		if err := tt.Click("任务名称"); err != nil {
			t.Fatal(err)
		}
		frameT(d, tt)
		ver, page, header := d.ver.Get(), d.pageVer.Get(), d.headerVer.Get()
		for _, ch := range "SmokeTask" {
			tt.Type(string(ch))
			tt.Frame()
		}
		if d.taskDraft.Name != "SmokeTask" {
			t.Fatalf("task name = %q", d.taskDraft.Name)
		}
		if d.ver.Get() != ver || d.pageVer.Get() != page {
			t.Fatalf("task name typing rebuilt page: ver=%d page=%d", d.ver.Get(), d.pageVer.Get())
		}
		if d.headerVer.Get() == header {
			t.Fatal("task name typing did not refresh the header")
		}
		if !tt.HasText("SmokeTask") {
			t.Fatalf("header did not show typed name: %v", tt.Texts())
		}
	})
}

// The password dialog updates its button and visibility through signals:
// typing must not rebuild the modal body, and the Connect button must become
// usable as soon as the password is non-empty.
func TestAuthPasswordUsesSignalsWithoutRebuild(t *testing.T) {
	d := newTestDesk(t)
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthAuto})
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	d.openAuthPrompt(h.ID, "no credentials")
	frameT(d, tt)
	if err := tt.Click("密码"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	page, body := d.pageVer.Get(), d.modalBodyVer.Get()
	for _, ch := range "secret123" {
		tt.Type(string(ch))
		tt.Frame()
	}
	if d.authPassword != "secret123" {
		t.Fatalf("password = %q", d.authPassword)
	}
	if d.pageVer.Get() != page || d.modalBodyVer.Get() != body {
		t.Fatalf("password typing rebuilt modal: page=%d body=%d", d.pageVer.Get(), d.modalBodyVer.Get())
	}
	if !d.authReadySig.Get() {
		t.Fatal("auth ready signal not set")
	}
	info, ok := tt.AccessNamed("连接")
	if !ok {
		t.Fatalf("connect button not found: %+v", tt.AccessAll())
	}
	if info.Disabled {
		t.Fatal("connect button stayed disabled after typing a password")
	}
	if err := tt.Click("显示"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.authShowSig.Get() {
		t.Fatal("show password signal not set")
	}
	pw, ok := tt.AccessNamed("密码")
	if !ok {
		t.Fatalf("password field not found: %+v", tt.AccessAll())
	}
	if pw.Password {
		t.Fatal("password field still hidden after checking show")
	}
	if d.authPassword != "secret123" {
		t.Fatalf("password changed after toggling visibility: %q", d.authPassword)
	}
}

// Crossing the valid/invalid command boundary updates the error border
// signal instead of rebuilding the modal body around the focused editor.
func TestCommandEditorInvalidStateDoesNotRebuild(t *testing.T) {
	d := newTestDesk(t)
	d.openCommands()
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if err := tt.Click("命令内容"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	body := d.modalBodyVer.Get()
	for _, ch := range "{{@wait nope}}" {
		tt.Type(string(ch))
		tt.Frame()
	}
	if !d.commandBadState {
		t.Fatalf("command not marked invalid: %q", d.commandForm.Command)
	}
	if d.modalBodyVer.Get() != body {
		t.Fatalf("invalid transition rebuilt modal body: %d -> %d", body, d.modalBodyVer.Get())
	}
	if d.commandBadSig == nil || !d.commandBadSig.Get() {
		t.Fatal("command error signal not updated")
	}
}
