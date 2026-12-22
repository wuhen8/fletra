package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsRequireLogDirectory(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	d.settings.LogEnabled = true
	d.settings.LogDir = ""
	if d.saveSettings(true) {
		t.Fatal("logging without a directory was accepted")
	}
	if d.settingsErr == "" {
		t.Fatal("expected a validation error")
	}
	logDir := filepath.Join(t.TempDir(), "logs")
	d.settings.LogDir = logDir
	d.settings.LogFileName = "fletra-${date}.log"
	if !d.saveSettings(true) {
		t.Fatalf("valid settings rejected: %s", d.settingsErr)
	}
	got := d.app.Store.Settings()
	if !got.LogEnabled || got.LogDir != logDir || got.LogFileName != "fletra-${date}.log" {
		t.Fatalf("persisted settings = %+v", got)
	}
	info, err := os.Stat(logDir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("log directory is readable by others: %o", info.Mode().Perm())
	}
}

func TestSSHSyncDoesNotOverwriteManualHost(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	if _, err := NewHosts(d.app).Save(HostInput{
		Name: "demo", Address: "10.0.0.1", Port: 22, Username: "local", Group: "本地", AuthMode: AuthPassword, Password: "x", PasswordChanged: true,
	}); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte("Host demo\n  HostName 192.0.2.99\n  User remote\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地")
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 0 || res.Skipped != 1 {
		t.Fatalf("sync result = %+v", res)
	}
	d.reloadHosts()
	if len(d.hosts) != 1 || d.hosts[0].Address != "10.0.0.1" || d.hosts[0].Username != "local" {
		t.Fatalf("manual host overwritten: %+v", d.hosts)
	}
}

func TestSSHSyncRetargetsExistingHosts(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte("Host a\n  HostName 192.0.2.10\nHost b\n  HostName 192.0.2.11\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地")
	if err != nil || res.Added != 2 {
		t.Fatalf("first sync = %+v err=%v", res, err)
	}
	res, err = NewHosts(d.app).SyncSSHConfig(cfg, "")
	if err != nil || res.Updated != 2 || res.Skipped != 0 {
		t.Fatalf("retarget sync = %+v err=%v", res, err)
	}
	for _, h := range d.app.Store.Hosts() {
		if h.Source == "ssh-config" && h.Group != "" {
			t.Fatalf("host did not move to ungrouped: %+v", h)
		}
	}
}

func TestRemoveGroupMovesHostsToUngrouped(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	host, err := NewHosts(d.app).Save(HostInput{
		Name: "demo", Address: "192.0.2.1", Port: 22, Group: "生产",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.app.Store.RemoveGroup("生产"); err != nil {
		t.Fatal(err)
	}
	got, err := testHostSummary(d.app, host.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Group != "" {
		t.Fatalf("host group = %q, want ungrouped", got.Group)
	}
	if err := d.app.Store.AddGroup("未分组"); err == nil {
		t.Fatal("virtual ungrouped group should not be creatable")
	}
}

func TestSettingsRequireTaskLogDirectories(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	d.settings.TaskLogEnabled = true
	d.settings.TaskLogSuccessDir = ""
	d.settings.TaskLogSuccessName = "task-success-${date}.log"
	d.settings.TaskLogFailureDir = ""
	d.settings.TaskLogFailureName = "task-failure-${date}.log"
	if d.saveSettings(true) {
		t.Fatal("task logging without directories was accepted")
	}
	if !strings.Contains(d.settingsErr, "任务成功日志") {
		t.Fatalf("validation error = %q", d.settingsErr)
	}
	successDir := filepath.Join(t.TempDir(), "success")
	failureDir := filepath.Join(t.TempDir(), "failure")
	d.settings.TaskLogSuccessDir = successDir
	d.settings.TaskLogFailureDir = failureDir
	if !d.saveSettings(true) {
		t.Fatalf("valid task log settings rejected: %s", d.settingsErr)
	}
	got := d.app.Store.Settings()
	if !got.TaskLogEnabled || got.TaskLogSuccessDir != successDir || got.TaskLogFailureDir != failureDir {
		t.Fatalf("persisted task log settings = %+v", got)
	}
}

func TestProxyCommandPersistsAndClearsForNonSSH(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "proxy-cmd", Address: "10.0.0.8", Port: 22, Username: "deploy",
		AuthMode: AuthAuto, ProxyCommand: "nc %h %p", ProxyCommandEnabled: true,
	})
	if h.ProxyCommand != "nc %h %p" || !h.ProxyCommandEnabled {
		t.Fatalf("summary = %+v", h)
	}
	hc, err := d.app.Store.Host(h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if hc.ProxyCommand != "nc %h %p" || !hc.ProxyCommandEnabled {
		t.Fatalf("stored host = %+v", hc)
	}
	if _, err := NewHosts(d.app).Save(HostInput{
		Name: "bad-route", Address: "10.0.0.9", Port: 22, Username: "deploy",
		ProxyJump: "bastion", ProxyCommand: "nc %h %p", ProxyCommandEnabled: true,
	}); err == nil || !strings.Contains(err.Error(), "不能与跳板机") {
		t.Fatalf("conflict err = %v", err)
	}
	tel := saveHost(t, d.app, HostInput{
		Name: "telnet-cmd", Protocol: ProtocolTelnet, Address: "10.0.0.10", Port: 23,
		ProxyCommand: "nc %h %p", ProxyCommandEnabled: true,
	})
	thc, err := d.app.Store.Host(tel.ID)
	if err != nil {
		t.Fatal(err)
	}
	if thc.ProxyCommand != "" || thc.ProxyCommandEnabled {
		t.Fatalf("non-SSH host kept proxy command: %+v", thc)
	}
}

func TestSSHSyncDoesNotReimportProxyCommandAfterFirstPass(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte("Host plain\n  HostName 192.0.2.61\n  User deploy\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地"); err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	h := d.hosts[0]
	if h.ProxyCommand != "" {
		t.Fatalf("first sync unexpectedly had a command: %+v", h)
	}
	if err := os.WriteFile(cfg, []byte("Host plain\n  HostName 192.0.2.61\n  User deploy\n  ProxyCommand nc %h %p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(res.Warnings, " "), "首次导入规则") {
		t.Fatalf("missing one-time import warning: %v", res.Warnings)
	}
	after, err := d.app.Store.Host(h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ProxyCommand != "" || after.ProxyCommandEnabled {
		t.Fatalf("command was re-imported after the first pass: %+v", after)
	}
}

func TestSSHSyncImportsProxyCommandOnce(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte("Host cmd\n  HostName 192.0.2.60\n  User deploy\n  ProxyCommand nc %h %p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地")
	if err != nil || res.Added != 1 {
		t.Fatalf("sync = %+v err=%v", res, err)
	}
	if !strings.Contains(strings.Join(res.Warnings, " "), "默认不执行") {
		t.Fatalf("warnings = %v", res.Warnings)
	}
	d.reloadHosts()
	h := d.hosts[0]
	if h.ProxyCommand != "nc %h %p" || h.ProxyCommandEnabled {
		t.Fatalf("imported host = %+v", h)
	}
	if _, err := NewHosts(d.app).Save(HostInput{
		ID: h.ID, Name: h.Name, Address: h.Address, Port: h.Port,
		Username: h.StoredUsername, AuthMode: AuthAuto,
		ProxyCommand: h.ProxyCommand, ProxyCommandEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地"); err != nil {
		t.Fatal(err)
	}
	confirmed, err := d.app.Store.Host(h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !confirmed.ProxyCommandEnabled {
		t.Fatalf("confirmation was lost on resync: %+v", confirmed)
	}
	if err := os.WriteFile(cfg, []byte("Host cmd\n  HostName 192.0.2.60\n  User deploy\n  ProxyCommand nc -w 5 %h %p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err = NewHosts(d.app).SyncSSHConfig(cfg, "本地")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(res.Warnings, " "), "首次导入规则") {
		t.Fatalf("missing one-time import warning: %v", res.Warnings)
	}
	changed, err := d.app.Store.Host(h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if changed.ProxyCommand != "nc %h %p" || !changed.ProxyCommandEnabled {
		t.Fatalf("SSH config overwrote the confirmed command: %+v", changed)
	}

	// A manual edit is the source of truth after the first import; a later
	// config sync must not overwrite it either.
	if _, err := NewHosts(d.app).Save(HostInput{
		ID: h.ID, Name: h.Name, Address: h.Address, Port: h.Port,
		Username: h.StoredUsername, AuthMode: AuthAuto,
		ProxyCommand: "manual %h %p", ProxyCommandEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地"); err != nil {
		t.Fatal(err)
	}
	manual, err := d.app.Store.Host(h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if manual.ProxyCommand != "manual %h %p" || !manual.ProxyCommandEnabled {
		t.Fatalf("manual proxy command was overwritten: %+v", manual)
	}

	// Adding ProxyJump to the file must not make Save reject the host and skip
	// it from the sync. The confirmed command wins; the file change is reported.
	if err := os.WriteFile(cfg, []byte("Host cmd\n  HostName 192.0.2.60\n  User deploy\n  ProxyJump bastion\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err = NewHosts(d.app).SyncSSHConfig(cfg, "本地")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(res.Warnings, " "), "已忽略配置文件中的跳板机") {
		t.Fatalf("missing ignored jump warning: %v", res.Warnings)
	}
	withJump, err := d.app.Store.Host(h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if withJump.ProxyCommand != "manual %h %p" || withJump.ProxyJump != "" || !withJump.ProxyCommandEnabled {
		t.Fatalf("file ProxyJump replaced the command route: %+v", withJump)
	}
}

func TestSSHSyncPreservesLegacyProxyCommand(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	legacy, err := NewHosts(d.app).Save(HostInput{
		Name: "legacy-cmd", Address: "192.0.2.62", Port: 22, Username: "deploy",
		AuthMode: AuthAuto, Group: "本地", Source: "ssh-config",
		ProxyCommand: "legacy %h %p", ProxyCommandEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte("Host legacy-cmd\n  HostName 192.0.2.62\n  User deploy\n  ProxyCommand new %h %p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地")
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 0 || res.Updated != 1 {
		t.Fatalf("sync = %+v", res)
	}
	after, err := d.app.Store.Host(legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ProxyCommand != "legacy %h %p" || !after.ProxyCommandEnabled || !after.ProxyCommandImported {
		t.Fatalf("legacy proxy command was overwritten: %+v", after)
	}
	if !strings.Contains(strings.Join(res.Warnings, " "), "首次导入") {
		t.Fatalf("missing one-time import warning: %v", res.Warnings)
	}
}

func TestSSHSyncDisabledProxyCommandDoesNotBlockJump(t *testing.T) {
	d, err := newDesk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.app.Close()
	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte("Host mixed\n  HostName 192.0.2.63\n  User deploy\n  ProxyCommand nc %h %p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地"); err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	h := d.hosts[0]
	if err := os.WriteFile(cfg, []byte("Host mixed\n  HostName 192.0.2.63\n  User deploy\n  ProxyJump bastion\n"), 0600); err != nil {
		t.Fatal(err)
	}
	res, err := NewHosts(d.app).SyncSSHConfig(cfg, "本地")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(res.Warnings, " "), "已忽略配置文件中的跳板机") {
		t.Fatalf("disabled command blocked the jump route: %v", res.Warnings)
	}
	after, err := d.app.Store.Host(h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ProxyCommand != "nc %h %p" || after.ProxyCommandEnabled || after.ProxyJump != "bastion" {
		t.Fatalf("unexpected mixed route state: %+v", after)
	}
}

func TestSettingsActionsStayVisibleAtAnyWindowHeight(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openSettings()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	for _, h := range []float32{855, 700, 600, 440, 300} {
		tt.Resize(1000, h)
		frameT(d, tt)
		for _, label := range []string{"恢复默认", "保存设置"} {
			r, ok := tt.Find(label)
			if !ok || r.W <= 0 || r.H <= 0 || r.Y < 0 || r.Y+r.H > h {
				t.Fatalf("height %.0f: %s outside viewport: %+v ok=%v", h, label, r, ok)
			}
		}
	}
	if err := tt.Click("保存设置"); err != nil {
		t.Fatalf("click save at minimum height: %v", err)
	}
	frameT(d, tt)
}
