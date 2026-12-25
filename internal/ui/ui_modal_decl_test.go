package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHostKeyPromptRefreshesOnlyDialog(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	tt := ui.NewTester(d.rootView, 1358, 900)
	frameT(d, tt)
	pageVer := d.pageVer.Peek()
	declVer := d.modalDeclVer.Peek()
	req := &hostKeyPromptRequest{
		address:     "10.0.0.11:22",
		fingerprint: "SHA256:modal-decl-test",
		keyType:     "ssh-ed25519",
		reply:       make(chan HostKeyDecision, 1),
	}
	d.enqueueHostKeyPrompt(req)
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("host key prompt rebuilt the page: version %d -> %d", pageVer, got)
	}
	if got := d.modalDeclVer.Peek(); got <= declVer {
		t.Fatalf("dialog declarations did not refresh: version %d -> %d", declVer, got)
	}
	if !tt.HasText("首次连接，确认主机指纹") {
		t.Fatalf("host key dialog did not render: %v", tt.Texts())
	}
	d.resolveHostKeyPrompt(HostKeyDecisionCancel)
	if got := <-req.reply; got != HostKeyDecisionCancel {
		t.Fatalf("decision = %v, want cancel", got)
	}
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("closing host key prompt rebuilt the page: version %d -> %d", pageVer, got)
	}
	if d.hostKeyModal {
		t.Fatal("host key modal still open after cancel")
	}
}

func TestSecretDialogRefreshesOnlyDialogHost(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("DEPLOY_TOKEN", "dpl_secret"); err != nil {
		t.Fatal(err)
	}
	d.settingsTab = "secrets"
	d.openSettings()
	tt := ui.NewTester(d.rootView, 1358, 900)
	frameT(d, tt)
	pageVer := d.pageVer.Peek()
	declVer := d.modalDeclVer.Peek()
	d.openSecretForm("reveal", "DEPLOY_TOKEN")
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("secret dialog rebuilt the page: version %d -> %d", pageVer, got)
	}
	if got := d.modalDeclVer.Peek(); got <= declVer {
		t.Fatalf("secret dialog declaration did not refresh: version %d -> %d", declVer, got)
	}
	if !tt.HasText("查看加密变量") {
		t.Fatalf("secret dialog did not render: %v", tt.Texts())
	}
	d.closeModal(&d.secretModal)
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("closing secret dialog rebuilt the page: version %d -> %d", pageVer, got)
	}
	if tt.HasText("查看加密变量") {
		t.Fatalf("secret dialog stayed visible after close: %v", tt.Texts())
	}
}

func TestCloseTabPromptRefreshesOnlyDialogHost(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	tab := liveHostTab(t, d)
	tt := ui.NewTester(d.rootView, 1358, 900)
	frameT(d, tt)
	pageVer := d.pageVer.Peek()
	d.requestCloseTabs([]workTab{tab})
	tt.Frame()
	if !d.confirm.Open {
		t.Fatal("close tab confirmation did not open")
	}
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("close tab prompt rebuilt the page: version %d -> %d", pageVer, got)
	}
	if !tt.HasText("关闭 SSH 会话") {
		t.Fatalf("close tab prompt did not render: %v", tt.Texts())
	}
}
