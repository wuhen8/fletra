package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestUITaskShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	for _, spec := range []struct{ name, addr, group string }{
		{"prod-web-1", "10.0.0.11", "web"},
		{"prod-web-2", "10.0.0.12", "web"},
		{"prod-db-1", "10.0.0.21", "db"},
	} {
		saveHost(t, d.app, HostInput{Name: spec.name, Address: spec.addr, Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: spec.group})
	}
	d.reloadHosts()
	flow := OrchestrationConfig{
		ID: "flow-demo", Name: "发布新版本",
		Description: "上传构建产物与版本号，脚本自行打包 release.tar.gz。",
		ScriptType:  FlowShell,
		Script:      "set -eu\nVERSION=\"$(cat VERSION)\"\nrm -rf dist && mkdir -p dist\ntar -czf \"dist/release-$VERSION.tar.gz\" app VERSION\n",
		InputFiles:  []string{"/Users/me/build/app", "/Users/me/build/VERSION"},
		RemoteDir:   "/home/deploy/releases", ArtifactPaths: []string{"dist/release.tar.gz"},
		RunAs: ExecAsUser, CreatedAt: time.Now().Add(-48 * time.Hour), UpdatedAt: time.Now(),
	}
	if err := d.app.Store.UpsertOrchestration(flow); err != nil {
		t.Fatal(err)
	}
	task := TaskConfig{
		ID: "task-demo", Name: "生产 Web 发布", Description: "发布到生产 Web 节点，数据库节点单独加入。",
		FlowID: flow.ID, Groups: []string{"web"}, HostIDs: []string{"h_db"}, Concurrency: 16,
		CreatedAt: time.Now().Add(-24 * time.Hour), UpdatedAt: time.Now(),
		LastRunAt: time.Now().Add(-2 * time.Hour), LastStatus: "success",
	}
	// Use the actual DB host ID so the target card shows 3 hosts.
	for _, h := range d.hosts {
		if h.Name == "prod-db-1" {
			task.HostIDs = []string{h.ID}
		}
	}
	if err := d.app.Store.UpsertTask(task); err != nil {
		t.Fatal(err)
	}
	d.reloadFlows()
	d.reloadTasks()
	d.section = "tasks"
	d.openTask(task.ID)
	writeShot(t, "/tmp/ui-task.png", d.view, 1358, 855)
	writeShot(t, "/tmp/ui-task-900.png", d.view, 1358, 900)
	writeShot(t, "/tmp/ui-task-1200.png", d.view, 1358, 1200)

	hosts := d.taskTargets(d.taskDraft)
	d.taskRunning = true
	d.taskStarted = time.Now().Add(-35 * time.Second)
	d.taskTotal = len(hosts)
	d.taskDone = 1
	d.taskRunID = "task-20251122-201500-demo"
	d.taskOrder = make([]string, 0, len(hosts))
	d.taskHosts = make(map[string]*taskHostState, len(hosts))
	for i, h := range hosts {
		state := &taskHostState{ID: h.ID, Status: "waiting", Phase: L("等待")}
		switch i {
		case 0:
			state.Status, state.Phase = "done", L("完成")
			state.Output = "packed release-v1.4.2"
		case 1:
			state.Status, state.Phase = "running", L("执行")
			state.Output = "uploading app files…"
		}
		d.taskOrder = append(d.taskOrder, h.ID)
		d.taskHosts[h.ID] = state
	}
	writeShot(t, "/tmp/ui-task-running.png", d.view, 1358, 855)

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if tt.HasText("packed release-v1.4.2") {
		t.Fatal("host output should stay collapsed before the log is opened")
	}
	if err := clickT(d, tt, "完成"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	frameT(d, tt)
	if !tt.HasText("packed release-v1.4.2") {
		t.Fatal("clicking the log should reveal host output")
	}
	if state := d.taskHosts[hosts[0].ID]; state == nil || !state.LogOpen {
		t.Fatal("clicking the host did not expand its log")
	}
	writeShotTester(t, "/tmp/ui-task-log-open.png", tt)
	if err := clickT(d, tt, "完成"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	frameT(d, tt)
	if tt.HasText("packed release-v1.4.2") {
		t.Fatal("clicking the open log should collapse it again")
	}

	d.taskRunning = false
	d.taskDone = len(hosts)
	d.taskDraft.LastStatus = "partial"
	if len(d.tasks) > 0 {
		d.tasks[0].LastStatus = "partial"
	}
	d.taskHosts[hosts[0].ID].Status = "done"
	d.taskHosts[hosts[0].ID].ExitCode = 1
	d.taskHosts[hosts[0].ID].ArtifactErr = "权限不足"
	d.taskHosts[hosts[0].ID].Phase = L("完成")
	d.taskHosts[hosts[1].ID].Status = "done"
	d.taskHosts[hosts[1].ID].ExitCode = 0
	d.taskHosts[hosts[1].ID].Phase = L("完成")
	d.taskHosts[hosts[2].ID].Status = "done"
	d.taskHosts[hosts[2].ID].ExitCode = 0
	d.taskHosts[hosts[2].ID].Phase = L("完成")
	frameT(d, tt)
	if got := taskHostDisplayPhase(d.taskHosts[hosts[0].ID]); got != L("失败") {
		t.Fatalf("failed host phase = %q", got)
	}
	if !tt.HasText("重试失败主机 · 1") || !tt.HasText("导出 CSV") {
		t.Fatalf("failed result actions missing: %v", tt.Texts())
	}
	writeShot(t, "/tmp/ui-task-failed.png", d.view, 1358, 855)
}
