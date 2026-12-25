package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func newEnglishShotDesk(t *testing.T) *desk {
	t.Helper()
	dir := t.TempDir()
	base, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings := base.Store.Settings()
	settings.Language = LanguageEnglish
	if err := base.Store.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	base.Close()
	d, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { SetLanguage(LanguageChinese) })
	return d
}

func TestUIEnglishShots(t *testing.T) {
	d := newEnglishShotDesk(t)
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
		ID: "flow-release", Name: "Release build",
		Description: "Package the build artifact and version file, then upload the result.",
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
		ID: "task-release", Name: "Production Web release", Description: "Release to production Web nodes.",
		FlowID: flow.ID, Groups: []string{"web"}, Concurrency: 16,
		CreatedAt: time.Now().Add(-24 * time.Hour), UpdatedAt: time.Now(),
		LastRunAt: time.Now().Add(-2 * time.Hour), LastStatus: "success",
	}
	if err := d.app.Store.UpsertTask(task); err != nil {
		t.Fatal(err)
	}
	d.reloadFlows()
	d.reloadTasks()

	writeShot(t, "/tmp/ui-en-overview.png", d.view, 1358, 855)
	d.section = "flows"
	d.openFlow(flow.ID)
	writeShot(t, "/tmp/ui-en-flow-1200.png", d.view, 1358, 1200)
	d.section = "tasks"
	d.openTask(task.ID)
	hosts := d.taskTargets(d.taskDraft)
	d.taskTotal = len(hosts)
	d.taskDone = len(hosts)
	d.taskRunning = false
	d.taskRunID = "task-20251122-201500-demo"
	d.taskOrder = make([]string, 0, len(hosts))
	d.taskHosts = make(map[string]*taskHostState, len(hosts))
	for i, h := range hosts {
		state := &taskHostState{ID: h.ID, Status: "done", Phase: L("完成")}
		if i == 0 {
			state.ExitCode = 1
			state.ArtifactErr = "permission denied"
		}
		d.taskOrder = append(d.taskOrder, h.ID)
		d.taskHosts[h.ID] = state
	}
	d.taskDraft.LastStatus = "partial"
	if len(d.tasks) > 0 {
		d.tasks[0].LastStatus = "partial"
	}
	writeShot(t, "/tmp/ui-en-task-1200.png", d.view, 1358, 1200)
	d.settingsTab = "language"
	d.openSettings()
	writeShot(t, "/tmp/ui-en-settings-language.png", d.view, 1358, 900)
	d.settingsTab = "logs"
	d.openSettings()
	writeShot(t, "/tmp/ui-en-settings-logs.png", d.view, 1358, 900)
	d.closeTabsNow([]workTab{{ID: "settings", Kind: "settings", Title: L("设置")}})

	d.openHost(d.hosts[0].ID)
	ts := d.termFor(d.hosts[0].ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ "))
	d.status[d.hosts[0].ID] = "connected"
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-en-host.png", tt)
	assertNoHan(t, "English screenshots", tt.Texts())
}

func TestUIEnglishFTPHostShot(t *testing.T) {
	d := newEnglishShotDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "ftp-mirror", Protocol: ProtocolFTP, Address: "ftp.example.com", Port: 21,
		Username: "deploy", AuthMode: AuthAuto, Password: "x", PasswordChanged: true, Group: "web",
	})
	d.reloadHosts()
	d.openHost(h.ID)
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/home/deploy"
	v.filesHome = "/home/deploy"
	v.filesParent = "/"
	now := time.Date(2026, 11, 22, 14, 30, 0, 0, time.Local)
	v.files = []FileEntry{
		{Name: "releases", Path: "/home/deploy/releases", IsDir: true, ModTime: now.Add(-2 * time.Hour)},
		{Name: "shared", Path: "/home/deploy/shared", IsDir: true, ModTime: now.Add(-30 * time.Hour)},
		{Name: "app.jar", Path: "/home/deploy/app.jar", Size: 48 << 20, ModTime: now.Add(-3 * time.Hour)},
		{Name: "deploy.log", Path: "/home/deploy/deploy.log", Size: 12 << 10, ModTime: now.Add(-8 * time.Minute)},
	}
	v.fileAt = 2
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-en-ftp-host.png", tt)
	assertNoHan(t, "English FTP screenshot", tt.Texts())
}
