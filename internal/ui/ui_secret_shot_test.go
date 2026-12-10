package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUISecretsShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ name, value string }{
		{"DEPLOY_TOKEN", "dpl_9f3c2a7b"},
		{"REGISTRY_PASSWORD", "r3g!stry#pw"},
		{"SSH_PRIVATE_KEY", "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----"},
	} {
		if err := d.app.SaveSecretVariable(item.name, item.value); err != nil {
			t.Fatal(err)
		}
	}
	d.settingsTab = "secrets"
	d.openSettings()
	writeShot(t, "/tmp/ui-secrets.png", d.view, 1358, 855)
}

func TestUISecretModalShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("DEPLOY_TOKEN", "dpl_9f3c2a7b"); err != nil {
		t.Fatal(err)
	}
	d.settingsTab = "secrets"
	d.openSettings()
	d.openSecretForm("reveal", "DEPLOY_TOKEN")
	writeShot(t, "/tmp/ui-secret-reveal.png", d.view, 1358, 855)
}

func TestUIHostFormUsernameRootShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openNewHost()
	d.hostForm.Username = "deploy"
	d.hostForm.Password = "pw"
	writeShot(t, "/tmp/ui-host-form-new.png", d.view, 1358, 855)
}

func TestUICommandsModalShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("DEPLOY_TOKEN", "dpl_9f3c2a7b"); err != nil {
		t.Fatal(err)
	}
	d.settings = d.app.Store.Settings()
	d.settings.CommandBlocks = []CommandBlock{
		{ID: "c1", Name: "查看磁盘", Command: "df -h"},
		{ID: "c2", Name: "发布构建", Command: "curl -H \"Authorization: {{secret.DEPLOY_TOKEN}}\" https://api.example.com/deploy"},
		{ID: "c3", Name: "查看服务", Command: "systemctl status nginx --no-pager"},
	}
	d.openCommands()
	writeShot(t, "/tmp/ui-commands-modal.png", d.view, 1358, 855)
}

func TestUISecretRevealNeedsPassword(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("DEPLOY_TOKEN", "dpl_9f3c2a7b"); err != nil {
		t.Fatal(err)
	}
	d.settingsTab = "secrets"
	d.openSettings()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if tt.HasText("dpl_9f3c2a7b") {
		t.Fatal("secret plaintext is visible before unlocking")
	}
	if err := clickT(d, tt, "查看"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if tt.HasText("dpl_9f3c2a7b") {
		t.Fatal("secret plaintext is visible in the password prompt")
	}
	if err := clickT(d, tt, "保护密码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("localpw")
	frameT(d, tt)
	if err := clickT(d, tt, "查看明文"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !tt.HasText("dpl_9f3c2a7b") {
		t.Fatalf("plaintext missing after unlock: %q", tt.Texts())
	}
	if err := clickT(d, tt, "取消"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if tt.HasText("dpl_9f3c2a7b") {
		t.Fatal("plaintext remained after closing the reveal dialog")
	}
}
