package ui

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wuhen8/fletra/internal/hostimport"
	"github.com/wuhen8/fletra/internal/store"
)

func TestParseHostCSVHeadersAndPasswords(t *testing.T) {
	data := []byte("名称,地址,端口,用户名,普通密码,分组,root执行密码\r\n" +
		"生产 Web,10.0.0.10,2222,deploy,\"p,w\",生产,\"r,oot\"\r\n" +
		"仅地址主机,10.0.0.11,,root,secret2,,rootpw2\r\n")
	out, err := hostimport.ParseHostCSV(data, ',', "导入组")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Hosts) != 2 {
		t.Fatalf("hosts = %d", len(out.Hosts))
	}
	a, b := out.Hosts[0], out.Hosts[1]
	if a.Name != "生产 Web" || a.Address != "10.0.0.10" || a.Port != 2222 {
		t.Fatalf("row0 = %+v", a)
	}
	if a.Username != "deploy" || a.Password != "p,w" {
		t.Fatalf("row0 credentials = %+v", a)
	}
	if a.Group != "生产" || a.RootPassword != "r,oot" {
		t.Fatalf("row0 group/root = %+v", a)
	}
	if b.Name != "仅地址主机" || b.Port != 22 || b.Group != "导入组" {
		t.Fatalf("row1 defaults = %+v", b)
	}
	if b.Username != "root" || b.Password != "secret2" || b.RootPassword != "rootpw2" {
		t.Fatalf("row1 credentials = %+v", b)
	}
}

func TestParseHostCSVAutoTrust(t *testing.T) {
	data := []byte("名称,IP地址,是否信任\n" +
		"web-1,10.0.0.30,yes\n" +
		"web-2,10.0.0.31,no\n" +
		"web-3,10.0.0.32,是\n")
	out, err := hostimport.ParseHostCSV(data, ',', "导入组")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Hosts) != 3 {
		t.Fatalf("hosts = %d", len(out.Hosts))
	}
	if !out.Hosts[0].AutoTrust || out.Hosts[1].AutoTrust || !out.Hosts[2].AutoTrust {
		t.Fatalf("auto trust flags = %v %v %v", out.Hosts[0].AutoTrust, out.Hosts[1].AutoTrust, out.Hosts[2].AutoTrust)
	}
}

func TestCSVImportPreservesAutoTrust(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	path := filepath.Join(t.TempDir(), "hosts.csv")
	data := "名称,IP地址,是否信任\nweb-1,10.0.0.30,yes\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	d.csvPath = path
	d.csvGroup = "导入"
	d.loadCSV()
	if len(d.csvData.Hosts) != 1 || !d.csvSel[0] {
		t.Fatalf("csv rows = %+v", d.csvData.Hosts)
	}
	d.importCSVHosts()
	h, err := d.app.Store.Host(d.app.Store.Hosts()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !h.AutoTrustHostKey {
		t.Fatal("csv auto trust was not saved")
	}
}

func TestHostEditPreservesAutoTrust(t *testing.T) {
	app := newTestApp(t)
	first := saveHost(t, app, HostInput{
		Name: "auto-trust-edit", Address: "10.0.0.40", Port: 22,
		AutoTrustHostKey: true, AutoTrustHostKeyChanged: true,
	})
	edited := saveHost(t, app, HostInput{
		ID: first.ID, Name: "auto-trust-edited", Address: "10.0.0.40", Port: 22,
	})
	if !edited.AutoTrustHostKey {
		t.Fatal("manual edit cleared the import-time auto trust policy")
	}
}

func TestParseHostCSVPortAndCredential(t *testing.T) {
	data := []byte("名称,IP地址,端口,认证凭据\n" +
		"生产库,10.0.0.20,2222,prod-key\n" +
		"默认端口,10.0.0.21,,prod-key\n")
	out, err := hostimport.ParseHostCSV(data, ',', "导入组")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Hosts) != 2 {
		t.Fatalf("hosts = %d", len(out.Hosts))
	}
	a, b := out.Hosts[0], out.Hosts[1]
	if a.Port != 2222 || a.Credential != "prod-key" {
		t.Fatalf("port/credential = %+v", a)
	}
	if b.Port != 22 || b.Credential != "prod-key" {
		t.Fatalf("default port/credential = %+v", b)
	}
}

func TestParseHostCSVRejectsBadPort(t *testing.T) {
	out, err := hostimport.ParseHostCSV([]byte("ip,port\n10.0.0.1,70000\n"), ',', "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Hosts) != 1 || !strings.Contains(out.Hosts[0].Err, "端口") {
		t.Fatalf("host = %+v", out.Hosts)
	}
}

func TestCSVImportMatchesCredentialName(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	cv, err := NewCredentials(d.app).Save(CredentialInput{
		Name: "prod-key", Username: "deploy", AuthMode: AuthPassword,
		Password: "secret", PasswordChanged: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadCredentials()
	path := filepath.Join(t.TempDir(), "hosts.csv")
	data := "名称,IP地址,端口,认证凭据\nweb-1,10.0.0.30,2222,prod-key\nweb-2,10.0.0.31,22,missing\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	d.csvPath = path
	d.csvGroup = "导入"
	d.loadCSV()
	if len(d.csvData.Hosts) != 2 {
		t.Fatalf("hosts = %d", len(d.csvData.Hosts))
	}
	ok, bad := d.csvData.Hosts[0], d.csvData.Hosts[1]
	if ok.Err != "" || ok.CredentialID != cv.ID || ok.Port != 2222 {
		t.Fatalf("matched host = %+v", ok)
	}
	if !strings.Contains(bad.Err, "凭据不存在") {
		t.Fatalf("missing credential error = %+v", bad)
	}
	if !d.csvSel[0] {
		t.Fatal("valid credential row was not selected")
	}
	d.importCSVHosts()
	var saved *HostConfig
	for _, h := range d.app.Store.Hosts() {
		if h.Name == "web-1" {
			h := h
			saved = &h
			break
		}
	}
	if saved == nil || saved.Port != 2222 || saved.CredentialID != cv.ID {
		t.Fatalf("saved host = %+v", saved)
	}
}

func TestParseHostCSVRequiresAddressHeader(t *testing.T) {
	_, err := hostimport.ParseHostCSV([]byte("name,port\nfoo,22\n"), ',', "")
	if err == nil || !strings.Contains(err.Error(), "主机地址") {
		t.Fatalf("err = %v", err)
	}
}

func TestRootExecutionUsesSuAndKeepsPassword(t *testing.T) {
	srv := startTestSSH(t, "normal")
	srv.installSu("rootpw")
	app := newTestApp(t)
	h := saveHost(t, app, HostInput{
		Name: "root-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "alice", Password: "normal", PasswordChanged: true,
		RootPassword: "rootpw", RootPasswordChanged: true,
		Group: "生产", AuthMode: AuthPassword,
	})
	if !h.HasRootPassword || h.Username != "alice" {
		t.Fatalf("summary = %+v", h)
	}
	if got := app.Store.Vault().Get(store.HostRootPasswordKey(h.ID)); got != "rootpw" {
		t.Fatalf("vault root password = %q", got)
	}
	if !containsString(app.Store.Groups(), "生产") {
		t.Fatalf("groups = %v", app.Store.Groups())
	}
	// Saving other fields must not clear the root password.
	h2 := saveHost(t, app, HostInput{
		ID: h.ID, Name: "root-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "alice", AuthMode: AuthPassword,
	})
	if !h2.HasRootPassword {
		t.Fatal("root password cleared")
	}

	ctx := context.Background()
	target, cleanup, err := app.ExecClient(ctx, h.ID, ExecAsRoot)
	if err != nil {
		t.Fatalf("root target: %v", err)
	}
	defer cleanup()
	if !target.Elevated || target.LoginUser != "alice" {
		t.Fatalf("target = %+v, want alice + su", target)
	}
	var out strings.Builder
	code, err := target.Run(ctx, "printf ROOT_OK", func(kind string, data []byte) {
		if kind == "stdout" {
			out.Write(data)
		}
	}, timeNow(), nil)
	if err != nil || code != 0 || !strings.Contains(out.String(), "ROOT_OK") {
		t.Fatalf("root exec code=%d err=%v out=%q", code, err, out.String())
	}

	// Without a root password execution must fail with a clear message.
	plain := saveHost(t, app, HostInput{Name: "plain", Address: "127.0.0.1", Port: srv.port(), Username: "alice"})
	if _, _, err := app.ExecClient(ctx, plain.ID, ExecAsRoot); err == nil || !strings.Contains(err.Error(), "root 执行密码") {
		t.Fatalf("missing root password err = %v", err)
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func timeNow() time.Time { return time.Now() }

func TestBatchRootExecution(t *testing.T) {
	srv := startTestSSH(t, "normal")
	srv.installSu("rootpw")
	app := newTestApp(t)
	h := saveHost(t, app, HostInput{
		Name: "batch-root", Address: "127.0.0.1", Port: srv.port(),
		Username: "alice", Password: "normal", PasswordChanged: true,
		RootPassword: "rootpw", RootPasswordChanged: true,
		AuthMode: AuthPassword,
	})
	var out strings.Builder
	var exit int
	err := NewBatch(app).ExecAllAs(context.Background(), []string{h.ID}, "printf BATCH_ROOT", ExecAsRoot, func(ev ExecEvent) error {
		switch ev.Kind {
		case "stdout":
			data, derr := base64.StdEncoding.DecodeString(ev.Data)
			if derr != nil {
				t.Fatal(derr)
			}
			out.Write(data)
		case "exit":
			exit = ev.ExitCode
		case "error":
			t.Fatalf("batch root error: %s", ev.Error)
		}
		return nil
	})
	if err != nil || exit != 0 || !strings.Contains(out.String(), "BATCH_ROOT") {
		t.Fatalf("err=%v exit=%d out=%q", err, exit, out.String())
	}
}

func TestCSVTemplateParses(t *testing.T) {
	out, err := hostimport.ParseHostCSV([]byte(csvHostTemplate), ',', "导入")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Hosts) != 2 {
		t.Fatalf("hosts=%d", len(out.Hosts))
	}
	h := out.Hosts[0]
	if h.Address != "192.0.2.10" || h.Port != 22 || h.Username != "deploy" {
		t.Fatalf("row=%+v", h)
	}
	if h.KeyPath == "" || h.Group != "生产" || h.RootPassword != "root密码" {
		t.Fatalf("template fields row=%+v", h)
	}
	if !h.AutoTrust {
		t.Fatal("template yes row did not set auto trust")
	}
	if out.Hosts[1].AutoTrust {
		t.Fatal("template no row set auto trust")
	}
}

func TestRootDirectLoginWithKey(t *testing.T) {
	srv := startTestSSH(t, "")
	keyPath, pub := makeKeyFile(t, t.TempDir())
	srv.authorize(pub)
	app := newTestApp(t)
	h := saveHost(t, app, HostInput{
		Name: "root-key", Address: "127.0.0.1", Port: srv.port(), Username: "root", KeyPath: keyPath, AuthMode: AuthKey,
	})
	if h.Username != "root" {
		t.Fatalf("summary = %+v", h)
	}
	target, cleanup, err := app.ExecClient(context.Background(), h.ID, ExecAsRoot)
	if err != nil {
		t.Fatalf("root key target: %v", err)
	}
	defer cleanup()
	if target.Elevated || target.LoginUser != "root" {
		t.Fatalf("target = %+v, want direct root", target)
	}
	var out strings.Builder
	code, err := target.Run(context.Background(), "printf ROOT_KEY_OK", func(kind string, data []byte) {
		if kind == "stdout" {
			out.Write(data)
		}
	}, timeNow(), nil)
	if err != nil || code != 0 || !strings.Contains(out.String(), "ROOT_KEY_OK") {
		t.Fatalf("code=%d err=%v out=%q", code, err, out.String())
	}
}
