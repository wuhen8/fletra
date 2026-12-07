package main

import (
	"testing"
	"time"
)

func TestUIFlowShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	for _, spec := range []struct{ name, addr, group string }{{"prod-web-1", "10.0.0.11", "web"}, {"prod-web-2", "10.0.0.12", "web"}, {"prod-db-1", "10.0.0.21", "db"}} {
		saveHost(t, d.app, HostInput{Name: spec.name, Address: spec.addr, Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: spec.group})
	}
	d.reloadHosts()
	o := OrchestrationConfig{
		ID: "flow-demo", Name: "发布新版本",
		Description: "上传构建产物与版本号，脚本自行打包 release.tar.gz；结果物只收集这个文件。",
		ScriptType:  FlowShell,
		Script:      "set -eu\nVERSION=\"$(cat VERSION)\"\nrm -rf dist && mkdir -p dist\ntar -czf \"dist/release-$VERSION.tar.gz\" app VERSION\nprintf 'packed %s\\n' \"$VERSION\"\n",
		InputFiles:  []string{"/Users/me/build/app", "/Users/me/build/VERSION"},
		RemoteDir:   "/home/deploy/releases", ArtifactPaths: []string{"dist/release.tar.gz"},
		RunAs: ExecAsUser, CreatedAt: time.Now().Add(-48 * time.Hour), UpdatedAt: time.Now(),
	}
	if err := d.app.store.UpsertOrchestration(o); err != nil {
		t.Fatal(err)
	}
	task := TaskConfig{
		ID: "task-flow-shot", Name: "生产 Web 发布", Description: "发布到生产 Web 节点。",
		FlowID: o.ID, Groups: []string{"web"}, Concurrency: 16,
		CreatedAt: time.Now().Add(-12 * time.Hour), UpdatedAt: time.Now(),
		LastRunAt: time.Now().Add(-time.Hour), LastStatus: "success",
	}
	if err := d.app.store.UpsertTask(task); err != nil {
		t.Fatal(err)
	}
	d.reloadFlows()
	d.reloadTasks()
	d.section = "flows"
	d.openFlow(o.ID)
	writeShot(t, "/tmp/ui-flow-new.png", d.view, 1358, 855)
	writeShot(t, "/tmp/ui-flow-new-900.png", d.view, 1358, 900)
	writeShot(t, "/tmp/ui-flow-new-1200.png", d.view, 1358, 1200)
}

func TestUIFlowRunOnlyShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	for _, spec := range []struct{ name, addr, group string }{{"prod-web-1", "10.0.0.11", "web"}, {"prod-web-2", "10.0.0.12", "web"}} {
		saveHost(t, d.app, HostInput{Name: spec.name, Address: spec.addr, Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: spec.group})
	}
	d.reloadHosts()
	o := OrchestrationConfig{
		ID: "flow-run-only", Name: "重建搜索索引", Description: "只执行重建任务，不收集结果文件。",
		ScriptType: FlowShell, Script: "set -eu\nprintf 'rebuild index\\n'\n",
		RemoteDir: "/srv/fletra", RunAs: ExecAsUser,
		CreatedAt: time.Now().Add(-24 * time.Hour), UpdatedAt: time.Now(),
	}
	if err := d.app.store.UpsertOrchestration(o); err != nil {
		t.Fatal(err)
	}
	d.reloadFlows()
	d.section = "flows"
	d.openFlow(o.ID)
	writeShot(t, "/tmp/ui-flow-run-only.png", d.view, 1358, 855)
	writeShot(t, "/tmp/ui-flow-run-only-1200.png", d.view, 1358, 1200)
}
